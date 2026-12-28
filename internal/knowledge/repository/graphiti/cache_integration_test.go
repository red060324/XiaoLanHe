package graphiti_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	redisclient "github.com/redis/go-redis/v9"

	"github.com/red060324/XiaoLanHe/internal/knowledge/entity"
	"github.com/red060324/XiaoLanHe/internal/knowledge/repository/graphiti"
	knowledgepg "github.com/red060324/XiaoLanHe/internal/knowledge/repository/postgres"
	knowledgeredis "github.com/red060324/XiaoLanHe/internal/knowledge/repository/redis"
	knowledgeuc "github.com/red060324/XiaoLanHe/internal/knowledge/usecase"
	platformmetrics "github.com/red060324/XiaoLanHe/internal/platform/metrics"
	postgresmigrations "github.com/red060324/XiaoLanHe/migrations/postgres"
)

func TestGraphitiCacheAndHybridVersionIntegration(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("XLH_POSTGRES_TEST_DSN"))
	redisURL := strings.TrimSpace(os.Getenv("XLH_TEST_REDIS_URL"))
	if dsn == "" || redisURL == "" {
		t.Skip("XLH_POSTGRES_TEST_DSN and XLH_TEST_REDIS_URL are both required")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("pgxpool.New: %v", err)
	}
	defer pool.Close()

	raw007, err := postgresmigrations.Files.ReadFile("007_knowledge_graphiti_store.sql")
	if err != nil {
		t.Fatalf("read 007 migration: %v", err)
	}
	if _, err := pool.Exec(ctx, string(raw007)); err != nil {
		t.Fatalf("exec 007 migration: %v", err)
	}
	if _, err := pool.Exec(ctx, `TRUNCATE TABLE knowledge_document_episodes, knowledge_documents CASCADE`); err != nil {
		t.Fatalf("truncate knowledge tables: %v", err)
	}

	opts, err := redisclient.ParseURL(redisURL)
	if err != nil {
		t.Fatalf("redis ParseURL: %v", err)
	}
	rcli := redisclient.NewClient(opts)
	defer rcli.Close()
	if err := rcli.Ping(ctx).Err(); err != nil {
		t.Fatalf("redis ping: %v", err)
	}

	prefix := "xlh_joint_kb_" + time.Now().Format("150405.000000")
	t.Cleanup(func() {
		iter := rcli.Scan(context.Background(), 0, prefix+":*", 100).Iterator()
		for iter.Next(context.Background()) {
			_ = rcli.Del(context.Background(), iter.Val()).Err()
		}
	})

	var searchCalls atomic.Int32
	var failSecondDelete atomic.Bool
	var deleteCalls atomic.Int32
	var partialIngestFail atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/v1/search":
			n := searchCalls.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"items": []map[string]any{
					{"kind": "chunk", "text": "joint-answer-" + strconv.Itoa(int(n)), "source_key": "xlh-g-demo-01.txt"},
				},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/v1/episodes/ingest":
			var req struct {
				Episodes []struct {
					SeqIndex int `json:"seq_index"`
				} `json:"episodes"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			results := make([]map[string]any, 0, len(req.Episodes))
			for idx, ep := range req.Episodes {
				if partialIngestFail.Load() && idx > 0 {
					results = append(results, map[string]any{
						"seq_index": ep.SeqIndex,
						"status":    "FAILED",
						"error":     "injected partial ingest failure",
					})
					continue
				}
				results = append(results, map[string]any{
					"seq_index":    ep.SeqIndex,
					"episode_uuid": "ep-ing-" + strconv.Itoa(ep.SeqIndex),
					"status":       "PROCESSED",
				})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"results": results})
		case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/v1/episodes/"):
			if failSecondDelete.Load() && deleteCalls.Add(1) == 2 {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			w.WriteHeader(http.StatusOK)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	pgStore := knowledgepg.NewStore(pool)
	searchCache := knowledgeredis.NewSearchCache(rcli, prefix)
	reg := platformmetrics.NewRegistry()
	client, err := graphiti.NewClient(graphiti.Config{
		BaseURL:            srv.URL,
		APIKey:             strings.Repeat("k", 32),
		AllowInsecure:      true,
		Metrics:            reg,
		SearchCache:        searchCache,
		SearchCacheEnabled: true,
		SearchCacheTTL:     time.Hour,
		VersionCacheTTL:    80 * time.Millisecond, // fast expiry for deterministic cross-process test
	}, pgStore)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	defer func() { _ = client.Shutdown(context.Background()) }()

	// Seed 1 PROCESSED document with 2 episodes directly into PG.
	seedDoc := func(id, sha, status string, epUUIDs ...string) {
		t.Helper()
		_, err := pool.Exec(ctx, `
			INSERT INTO knowledge_documents(
				id, source_key, game_code, group_id, source_type, title,
				content_sha256, content_text, content_length, chunks_count, status, track_id
			) VALUES ($1, $2, 'demo', 'game_demo', 'guide', $3, $4, 'body', 4, $5, $6, 'trk-joint')
		`, id, "xlh-g-demo-"+id+".txt", id, sha, len(epUUIDs), status)
		if err != nil {
			t.Fatalf("insert doc %s: %v", id, err)
		}
		for i, u := range epUUIDs {
			_, err := pool.Exec(ctx, `
				INSERT INTO knowledge_document_episodes(
					document_id, seq_index, heading_path, content, search_tokens, episode_uuid, status
				) VALUES ($1, $2, 'h', 'body', ARRAY['boss'], $3, 'PROCESSED')
			`, id, i, u)
			if err != nil {
				t.Fatalf("insert ep %s#%d: %v", id, i, err)
			}
		}
	}
	seedDoc("doc-1", strings.Repeat("a", 64), knowledgeuc.DocStatusProcessed, "ep-1", "ep-2")

	// 1. Cold miss -> hot hit on real PG + real Redis.
	q := entity.SearchInput{Query: "Boss 怎么打？", GameCode: "demo", Limit: 5}
	res1, err := client.Search(ctx, q)
	if err != nil || searchCalls.Load() != 1 || res1.Items[0].Text != "joint-answer-1" {
		t.Fatalf("cold search: calls=%d res=%+v err=%v", searchCalls.Load(), res1, err)
	}
	res2, err := client.Search(ctx, q)
	if err != nil || searchCalls.Load() != 1 || res2.Items[0].Text != "joint-answer-1" {
		t.Fatalf("hot hit failed: calls=%d res=%+v err=%v", searchCalls.Load(), res2, err)
	}

	// 2. 2-episode partial delete failure -> PG row still present, Redis BumpGeneration invalidates immediately!
	failSecondDelete.Store(true)
	if _, err := client.Delete(ctx, "doc-1"); err == nil {
		t.Fatal("expected partial delete error on episode #2")
	}
	res3, err := client.Search(ctx, q)
	if err != nil || searchCalls.Load() != 2 || res3.Items[0].Text != "joint-answer-2" {
		t.Fatalf("partial delete must invalidate cache immediately: calls=%d res=%+v err=%v", searchCalls.Load(), res3, err)
	}

	// 3. Full delete -> immediate invalidation and NEVER regresses to historical key.
	failSecondDelete.Store(false)
	if _, err := client.Delete(ctx, "doc-1"); err != nil {
		t.Fatalf("full delete err=%v", err)
	}
	res4, err := client.Search(ctx, q)
	if err != nil || searchCalls.Load() != 3 || res4.Items[0].Text != "joint-answer-3" {
		t.Fatalf("full delete must invalidate cache immediately without regressing: calls=%d res=%+v err=%v", searchCalls.Load(), res4, err)
	}

	// 4. Cross-process offline CLI write directly to PG (bypassing Redis) -> auto invalidates after VersionCacheTTL!
	seedDoc("doc-offline", strings.Repeat("b", 64), knowledgeuc.DocStatusProcessed, "ep-off-1")
	time.Sleep(100 * time.Millisecond)
	res5, err := client.Search(ctx, q)
	if err != nil || searchCalls.Load() != 4 || res5.Items[0].Text != "joint-answer-4" {
		t.Fatalf("cross-process PG insert must auto-invalidate cache: calls=%d res=%+v err=%v", searchCalls.Load(), res5, err)
	}

	waitTrack := func(trackID, wantStatus string) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			tr, err := client.Track(ctx, trackID)
			if err == nil && len(tr.Documents) > 0 && strings.EqualFold(tr.Documents[0].Status, wantStatus) {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatalf("track %s did not reach status %s", trackID, wantStatus)
	}

	// 5. In-process Create -> FinalizeDocumentStatus(PROCESSED) invalidates immediately (without waiting for VersionCacheTTL).
	accOK, err := client.Create(ctx, "xlh-g-demo-live-ok.txt", "---\ngame_code: demo\nsource_type: wiki_guide\ntitle: Live OK\n---\n# Section 1\nBoss 攻略正文。")
	if err != nil {
		t.Fatalf("Create live-ok: %v", err)
	}
	waitTrack(accOK.TrackID, knowledgeuc.DocStatusProcessed)
	res6, err := client.Search(ctx, q)
	if err != nil || searchCalls.Load() != 5 || res6.Items[0].Text != "joint-answer-5" {
		t.Fatalf("in-process PROCESSED ingest must invalidate cache immediately: calls=%d res=%+v err=%v", searchCalls.Load(), res6, err)
	}

	// 6. In-process partial ingest failure (chunk #0 PROCESSED, chunk #1 FAILED -> doc FAILED with ingestedCount>0) invalidates immediately!
	partialIngestFail.Store(true)
	longPara := strings.Repeat("黑神话悟空百眼魔君金光破解步骤说明。", 60)
	accPartial, err := client.Create(ctx, "xlh-g-demo-live-partial.txt", "---\ngame_code: demo\nsource_type: wiki_guide\ntitle: Live Partial\n---\n# Phase 1\n"+longPara+"\n\n# Phase 2\n"+longPara)
	if err != nil {
		t.Fatalf("Create live-partial: %v", err)
	}
	waitTrack(accPartial.TrackID, knowledgeuc.DocStatusFailed)
	res7, err := client.Search(ctx, q)
	if err != nil || searchCalls.Load() != 6 || res7.Items[0].Text != "joint-answer-6" {
		t.Fatalf("partial ingest failure with ingestedCount>0 must invalidate cache immediately: calls=%d res=%+v err=%v", searchCalls.Load(), res7, err)
	}
}
