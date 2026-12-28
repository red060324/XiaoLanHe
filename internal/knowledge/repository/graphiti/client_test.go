package graphiti_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	adminobsruntime "github.com/red060324/XiaoLanHe/internal/adminobs/repository/runtime"
	assistantlightrag "github.com/red060324/XiaoLanHe/internal/assistant/repository/lightrag"
	"github.com/red060324/XiaoLanHe/internal/knowledge/entity"
	"github.com/red060324/XiaoLanHe/internal/knowledge/repository/graphiti"
	knowledgeuc "github.com/red060324/XiaoLanHe/internal/knowledge/usecase"
	"github.com/red060324/XiaoLanHe/internal/knowledge/wiki"
	platformmetrics "github.com/red060324/XiaoLanHe/internal/platform/metrics"
)

// Compile-time Phase 3 compatibility guard (AC6 / I9): graphiti.Client satisfies wiki.LightRAGAdminAPI.
var _ wiki.LightRAGAdminAPI = (*graphiti.Client)(nil)

const testGraphitiKey = "0123456789abcdef0123456789abcdef"

// fakeTruthStore is a concurrency-safe in-memory TruthStore for deterministic -race unit tests.
type fakeTruthStore struct {
	mu              sync.Mutex
	docs            map[string]knowledgeuc.TruthDocument
	bySource        map[string]string
	episodes        map[string][]knowledgeuc.TruthEpisode
	nextEpID        int64
	resolveCalls    int
	lastResolveArgs []string
	resolveErr      error
	resolveHook     func(context.Context, []string) error
	countStatusErr  error
}

func newFakeTruthStore() *fakeTruthStore {
	return &fakeTruthStore{
		docs:     map[string]knowledgeuc.TruthDocument{},
		bySource: map[string]string{},
		episodes: map[string][]knowledgeuc.TruthEpisode{},
	}
}

func (f *fakeTruthStore) CreateOrGetDocument(_ context.Context, doc knowledgeuc.TruthDocument, eps []knowledgeuc.TruthEpisode) (knowledgeuc.TruthDocument, bool, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if id, ok := f.bySource[doc.SourceKey]; ok {
		existing := f.docs[id]
		switch existing.Status {
		case knowledgeuc.DocStatusProcessed, knowledgeuc.DocStatusPending, knowledgeuc.DocStatusProcessing:
			return existing, true, false, nil
		case knowledgeuc.DocStatusFailed:
			existing.Status = knowledgeuc.DocStatusPending
			existing.FailureCode = ""
			f.docs[id] = existing
			list := f.episodes[id]
			for i := range list {
				if list[i].Status != knowledgeuc.DocStatusProcessed {
					list[i].Status = knowledgeuc.DocStatusPending
					list[i].ErrorMessage = ""
				}
			}
			f.episodes[id] = list
			return existing, false, true, nil
		}
	}
	now := time.Now().UTC()
	doc.CreatedAt = now
	doc.UpdatedAt = now
	if doc.Status == "" {
		doc.Status = knowledgeuc.DocStatusPending
	}
	doc.ChunksCount = len(eps)
	f.docs[doc.ID] = doc
	f.bySource[doc.SourceKey] = doc.ID
	storedEps := make([]knowledgeuc.TruthEpisode, 0, len(eps))
	for _, ep := range eps {
		f.nextEpID++
		ep.ID = f.nextEpID
		ep.DocumentID = doc.ID
		if ep.Status == "" {
			ep.Status = knowledgeuc.DocStatusPending
		}
		ep.CreatedAt = now
		ep.UpdatedAt = now
		storedEps = append(storedEps, ep)
	}
	f.episodes[doc.ID] = storedEps
	return doc, false, true, nil
}

func (f *fakeTruthStore) GetDocumentByID(_ context.Context, id string) (knowledgeuc.TruthDocument, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	d, ok := f.docs[id]
	if !ok {
		return knowledgeuc.TruthDocument{}, entity.ErrNotFound
	}
	return d, nil
}

func (f *fakeTruthStore) GetDocumentBySourceKey(_ context.Context, sourceKey string) (knowledgeuc.TruthDocument, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	id, ok := f.bySource[sourceKey]
	if !ok {
		return knowledgeuc.TruthDocument{}, entity.ErrNotFound
	}
	return f.docs[id], nil
}

func (f *fakeTruthStore) ListDocuments(_ context.Context, in entity.ListInput) (entity.DocumentList, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	status := strings.ToUpper(strings.TrimSpace(in.Status))
	items := make([]entity.Document, 0)
	for _, d := range f.docs {
		if status != "" && d.Status != status {
			continue
		}
		items = append(items, entity.Document{
			DocumentID:    d.ID,
			SourceKey:     d.SourceKey,
			Status:        d.Status,
			Title:         d.Title,
			SourceType:    d.SourceType,
			GameCode:      d.GameCode,
			ContentLength: d.ContentLength,
			ChunksCount:   d.ChunksCount,
			CreatedAt:     d.CreatedAt,
			UpdatedAt:     d.UpdatedAt,
			FailureCode:   d.FailureCode,
			TrackID:       d.TrackID,
		})
	}
	return entity.DocumentList{Items: items, Page: in.Page, PageSize: in.PageSize, TotalCount: len(items), TotalPages: 1}, nil
}

func (f *fakeTruthStore) GetTrack(_ context.Context, trackID string) (entity.Track, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	docs := make([]entity.Document, 0)
	counts := map[string]int{}
	for _, d := range f.docs {
		if d.TrackID != trackID {
			continue
		}
		docs = append(docs, entity.Document{
			DocumentID:  d.ID,
			SourceKey:   d.SourceKey,
			Status:      d.Status,
			Title:       d.Title,
			SourceType:  d.SourceType,
			GameCode:    d.GameCode,
			ChunksCount: d.ChunksCount,
			FailureCode: d.FailureCode,
			TrackID:     d.TrackID,
		})
		counts[d.Status]++
	}
	if len(docs) == 0 {
		return entity.Track{}, entity.ErrNotFound
	}
	return entity.Track{TrackID: trackID, Documents: docs, TotalCount: len(docs), StatusCounts: counts}, nil
}

func (f *fakeTruthStore) ListDocumentEpisodes(_ context.Context, documentID string) ([]knowledgeuc.TruthEpisode, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	eps := f.episodes[documentID]
	cp := make([]knowledgeuc.TruthEpisode, len(eps))
	copy(cp, eps)
	return cp, nil
}

func (f *fakeTruthStore) MarkDocumentProcessing(_ context.Context, documentID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	d, ok := f.docs[documentID]
	if !ok {
		return entity.ErrNotFound
	}
	d.Status = knowledgeuc.DocStatusProcessing
	f.docs[documentID] = d
	return nil
}

func (f *fakeTruthStore) UpdateEpisodeResult(_ context.Context, episodeID int64, status, episodeUUID, errMsg string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for docID, list := range f.episodes {
		for i := range list {
			if list[i].ID == episodeID {
				list[i].Status = strings.ToUpper(status)
				list[i].EpisodeUUID = episodeUUID
				list[i].ErrorMessage = errMsg
				f.episodes[docID] = list
				return nil
			}
		}
	}
	return entity.ErrNotFound
}

func (f *fakeTruthStore) FinalizeDocumentStatus(_ context.Context, documentID, status, failureCode string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	d, ok := f.docs[documentID]
	if !ok {
		return entity.ErrNotFound
	}
	d.Status = strings.ToUpper(status)
	d.FailureCode = failureCode
	f.docs[documentID] = d
	return nil
}

func (f *fakeTruthStore) RecoverStaleProcessing(_ context.Context) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var n int64
	for id, d := range f.docs {
		if d.Status == knowledgeuc.DocStatusProcessing || d.Status == knowledgeuc.DocStatusPending {
			d.Status = knowledgeuc.DocStatusFailed
			d.FailureCode = "interrupted_on_restart"
			f.docs[id] = d
			eps := f.episodes[id]
			for i := range eps {
				if eps[i].Status != knowledgeuc.DocStatusProcessed {
					eps[i].Status = knowledgeuc.DocStatusFailed
					eps[i].ErrorMessage = "interrupted_on_restart"
				}
			}
			f.episodes[id] = eps
			n++
		}
	}
	return n, nil
}

func (f *fakeTruthStore) DeleteDocument(_ context.Context, documentID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	d, ok := f.docs[documentID]
	if !ok {
		return entity.ErrNotFound
	}
	delete(f.bySource, d.SourceKey)
	delete(f.docs, documentID)
	delete(f.episodes, documentID)
	return nil
}

func (f *fakeTruthStore) SearchEpisodesByTokens(_ context.Context, gameCode string, tokens []string, _ []string, limit int) ([]knowledgeuc.TruthEpisodeCandidate, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	wantGame := strings.ToLower(strings.TrimSpace(gameCode))
	tokSet := map[string]bool{}
	for _, t := range tokens {
		tokSet[t] = true
	}
	var out []knowledgeuc.TruthEpisodeCandidate
	for _, d := range f.docs {
		if d.Status != knowledgeuc.DocStatusProcessed {
			continue
		}
		if wantGame != "" && d.GameCode != wantGame {
			continue
		}
		for _, ep := range f.episodes[d.ID] {
			if ep.Status != knowledgeuc.DocStatusProcessed {
				continue
			}
			overlap := 0
			for _, et := range ep.SearchTokens {
				if tokSet[et] {
					overlap++
				}
			}
			if overlap == 0 {
				continue
			}
			out = append(out, knowledgeuc.TruthEpisodeCandidate{
				DocumentID:   d.ID,
				EpisodeID:    ep.ID,
				EpisodeUUID:  ep.EpisodeUUID,
				SourceKey:    d.SourceKey,
				GameCode:     d.GameCode,
				GroupID:      d.GroupID,
				Title:        d.Title,
				PatchVersion: d.PatchVersion,
				HeadingPath:  ep.HeadingPath,
				Content:      ep.Content,
				Score:        float64(overlap),
			})
		}
	}
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (f *fakeTruthStore) CountDocumentsByStatus(_ context.Context) (map[string]int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.countStatusErr != nil {
		return nil, f.countStatusErr
	}
	counts := make(map[string]int)
	for _, d := range f.docs {
		key := strings.ToUpper(strings.TrimSpace(d.Status))
		if key != "" {
			counts[key]++
		}
	}
	return counts, nil
}

func (f *fakeTruthStore) ResolveEpisodeSources(ctx context.Context, episodeUUIDs []string) (map[string]knowledgeuc.TruthEpisodeSource, error) {
	f.mu.Lock()
	f.resolveCalls++
	f.lastResolveArgs = append([]string(nil), episodeUUIDs...)
	hook := f.resolveHook
	injectErr := f.resolveErr
	f.mu.Unlock()
	if hook != nil {
		if err := hook(ctx, episodeUUIDs); err != nil {
			return nil, err
		}
	}
	if injectErr != nil {
		return nil, injectErr
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	want := map[string]bool{}
	for _, u := range episodeUUIDs {
		want[u] = true
	}
	out := map[string]knowledgeuc.TruthEpisodeSource{}
	for _, d := range f.docs {
		for _, ep := range f.episodes[d.ID] {
			if want[ep.EpisodeUUID] {
				out[ep.EpisodeUUID] = knowledgeuc.TruthEpisodeSource{
					EpisodeUUID:  ep.EpisodeUUID,
					DocumentID:   d.ID,
					SourceKey:    d.SourceKey,
					GameCode:     d.GameCode,
					PatchVersion: d.PatchVersion,
					Title:        d.Title,
				}
			}
		}
	}
	return out, nil
}

func (f *fakeTruthStore) ListActiveGroupIDs(_ context.Context) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	seen := map[string]bool{}
	var out []string
	for _, d := range f.docs {
		if d.Status == knowledgeuc.DocStatusProcessed && d.GroupID != "" && !seen[d.GroupID] {
			seen[d.GroupID] = true
			out = append(out, d.GroupID)
		}
	}
	return out, nil
}

// V8: Physical group_id routing, managed SourceKey backfill, superseded PG chunk filtering,
// SearchAdapter end-to-end [historical ...] rendering, Sidecar 503 degradation vs Health fail-closed, and -race concurrency.
func TestV8DualChannelSearchSourceKeyBackfillHistoricalAndDegradation(t *testing.T) {
	store := newFakeTruthStore()
	stsOldKey := "xlh-g-slay-the-spire-" + strings.Repeat("a", 64) + ".txt"
	stsPatchKey := "xlh-g-slay-the-spire-" + strings.Repeat("b", 64) + ".txt"
	apexKey := "xlh-g-apex-legends-" + strings.Repeat("c", 64) + ".txt"

	seedDoc := func(sourceKey, gameCode, patchVer, epUUID, content string) {
		doc := knowledgeuc.TruthDocument{
			ID:           graphiti.StableDocumentID(sourceKey),
			SourceKey:    sourceKey,
			GameCode:     gameCode,
			GroupID:      graphiti.GroupIDForGame(gameCode),
			SourceType:   "wiki_guide",
			Title:        "doc-" + gameCode,
			PatchVersion: patchVer,
			Status:       knowledgeuc.DocStatusProcessed,
			TrackID:      graphiti.StableTrackID(sourceKey),
		}
		ep := knowledgeuc.TruthEpisode{
			SeqIndex:     0,
			HeadingPath:  "核心机制",
			Content:      content,
			SearchTokens: graphiti.ExtractSearchTokens(content, 256),
			EpisodeUUID:  epUUID,
			Status:       knowledgeuc.DocStatusProcessed,
		}
		_, _, _, _ = store.CreateOrGetDocument(context.Background(), doc, []knowledgeuc.TruthEpisode{ep})
	}
	seedDoc(stsOldKey, "slay-the-spire", "2.3", "ep-old-fumes", "有毒烟雾：回合开始对所有敌人施加2层中毒。")
	seedDoc(stsPatchKey, "slay-the-spire", "2.4", "ep-patch-fumes", "2.4补丁：有毒烟雾改为每回合对所有敌人施加3层中毒。")
	seedDoc(apexKey, "apex-legends", "", "ep-apex-cat", "控制位传奇催化剂（Catalyst）擅长区域封锁。")

	var (
		mu             sync.Mutex
		sidecarDown    bool
		lastGroupIDs   []string
		lastPGEpUUIDs  []string
		lastHistorical bool
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		down := sidecarDown
		mu.Unlock()

		if r.URL.Path == "/health" {
			if down {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok", "graphiti_version": "1.0.1", "falkordb_rss_bytes": 19000000})
			return
		}
		if r.Header.Get("Authorization") != "Bearer "+testGraphitiKey {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Path == "/v1/search" {
			if down {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			var req struct {
				Query             string   `json:"query"`
				GroupIDs          []string `json:"group_ids"`
				IncludeHistorical bool     `json:"include_historical"`
				PGCandidates      []struct {
					EpisodeUUID string `json:"episode_uuid"`
					SourceKey   string `json:"source_key"`
					Content     string `json:"content"`
				} `json:"pg_candidates"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			mu.Lock()
			lastGroupIDs = req.GroupIDs
			lastHistorical = req.IncludeHistorical
			lastPGEpUUIDs = nil
			for _, pc := range req.PGCandidates {
				lastPGEpUUIDs = append(lastPGEpUUIDs, pc.EpisodeUUID)
			}
			mu.Unlock()

			items := []map[string]any{
				{
					"kind":         "relationship",
					"text":         "2.4 补丁将有毒烟雾调整为每回合施加3层中毒。",
					"episode_uuid": "ep-patch-fumes",
					"source_key":   "", // intentionally empty to prove Go managed SourceKey backfill!
					"score":        0.95,
					"attributes":   map[string]string{"relation": "BUFFED"},
				},
			}
			for _, pc := range req.PGCandidates {
				if pc.EpisodeUUID == "ep-old-fumes" && !req.IncludeHistorical {
					// Sidecar suppresses superseded PG chapter on active queries.
					continue
				}
				attrs := map[string]string{}
				if pc.EpisodeUUID == "ep-old-fumes" && req.IncludeHistorical {
					attrs["temporal_status"] = "historical"
					attrs["valid_at"] = "2026-12-25T08:00:00Z"
					attrs["invalid_at"] = "2026-12-26T00:00:00Z"
				}
				items = append(items, map[string]any{
					"kind":         "chunk",
					"text":         pc.Content,
					"episode_uuid": pc.EpisodeUUID,
					"source_key":   pc.SourceKey,
					"score":        0.85,
					"attributes":   attrs,
				})
			}
			if req.IncludeHistorical {
				items = append(items, map[string]any{
					"kind":         "relationship",
					"text":         "旧版有毒烟雾每回合施加2层中毒。",
					"episode_uuid": "ep-old-fumes",
					"source_key":   "",
					"score":        0.80,
					"attributes": map[string]string{
						"temporal_status": "historical",
						"valid_at":        "2026-12-25T08:00:00Z",
						"invalid_at":      "2026-12-26T00:00:00Z",
					},
				})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"items":              items,
				"include_historical": req.IncludeHistorical,
				"rerank_degraded":    false,
			})
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	client, err := graphiti.NewClient(graphiti.Config{
		BaseURL:       srv.URL,
		APIKey:        testGraphitiKey,
		AllowInsecure: true,
		Timeout:       3 * time.Second,
		QueryTimeout:  2 * time.Second,
	}, store)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	defer func() { _ = client.Shutdown(context.Background()) }()

	svc := knowledgeuc.NewService(client)
	adapter := assistantlightrag.NewSearchAdapter(svc)

	// 1. Active query end-to-end through SearchAdapter:
	//    - routed only to slay_the_spire
	//    - Graphiti relationship backfills managed SourceKey and survives filterEvidenceByGameCode
	//    - outdated "2层中毒" PG chunk is suppressed
	//    - Source == "lightrag" compatibility preserved
	activeEvs, err := adapter.SearchEvidence(context.Background(), "有毒烟雾施加几层中毒", "slay-the-spire", "", "mix", 5)
	if err != nil {
		t.Fatalf("active SearchEvidence: %v", err)
	}
	mu.Lock()
	gotGroups := append([]string(nil), lastGroupIDs...)
	gotPGUUIDs := append([]string(nil), lastPGEpUUIDs...)
	gotHist := lastHistorical
	mu.Unlock()
	if !slices.Equal(gotGroups, []string{"slay_the_spire"}) {
		t.Fatalf("expected physical group [slay_the_spire], got %v", gotGroups)
	}
	if !slices.Contains(gotPGUUIDs, "ep-old-fumes") || !slices.Contains(gotPGUUIDs, "ep-patch-fumes") {
		t.Fatalf("expected PG candidates forwarded with episode_uuid, got %v", gotPGUUIDs)
	}
	if gotHist {
		t.Fatal("active query must not set include_historical")
	}
	var sawRelationship bool
	for _, ev := range activeEvs {
		if ev.Source != "lightrag" {
			t.Fatalf("expected backward-compatible Source=lightrag, got %q", ev.Source)
		}
		if strings.Contains(ev.Content, "2层中毒") {
			t.Fatalf("outdated 2-poison leaked in active query: %+v", activeEvs)
		}
		if strings.Contains(ev.Content, "[relationship") && ev.Title == stsPatchKey {
			sawRelationship = true
		}
	}
	if !sawRelationship {
		t.Fatalf("expected backfilled Graphiti relationship to survive filterEvidenceByGameCode, got %+v", activeEvs)
	}

	// 2. Historical query end-to-end through SearchAdapter renders [historical valid:... invalid:...]
	histEvs, err := adapter.SearchEvidence(context.Background(), "有毒烟雾改版前是几层中毒", "slay-the-spire", "", "mix", 5)
	if err != nil {
		t.Fatalf("historical SearchEvidence: %v", err)
	}
	var sawHistoricalTag bool
	for _, ev := range histEvs {
		if strings.Contains(ev.Content, "historical valid:2026-12-25T08:00:00Z invalid:2026-12-26T00:00:00Z") {
			sawHistoricalTag = true
		}
	}
	if !sawHistoricalTag {
		t.Fatalf("expected [historical ...] marker rendered by SearchAdapter, got %+v", histEvs)
	}

	// 3. Sidecar 503: online search degrades gracefully to PG exact-term chunks, while Health() fails closed!
	mu.Lock()
	sidecarDown = true
	mu.Unlock()
	degraded, err := svc.Search(context.Background(), entity.SearchInput{Query: "有毒烟雾中毒", GameCode: "slay-the-spire", Mode: entity.ModeMix, Limit: 5})
	if err != nil {
		t.Fatalf("expected PG degraded search result on sidecar 503, got err=%v", err)
	}
	if degraded.Provider != "graphiti_degraded_pg" || len(degraded.Items) == 0 {
		t.Fatalf("unexpected degraded result: %+v", degraded)
	}
	if _, err := client.Health(context.Background()); !errors.Is(err, entity.ErrUnavailable) {
		t.Fatalf("expected Health() fail-closed ErrUnavailable when sidecar down, got %v", err)
	}

	// 4. Concurrent searches + context cancellation under -race
	mu.Lock()
	sidecarDown = false
	mu.Unlock()
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			ctx := context.Background()
			if idx%2 == 0 {
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			}
			_, _ = svc.Search(ctx, entity.SearchInput{Query: "中毒", GameCode: "slay-the-spire", Mode: entity.ModeMix, Limit: 3})
		}(i)
	}
	wg.Wait()
}

// V9: Full lifecycle Create (with in-flight replay), Track, List (UPPERCASE), RecoverStaleProcessing,
// Delete (409 on in-flight, 404 idempotent, 500 preserves PG doc), and Shutdown drain under -race.
func TestV9DocumentLifecycleInFlightGuardsDeleteAndDrain(t *testing.T) {
	store := newFakeTruthStore()
	blockIngest := make(chan struct{})
	ingestStarted := make(chan struct{}, 4)

	var (
		mu             sync.Mutex
		deleteStatus   = http.StatusOK
		deletedUUIDs   []string
		ingestAttempts int
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+testGraphitiKey {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Path == "/v1/episodes/ingest" {
			var req struct {
				Episodes []struct {
					SeqIndex int `json:"seq_index"`
				} `json:"episodes"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			ingestStarted <- struct{}{}
			<-blockIngest
			mu.Lock()
			ingestAttempts++
			mu.Unlock()
			results := make([]map[string]any, 0, len(req.Episodes))
			for _, ep := range req.Episodes {
				results = append(results, map[string]any{
					"seq_index":    ep.SeqIndex,
					"episode_uuid": "ep-created-" + string(rune('a'+ep.SeqIndex)),
					"status":       "PROCESSED",
					"error":        "",
				})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"results": results})
			return
		}
		if strings.HasPrefix(r.URL.Path, "/v1/episodes/") && r.Method == http.MethodDelete {
			mu.Lock()
			st := deleteStatus
			deletedUUIDs = append(deletedUUIDs, strings.TrimPrefix(r.URL.Path, "/v1/episodes/"))
			mu.Unlock()
			w.WriteHeader(st)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	client, err := graphiti.NewClient(graphiti.Config{
		BaseURL:       srv.URL,
		APIKey:        testGraphitiKey,
		AllowInsecure: true,
		Timeout:       3 * time.Second,
		IngestTimeout: 5 * time.Second,
	}, store)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	_, sourceKey, envelope, err := entity.NormalizeDraft(entity.DocumentDraft{
		SourceType:  "wiki_guide",
		Title:       "静默猎手攻略",
		GameCode:    "slay-the-spire",
		ContentText: "## 中毒流\n催化剂使目标中毒层数翻倍。",
	})
	if err != nil {
		t.Fatalf("NormalizeDraft: %v", err)
	}

	// 1. Create starts async worker (blocked inside sidecar -> status PROCESSING)
	acc1, err := client.Create(context.Background(), sourceKey, envelope)
	if err != nil || acc1.Replayed {
		t.Fatalf("first Create: acc=%+v err=%v", acc1, err)
	}
	<-ingestStarted

	// 2. Duplicate Create while PROCESSING returns existing TrackID + Replayed=true (no re-enqueue!)
	acc2, err := client.Create(context.Background(), sourceKey, envelope)
	if err != nil || !acc2.Replayed || acc2.TrackID != acc1.TrackID {
		t.Fatalf("in-flight replay mismatch: acc1=%+v acc2=%+v err=%v", acc1, acc2, err)
	}

	// 3. Delete while PROCESSING must fail with entity.ErrConflict (409) to prevent orphan episodes!
	docID := graphiti.StableDocumentID(sourceKey)
	if _, err := client.Delete(context.Background(), docID); !errors.Is(err, entity.ErrConflict) {
		t.Fatalf("expected ErrConflict on in-flight Delete, got %v", err)
	}

	// Release worker and wait for PROCESSED
	close(blockIngest)
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		tr, err := client.Track(context.Background(), acc1.TrackID)
		if err == nil && tr.StatusCounts[knowledgeuc.DocStatusProcessed] == 1 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}

	// 4. UPPERCASE List filter & Track StatusCounts contract
	listed, err := client.List(context.Background(), entity.ListInput{Page: 1, PageSize: 20, Status: "PROCESSED", SortField: "updatedAt", SortDirection: "desc"})
	if err != nil || len(listed.Items) != 1 || listed.Items[0].Status != "PROCESSED" {
		t.Fatalf("expected 1 PROCESSED doc, got %+v err=%v", listed, err)
	}

	// 5. Delete counterexample: Sidecar 500 aborts and PRESERVES PG document for retry!
	mu.Lock()
	deleteStatus = http.StatusInternalServerError
	mu.Unlock()
	if _, err := client.Delete(context.Background(), docID); !errors.Is(err, entity.ErrUnavailable) {
		t.Fatalf("expected ErrUnavailable on sidecar 500 delete, got %v", err)
	}
	if _, err := store.GetDocumentByID(context.Background(), docID); err != nil {
		t.Fatalf("PG document must be preserved when sidecar delete fails: %v", err)
	}

	// 6. Delete idempotency: Sidecar 404 treated as cleaned and deletes PG document!
	mu.Lock()
	deleteStatus = http.StatusNotFound
	mu.Unlock()
	delRes, err := client.Delete(context.Background(), docID)
	if err != nil || delRes.Status != "deleted" {
		t.Fatalf("expected idempotent 404 delete success, got %+v err=%v", delRes, err)
	}
	if _, err := store.GetDocumentByID(context.Background(), docID); !errors.Is(err, entity.ErrNotFound) {
		t.Fatalf("expected PG document deleted, got err=%v", err)
	}

	// 7. RecoverStaleProcessing transitions crash-orphaned PROCESSING rows to FAILED
	staleKey := "xlh-g-slay-the-spire-" + strings.Repeat("d", 64) + ".txt"
	_, _, _, _ = store.CreateOrGetDocument(context.Background(), knowledgeuc.TruthDocument{
		ID:        graphiti.StableDocumentID(staleKey),
		SourceKey: staleKey,
		GameCode:  "slay-the-spire",
		GroupID:   "slay_the_spire",
		Status:    knowledgeuc.DocStatusProcessing,
		TrackID:   graphiti.StableTrackID(staleKey),
	}, []knowledgeuc.TruthEpisode{{SeqIndex: 0, Status: knowledgeuc.DocStatusPending}})
	recovered, err := client.RecoverStaleProcessing(context.Background())
	if err != nil || recovered != 1 {
		t.Fatalf("expected 1 recovered stale doc, got n=%d err=%v", recovered, err)
	}
	staleDoc, _ := store.GetDocumentBySourceKey(context.Background(), staleKey)
	if staleDoc.Status != knowledgeuc.DocStatusFailed || staleDoc.FailureCode != "interrupted_on_restart" {
		t.Fatalf("unexpected recovered doc state: %+v", staleDoc)
	}

	if err := client.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
}

// V4: Multi-UUID ordered batch source backfill (two registered UUIDs, empty primary, legacy single-field,
// all-unregistered orphan-only non-fabrication, non-cancel DB error fallback), cross-layer Service.Search
// limit=3/4/5 and assistant SearchAdapter end-to-end assertions, plus ctx cancellation propagation under -race.
func TestV4MultiUUIDSourceBackfillCrossLayerFilterAndCancellation(t *testing.T) {
	store := newFakeTruthStore()
	stsKey1 := "xlh-g-slay-the-spire-" + strings.Repeat("1", 64) + ".txt"
	stsKey2 := "xlh-g-slay-the-spire-" + strings.Repeat("2", 64) + ".txt"
	stsKeyLegacy := "xlh-g-slay-the-spire-" + strings.Repeat("3", 64) + ".txt"

	seedDoc := func(sourceKey, gameCode, patchVer, epUUID, content string) {
		doc := knowledgeuc.TruthDocument{
			ID:           graphiti.StableDocumentID(sourceKey),
			SourceKey:    sourceKey,
			GameCode:     gameCode,
			GroupID:      graphiti.GroupIDForGame(gameCode),
			SourceType:   "wiki_guide",
			Title:        "doc-" + patchVer,
			PatchVersion: patchVer,
			Status:       knowledgeuc.DocStatusProcessed,
			TrackID:      graphiti.StableTrackID(sourceKey),
		}
		ep := knowledgeuc.TruthEpisode{
			SeqIndex:     0,
			HeadingPath:  "核心机制",
			Content:      content,
			SearchTokens: graphiti.ExtractSearchTokens(content, 256),
			EpisodeUUID:  epUUID,
			Status:       knowledgeuc.DocStatusProcessed,
		}
		_, _, _, _ = store.CreateOrGetDocument(context.Background(), doc, []knowledgeuc.TruthEpisode{ep})
	}
	seedDoc(stsKey1, "slay-the-spire", "2.4", "ep-reg-1", "故障机器人集中属性可以增强充能球效果。")
	seedDoc(stsKey2, "slay-the-spire", "2.3", "ep-reg-2", "充能球被动触发与激发机制详解。")
	seedDoc(stsKeyLegacy, "slay-the-spire", "2.2", "ep-reg-legacy", "兼容单字段引用的旧版攻略。")

	var (
		mu       sync.Mutex
		scenario = "multi"
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+testGraphitiKey {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Path != "/v1/search" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		mu.Lock()
		sc := scenario
		mu.Unlock()

		var items []map[string]any
		switch sc {
		case "multi":
			items = []map[string]any{
				{
					"kind":         "chunk",
					"text":         "正文段落0",
					"episode_uuid": "ep-chunk-keyed",
					"source_key":   stsKey1,
					"score":        0.99,
				},
				{
					"kind":          "relationship",
					"text":          "双已登记有序边：集中增强充能球",
					"episode_uuid":  "ep-old",
					"episode_uuids": []string{"ep-old", "ep-reg-1", "ep-reg-2"},
					"source_key":    "",
					"score":         0.92,
					"attributes":    map[string]string{"relation": "ENHANCES", "group_id": "slay_the_spire"},
				},
				{
					"kind":          "relationship",
					"text":          "首空次已登记边：激发充能球",
					"episode_uuid":  "",
					"episode_uuids": []string{"", "ep-old", "ep-reg-2"},
					"source_key":    "",
					"score":         0.88,
					"attributes":    map[string]string{"relation": "TRIGGERS", "group_id": "slay_the_spire"},
				},
				{
					"kind":         "relationship",
					"text":         "旧侧车单字段兼容边",
					"episode_uuid": "ep-reg-legacy",
					"source_key":   "",
					"score":        0.85,
					"attributes":   map[string]string{"relation": "COMPAT", "group_id": "slay_the_spire"},
				},
				{
					"kind":          "relationship",
					"text":          "仅指向未登记旧节点的边",
					"episode_uuid":  "ep-orphan-only",
					"episode_uuids": []string{"ep-orphan-only", "ep-orphan-2"},
					"source_key":    "",
					"score":         0.80,
					"attributes":    map[string]string{"relation": "ORPHAN", "group_id": "slay_the_spire"},
				},
			}
		case "new_order":
			// Fixed sidecar order: grounded relationship at slot 1 (2nd item), entity at slot 5 (6th item).
			items = []map[string]any{
				{"kind": "chunk", "text": "c1", "episode_uuid": "ep-c1", "source_key": stsKey1, "score": 0.99},
				{
					"kind":          "relationship",
					"text":          "集中属性增强充能球效果",
					"episode_uuid":  "ep-old",
					"episode_uuids": []string{"ep-old", "ep-reg-1", "ep-reg-2"},
					"source_key":    "",
					"score":         0.72,
					"attributes":    map[string]string{"relation": "ENHANCES", "group_id": "slay_the_spire"},
				},
				{"kind": "chunk", "text": "c2", "episode_uuid": "ep-c2", "source_key": stsKey1, "score": 0.93},
				{"kind": "chunk", "text": "c3", "episode_uuid": "ep-c3", "source_key": stsKey2, "score": 0.88},
				{"kind": "chunk", "text": "c4", "episode_uuid": "ep-c4", "source_key": stsKey2, "score": 0.85},
				{"kind": "entity", "text": "E1: 故障机器人", "episode_uuid": "", "source_key": "", "score": 0.95},
			}
		case "old_order":
			// Broken legacy order (line-159 re-sort): entity at slot 1, grounded relationship pushed to slot 5.
			items = []map[string]any{
				{"kind": "chunk", "text": "c1", "episode_uuid": "ep-c1", "source_key": stsKey1, "score": 0.99},
				{"kind": "entity", "text": "E1: 故障机器人", "episode_uuid": "", "source_key": "", "score": 0.95},
				{"kind": "chunk", "text": "c2", "episode_uuid": "ep-c2", "source_key": stsKey1, "score": 0.93},
				{"kind": "chunk", "text": "c3", "episode_uuid": "ep-c3", "source_key": stsKey2, "score": 0.88},
				{"kind": "chunk", "text": "c4", "episode_uuid": "ep-c4", "source_key": stsKey2, "score": 0.85},
				{
					"kind":          "relationship",
					"text":          "集中属性增强充能球效果",
					"episode_uuid":  "ep-old",
					"episode_uuids": []string{"ep-old", "ep-reg-1", "ep-reg-2"},
					"source_key":    "",
					"score":         0.72,
					"attributes":    map[string]string{"relation": "ENHANCES", "group_id": "slay_the_spire"},
				},
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"items":              items,
			"include_historical": false,
			"rerank_degraded":    false,
		})
	}))
	defer srv.Close()

	client, err := graphiti.NewClient(graphiti.Config{
		BaseURL:       srv.URL,
		APIKey:        testGraphitiKey,
		AllowInsecure: true,
		Timeout:       3 * time.Second,
		QueryTimeout:  2 * time.Second,
	}, store)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	defer func() { _ = client.Shutdown(context.Background()) }()

	svc := knowledgeuc.NewService(client)
	adapter := assistantlightrag.NewSearchAdapter(svc)

	// 1) Multi-UUID deterministic order, single batched deduplicated call, legacy compat, and orphan non-fabrication.
	res, err := client.Search(context.Background(), entity.SearchInput{
		Query:    "充能球",
		GameCode: "slay-the-spire",
		Mode:     entity.ModeMix,
		Limit:    10,
	})
	if err != nil {
		t.Fatalf("client.Search multi: %v", err)
	}
	store.mu.Lock()
	calls := store.resolveCalls
	gotArgs := append([]string(nil), store.lastResolveArgs...)
	store.mu.Unlock()
	if calls != 1 {
		t.Fatalf("expected exactly 1 batched ResolveEpisodeSources call, got %d", calls)
	}
	wantArgs := []string{"ep-old", "ep-reg-1", "ep-reg-2", "ep-reg-legacy", "ep-orphan-only", "ep-orphan-2"}
	if !slices.Equal(gotArgs, wantArgs) {
		t.Fatalf("expected deduplicated resolve args %v (excluding keyed chunk), got %v", wantArgs, gotArgs)
	}
	if len(res.Items) != 5 {
		t.Fatalf("expected 5 items, got %d", len(res.Items))
	}
	// Item 1: two registered UUIDs ["ep-old", "ep-reg-1", "ep-reg-2"] -> MUST deterministically pick ep-reg-1!
	if res.Items[1].SourceKey != stsKey1 || res.Items[1].ReferenceID != "ep-reg-1" || res.Items[1].Attributes["patch_version"] != "2.4" {
		t.Fatalf("ordered multi-UUID backfill mismatch: %+v", res.Items[1])
	}
	// Item 2: empty primary + ["", "ep-old", "ep-reg-2"] -> picks ep-reg-2
	if res.Items[2].SourceKey != stsKey2 || res.Items[2].ReferenceID != "ep-reg-2" || res.Items[2].Attributes["patch_version"] != "2.3" {
		t.Fatalf("empty-primary multi-UUID backfill mismatch: %+v", res.Items[2])
	}
	// Item 3: legacy single episode_uuid backward compatibility
	if res.Items[3].SourceKey != stsKeyLegacy || res.Items[3].ReferenceID != "ep-reg-legacy" || res.Items[3].Attributes["patch_version"] != "2.2" {
		t.Fatalf("legacy single episode_uuid backfill mismatch: %+v", res.Items[3])
	}
	// Item 4: all-unregistered orphan-only edge -> MUST keep SourceKey="" and original ReferenceID, never fabricate
	if res.Items[4].SourceKey != "" || res.Items[4].ReferenceID != "ep-orphan-only" {
		t.Fatalf("orphan-only edge must stay unkeyed with original ReferenceID: %+v", res.Items[4])
	}

	// Verify through Service.Search that orphan-only edge falls into neutral (after all matched items).
	svcRes, err := svc.Search(context.Background(), entity.SearchInput{
		Query:    "充能球",
		GameCode: "slay-the-spire",
		Mode:     entity.ModeMix,
		Limit:    5,
	})
	if err != nil {
		t.Fatalf("svc.Search multi: %v", err)
	}
	if len(svcRes.Items) != 5 || svcRes.Items[4].SourceKey != "" || svcRes.Items[4].ReferenceID != "ep-orphan-only" {
		t.Fatalf("expected orphan-only edge placed in neutral at tail, got %+v", svcRes.Items)
	}

	// 2) Non-cancel ResolveEpisodeSources DB error: graceful fallback, SourceKey="" & ReferenceID preserved.
	store.mu.Lock()
	store.resolveErr = errors.New("temporary db hiccup")
	store.mu.Unlock()
	errRes, err := client.Search(context.Background(), entity.SearchInput{
		Query:    "充能球",
		GameCode: "slay-the-spire",
		Mode:     entity.ModeMix,
		Limit:    10,
	})
	store.mu.Lock()
	store.resolveErr = nil
	store.mu.Unlock()
	if err != nil {
		t.Fatalf("expected graceful fallback on non-cancel ResolveEpisodeSources error, got %v", err)
	}
	if errRes.Items[1].SourceKey != "" || errRes.Items[1].ReferenceID != "ep-old" {
		t.Fatalf("non-cancel DB error must keep SourceKey empty and original ReferenceID, got %+v", errRes.Items[1])
	}

	// 3) Cross-layer Service.Search(limit=3/4/5) new order vs old order counterexample + SearchAdapter.SearchEvidence.
	mu.Lock()
	scenario = "new_order"
	mu.Unlock()
	for _, lim := range []int{3, 4, 5} {
		got, err := svc.Search(context.Background(), entity.SearchInput{
			Query:    "充能球",
			GameCode: "slay-the-spire",
			Mode:     entity.ModeMix,
			Limit:    lim,
		})
		if err != nil {
			t.Fatalf("svc.Search new_order limit=%d: %v", lim, err)
		}
		if len(got.Items) != lim || got.Items[1].Kind != "relationship" || got.Items[1].SourceKey != stsKey1 || got.Items[1].ReferenceID != "ep-reg-1" {
			t.Fatalf("new_order limit=%d expected backfilled relationship at index 1, got %+v", lim, got.Items)
		}
	}
	// Assistant SearchAdapter end-to-end with gameCode non-empty and empty at limit=5.
	for _, gc := range []string{"slay-the-spire", ""} {
		evs, err := adapter.SearchEvidence(context.Background(), "充能球", gc, "", "mix", 5)
		if err != nil {
			t.Fatalf("SearchEvidence(gameCode=%q): %v", gc, err)
		}
		var foundRel bool
		for _, ev := range evs {
			if ev.Title == stsKey1 && strings.Contains(ev.Content, "[relationship") && strings.Contains(ev.Content, "patch:2.4") {
				foundRel = true
			}
		}
		if !foundRel {
			t.Fatalf("SearchEvidence(gameCode=%q) missing backfilled relationship with Title & patch tag: %+v", gc, evs)
		}
	}

	// Counterexample: old order with entity at slot 1 drops relationship completely at limit=3 and limit=4!
	mu.Lock()
	scenario = "old_order"
	mu.Unlock()
	for _, lim := range []int{3, 4} {
		got, err := svc.Search(context.Background(), entity.SearchInput{
			Query:    "充能球",
			GameCode: "slay-the-spire",
			Mode:     entity.ModeMix,
			Limit:    lim,
		})
		if err != nil {
			t.Fatalf("svc.Search old_order limit=%d: %v", lim, err)
		}
		for _, it := range got.Items {
			if it.Kind == "relationship" {
				t.Fatalf("old_order counterexample expected relationship evicted at limit=%d, got %+v", lim, got.Items)
			}
		}
	}

	// 4) Explicit context cancellation propagation on BOTH sidecar call AND ResolveEpisodeSources call!
	mu.Lock()
	scenario = "multi"
	mu.Unlock()
	canceledCtx, cancelNow := context.WithCancel(context.Background())
	cancelNow()
	if got, err := svc.Search(canceledCtx, entity.SearchInput{Query: "充能球", GameCode: "slay-the-spire", Mode: entity.ModeMix, Limit: 5}); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled on canceled sidecar search (not degraded PG), got res=%+v err=%v", got, err)
	}

	resolveCtx, cancelInResolve := context.WithCancel(context.Background())
	store.mu.Lock()
	store.resolveHook = func(_ context.Context, _ []string) error {
		cancelInResolve()
		return context.Canceled
	}
	store.mu.Unlock()
	if got, err := svc.Search(resolveCtx, entity.SearchInput{Query: "充能球", GameCode: "slay-the-spire", Mode: entity.ModeMix, Limit: 5}); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled propagated from ResolveEpisodeSources, got res=%+v err=%v", got, err)
	}
	store.mu.Lock()
	store.resolveHook = nil
	store.mu.Unlock()

	// 5) Concurrent multi-UUID searches under -race.
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got, searchErr := svc.Search(context.Background(), entity.SearchInput{
				Query:    "充能球",
				GameCode: "slay-the-spire",
				Mode:     entity.ModeMix,
				Limit:    5,
			})
			if searchErr != nil || len(got.Items) != 5 {
				t.Errorf("concurrent multi-UUID search failed: len=%d err=%v", len(got.Items), searchErr)
			}
		}()
	}
	wg.Wait()
}

func TestV4MetricsAndDegradedErrorClassification(t *testing.T) {
	var (
		mu           sync.Mutex
		healthOK     = true
		searchStatus = http.StatusOK
		graphBadJSON = false
		canaryQuery  = "CANARY_SECRET_QUERY_99481"
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		hOK := healthOK
		sStatus := searchStatus
		badJSON := graphBadJSON
		mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/health":
			if !hOK {
				w.WriteHeader(http.StatusServiceUnavailable)
				_, _ = w.Write([]byte(`{"status":"degraded"}`))
				return
			}
			_, _ = w.Write([]byte(`{"status":"ok","graphiti_version":"1.0.1","falkordb_rss_bytes":1024}`))
		case "/v1/episodes/ingest":
			_, _ = w.Write([]byte(`{"mode":"bulk","results":[{"seq_index":0,"episode_uuid":"ep-metrics-1","status":"PROCESSED"}]}`))
		case "/v1/search":
			if sStatus != http.StatusOK {
				w.WriteHeader(sStatus)
				_, _ = w.Write([]byte(`{"detail":"sidecar down"}`))
				return
			}
			_, _ = w.Write([]byte(`{"items":[{"kind":"chunk","text":"ok","episode_uuid":"ep-1","source_key":"xlh-g-demo-1.txt","score":0.9}],"include_historical":false,"rerank_degraded":false}`))
		case "/v1/graph/labels":
			_, _ = w.Write([]byte(`{"labels":["催化剂(Catalyst)","中毒"]}`))
		case "/v1/graph/snapshot":
			if badJSON {
				_, _ = w.Write([]byte(`<html>not json</html>`))
				return
			}
			_, _ = w.Write([]byte(`{"label":"*","is_truncated":false,"nodes":[{"id":"n1","label":"催化剂","entity_type":"Skill","descriptions":["desc"]}],"edges":[{"id":"e1","source":"n1","target":"n1","keywords":"K","description":"D","weight":1,"valid_at":"2026-12-26T00:00:00Z","invalid_at":"2026-12-27T00:00:00Z"}]}`))
		default:
			if r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/v1/episodes/") {
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(`{"deleted":true}`))
				return
			}
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	store := newFakeTruthStore()
	// Seed >20 documents across all 4 statuses (total 25) to prove full-table aggregation (no 20-item page truncation).
	statuses := []struct {
		status string
		count  int
	}{
		{knowledgeuc.DocStatusProcessed, 18},
		{knowledgeuc.DocStatusFailed, 3},
		{knowledgeuc.DocStatusPending, 2},
		{knowledgeuc.DocStatusProcessing, 2},
	}
	docIdx := 0
	for _, st := range statuses {
		for i := 0; i < st.count; i++ {
			docIdx++
			id := fmt.Sprintf("doc-seed-%02d", docIdx)
			sk := "xlh-g-demo-" + id + ".txt"
			store.docs[id] = knowledgeuc.TruthDocument{
				ID: id, SourceKey: sk, GameCode: "demo", GroupID: "demo",
				Status: st.status, TrackID: "trk-" + id,
			}
			store.bySource[sk] = id
		}
	}

	reg := platformmetrics.NewRegistry()
	client, err := graphiti.NewClient(graphiti.Config{
		BaseURL:       srv.URL,
		APIKey:        testGraphitiKey,
		AllowInsecure: true,
		Timeout:       2 * time.Second,
		QueryTimeout:  2 * time.Second,
		IngestTimeout: 2 * time.Second,
		Metrics:       reg,
	}, store)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	defer func() { _ = client.Shutdown(context.Background()) }()

	ctx := context.Background()
	// 1. Health OK -> sets BOTH SetLightRAGHealth & SetLightRAGBackend + refreshes >20 document counts.
	if _, err := client.Health(ctx); err != nil {
		t.Fatalf("Health OK: %v", err)
	}
	prom := string(reg.Prometheus())
	if !strings.Contains(prom, "xiaolanhe_lightrag_service_healthy 1") {
		t.Fatalf("expected xiaolanhe_lightrag_service_healthy 1 in:\n%s", prom)
	}
	obsSnap := adminobsruntime.NewMetricsAdapter(reg).Snapshot().LightRAG
	if !obsSnap.Healthy || obsSnap.Documents["processed"] != 18 || obsSnap.Documents["failed"] != 3 || obsSnap.Documents["pending"] != 2 || obsSnap.Documents["processing"] != 2 {
		t.Fatalf("unexpected healthy/document snapshot via adminobs adapter: %+v", obsSnap)
	}

	// 2. CountDocumentsByStatus error inside Health must NOT break Health or flip Healthy=false.
	store.mu.Lock()
	store.countStatusErr = errors.New("pg temporary timeout")
	store.mu.Unlock()
	if _, err := client.Health(ctx); err != nil {
		t.Fatalf("Health must degrade CountDocumentsByStatus error gracefully: %v", err)
	}
	if !adminobsruntime.NewMetricsAdapter(reg).Snapshot().LightRAG.Healthy {
		t.Fatal("Health remained OK so Healthy gauge must remain true")
	}
	store.mu.Lock()
	store.countStatusErr = nil
	store.mu.Unlock()

	// 3. Health healthy -> unhealthy transition resets BOTH service_healthy=0 AND Snapshot.LightRAG.Healthy=false.
	mu.Lock()
	healthOK = false
	mu.Unlock()
	if _, err := client.Health(ctx); err == nil {
		t.Fatal("expected Health failure when sidecar returns 503")
	}
	promUnhealthy := string(reg.Prometheus())
	if !strings.Contains(promUnhealthy, "xiaolanhe_lightrag_service_healthy 0") {
		t.Fatalf("expected xiaolanhe_lightrag_service_healthy 0 after outage:\n%s", promUnhealthy)
	}
	if adminobsruntime.NewMetricsAdapter(reg).Snapshot().LightRAG.Healthy {
		t.Fatal("expected Snapshot.LightRAG.Healthy=false after Health failure")
	}
	mu.Lock()
	healthOK = true
	mu.Unlock()
	if _, err := client.Health(ctx); err != nil {
		t.Fatalf("Health recovery: %v", err)
	}

	// 4. Search OK + Search degraded-to-PG (must count as error, NEVER ok!) + canary non-leakage.
	if _, err := client.Search(ctx, entity.SearchInput{Query: canaryQuery, GameCode: "demo", Mode: entity.ModeMix, Limit: 5}); err != nil {
		t.Fatalf("Search OK: %v", err)
	}
	beforeErrs := adminobsruntime.NewMetricsAdapter(reg).Snapshot().LightRAG.ErrorRequests
	mu.Lock()
	searchStatus = http.StatusInternalServerError
	mu.Unlock()
	degradedRes, err := client.Search(ctx, entity.SearchInput{Query: canaryQuery, GameCode: "demo", Mode: entity.ModeMix, Limit: 5})
	if err != nil || degradedRes.Provider != "graphiti_degraded_pg" {
		t.Fatalf("expected PG degraded search result, got res=%+v err=%v", degradedRes, err)
	}
	afterSnap := adminobsruntime.NewMetricsAdapter(reg).Snapshot().LightRAG
	if afterSnap.ErrorRequests != beforeErrs+1 {
		t.Fatalf("degraded PG search must increment ErrorRequests (not ok): before=%d after=%d", beforeErrs, afterSnap.ErrorRequests)
	}
	if afterSnap.QueriesTotal != 2 {
		t.Fatalf("expected QueriesTotal=2 (1 ok + 1 degraded unavailable), got %d", afterSnap.QueriesTotal)
	}

	// 5. CRUD + Graph operations + contract error preservation (%w not %v).
	if _, err := client.List(ctx, entity.ListInput{Page: 1, PageSize: 20}); err != nil {
		t.Fatalf("List: %v", err)
	}
	if _, err := client.Track(ctx, "trk-doc-seed-01"); err != nil {
		t.Fatalf("Track: %v", err)
	}
	accepted, err := client.Create(ctx, "xlh-g-demo-new-metrics.txt", "Source-Type: wiki_guide\nGame-Code: demo\nTitle: Metrics Doc\n\n## Section\nBody text for metrics test.")
	if err != nil || accepted.TrackID == "" {
		t.Fatalf("Create: accepted=%+v err=%v", accepted, err)
	}
	if _, err := client.Delete(ctx, "doc-seed-01"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if labels, err := client.GraphLabelsScoped(ctx, "demo"); err != nil || len(labels) != 2 {
		t.Fatalf("GraphLabelsScoped: labels=%v err=%v", labels, err)
	}
	snap, err := client.GraphScoped(ctx, entity.GraphInput{Label: "*", GameCode: "demo", IncludeHistorical: true})
	if err != nil || len(snap.Edges) != 1 || snap.Edges[0].ValidAt != "2026-12-26T00:00:00Z" || snap.Edges[0].InvalidAt != "2026-12-27T00:00:00Z" {
		t.Fatalf("GraphScoped temporal edge decode mismatch: snap=%+v err=%v", snap, err)
	}
	mu.Lock()
	graphBadJSON = true
	mu.Unlock()
	if _, err := client.GraphScoped(ctx, entity.GraphInput{Label: "*", GameCode: "demo"}); !errors.Is(err, entity.ErrContract) {
		t.Fatalf("expected wrapped entity.ErrContract on malformed graph JSON, got %v", err)
	}

	finalProm := string(reg.Prometheus())
	for _, want := range []string{
		`xiaolanhe_lightrag_requests_total{operation="health",outcome="ok"}`,
		`xiaolanhe_lightrag_requests_total{operation="query",outcome="ok"} 1`,
		`xiaolanhe_lightrag_requests_total{operation="query",outcome="unavailable"} 1`,
		`xiaolanhe_lightrag_requests_total{operation="document_create",outcome="ok"} 1`,
		`xiaolanhe_lightrag_requests_total{operation="document_track",outcome="ok"} 1`,
		`xiaolanhe_lightrag_requests_total{operation="document_list",outcome="ok"} 1`,
		`xiaolanhe_lightrag_requests_total{operation="document_delete",outcome="ok"} 1`,
		`xiaolanhe_lightrag_requests_total{operation="graph_labels",outcome="ok"} 1`,
		`xiaolanhe_lightrag_requests_total{operation="graph_snapshot",outcome="ok"} 1`,
		`xiaolanhe_lightrag_requests_total{operation="graph_snapshot",outcome="contract"} 1`,
	} {
		if !strings.Contains(finalProm, want) {
			t.Fatalf("missing metric line %q in:\n%s", want, finalProm)
		}
	}
	if strings.Contains(finalProm, `operation="other"`) || strings.Contains(finalProm, `operation="unknown"`) {
		t.Fatalf("graph operations must not collapse to other/unknown:\n%s", finalProm)
	}
	if strings.Contains(finalProm, canaryQuery) {
		t.Fatalf("canary query leaked into Prometheus output:\n%s", finalProm)
	}
}
