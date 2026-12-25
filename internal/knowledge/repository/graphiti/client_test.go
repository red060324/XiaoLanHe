package graphiti_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	assistantlightrag "github.com/red060324/XiaoLanHe/internal/assistant/repository/lightrag"
	"github.com/red060324/XiaoLanHe/internal/knowledge/entity"
	"github.com/red060324/XiaoLanHe/internal/knowledge/repository/graphiti"
	knowledgeuc "github.com/red060324/XiaoLanHe/internal/knowledge/usecase"
)

const testGraphitiKey = "0123456789abcdef0123456789abcdef"

// fakeTruthStore is a concurrency-safe in-memory TruthStore for deterministic -race unit tests.
type fakeTruthStore struct {
	mu       sync.Mutex
	docs     map[string]knowledgeuc.TruthDocument
	bySource map[string]string
	episodes map[string][]knowledgeuc.TruthEpisode
	nextEpID int64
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

func (f *fakeTruthStore) ResolveEpisodeSources(_ context.Context, episodeUUIDs []string) (map[string]knowledgeuc.TruthEpisodeSource, error) {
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
