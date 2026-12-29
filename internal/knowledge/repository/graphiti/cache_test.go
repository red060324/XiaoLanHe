package graphiti_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/red060324/XiaoLanHe/internal/knowledge/entity"
	"github.com/red060324/XiaoLanHe/internal/knowledge/repository/graphiti"
	knowledgeuc "github.com/red060324/XiaoLanHe/internal/knowledge/usecase"
	platformmetrics "github.com/red060324/XiaoLanHe/internal/platform/metrics"
	"github.com/red060324/XiaoLanHe/internal/platform/telemetry"
)

type memorySearchCache struct {
	mu           sync.Mutex
	items        map[string][]byte
	ttls         map[string]time.Duration
	gen          int64
	hasGen       bool
	getErr       error
	setErr       error
	getGenErr    error
	bumpGenErr   error
	getCalls     int
	setCalls     int
	getGenCalls  int
	bumpGenCalls int
}

func newMemorySearchCache() *memorySearchCache {
	return &memorySearchCache{
		items: make(map[string][]byte),
		ttls:  make(map[string]time.Duration),
	}
}

func (m *memorySearchCache) Get(_ context.Context, key string) ([]byte, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.getCalls++
	if m.getErr != nil {
		return nil, false, m.getErr
	}
	v, ok := m.items[key]
	if !ok {
		return nil, false, nil
	}
	return append([]byte(nil), v...), true, nil
}

func (m *memorySearchCache) Set(_ context.Context, key string, value []byte, ttl time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.setCalls++
	if m.setErr != nil {
		return m.setErr
	}
	if len(value) > 32*1024 {
		return nil
	}
	m.items[key] = append([]byte(nil), value...)
	m.ttls[key] = ttl
	return nil
}

func (m *memorySearchCache) GetGeneration(_ context.Context) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.getGenCalls++
	if m.getGenErr != nil {
		return "", m.getGenErr
	}
	if !m.hasGen {
		return "0", nil
	}
	return strconv.FormatInt(m.gen, 10), nil
}

func (m *memorySearchCache) BumpGeneration(_ context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.bumpGenCalls++
	if m.bumpGenErr != nil {
		return m.bumpGenErr
	}
	m.hasGen = true
	m.gen++
	return nil
}

type versionedFakeTruthStore struct {
	*fakeTruthStore
	verMu         sync.Mutex
	version       string
	versionErr    error
	onVersionCall func(context.Context)
	listGroupsErr error
	activeGroups  []string
}

func newVersionedFakeTruthStore() *versionedFakeTruthStore {
	return &versionedFakeTruthStore{
		fakeTruthStore: newFakeTruthStore(),
		version:        "1:1000:0000000000000001",
	}
}

func (s *versionedFakeTruthStore) KnowledgeVersion(ctx context.Context) (string, error) {
	s.verMu.Lock()
	hook := s.onVersionCall
	s.verMu.Unlock()
	if hook != nil {
		hook(ctx)
	}
	s.verMu.Lock()
	defer s.verMu.Unlock()
	if s.versionErr != nil {
		return "", s.versionErr
	}
	return s.version, nil
}

func (s *versionedFakeTruthStore) ListActiveGroupIDs(ctx context.Context) ([]string, error) {
	s.verMu.Lock()
	err := s.listGroupsErr
	groups := append([]string(nil), s.activeGroups...)
	s.verMu.Unlock()
	if err != nil {
		return nil, err
	}
	if len(groups) > 0 {
		return groups, nil
	}
	return s.fakeTruthStore.ListActiveGroupIDs(ctx)
}

func TestNormalizeSearchCacheQueryConservative(t *testing.T) {
	if got := graphiti.NormalizeSearchCacheQuery("  黑神话：悟空  百眼魔君怎么打？ "); got != "黑神话：悟空 百眼魔君怎么打" {
		t.Fatalf("unexpected normalized query: %q", got)
	}
	if got := graphiti.NormalizeSearchCacheQuery("黑神话：悟空 百眼魔君怎么打"); got != "黑神话：悟空 百眼魔君怎么打" {
		t.Fatalf("unexpected normalized query: %q", got)
	}
	if a, b := graphiti.NormalizeSearchCacheQuery("百眼魔君怎么打？"), graphiti.NormalizeSearchCacheQuery("晦月魔君怎么打？"); a == b {
		t.Fatalf("distinct boss names must never collide: %q == %q", a, b)
	}
	if got := graphiti.NormalizeSearchCacheQuery("Elden Ring   DLC Boss?? "); got != "elden ring dlc boss" {
		t.Fatalf("expected ASCII lowercase + whitespace fold, got %q", got)
	}
	if got := graphiti.NormalizeSearchCacheQuery("   ？？？!!  "); got != "" {
		t.Fatalf("expected pure punctuation to normalize empty, got %q", got)
	}
}

func TestGraphitiSearchCacheHitMissDimensionsAndDeepCopy(t *testing.T) {
	var sidecarCalls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/search" {
			http.NotFound(w, r)
			return
		}
		n := sidecarCalls.Add(1)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"items": []map[string]any{
				{
					"kind":       "chunk",
					"text":       "百眼魔君弱绣花针#" + strconv.Itoa(int(n)),
					"source_key": "xlh-g-black-myth-wukong-01.txt",
					"attributes": map[string]string{"patch_version": "1.0.9"},
				},
			},
			"rerank_degraded": false,
		})
	}))
	defer srv.Close()

	store := newVersionedFakeTruthStore()
	cache := newMemorySearchCache()
	reg := platformmetrics.NewRegistry()
	client, err := graphiti.NewClient(graphiti.Config{
		BaseURL:            srv.URL,
		APIKey:             testGraphitiKey,
		AllowInsecure:      true,
		QueryTimeout:       3 * time.Second,
		Metrics:            reg,
		SearchCache:        cache,
		SearchCacheEnabled: true,
		SearchCacheTTL:     time.Hour,
	}, store)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	defer func() { _ = client.Shutdown(context.Background()) }()

	// Cold miss.
	res1, err := client.Search(context.Background(), entity.SearchInput{
		Query:    "  黑神话：悟空 百眼魔君怎么打？ ",
		GameCode: "black-myth-wukong",
		Mode:     entity.ModeMix,
		Limit:    5,
	})
	if err != nil {
		t.Fatalf("cold search err=%v", err)
	}
	if sidecarCalls.Load() != 1 || len(res1.Items) != 1 {
		t.Fatalf("expected 1 sidecar call & 1 item, got calls=%d items=%d", sidecarCalls.Load(), len(res1.Items))
	}
	// Mutate returned slice/map to prove cache returns deep copy.
	res1.Items[0].Attributes["patch_version"] = "mutated"

	// Hot hit with normalized equivalent query (cold-start redis.Nil treated as "0").
	res2, err := client.Search(context.Background(), entity.SearchInput{
		Query:    "黑神话：悟空 百眼魔君怎么打",
		GameCode: "black-myth-wukong",
		Mode:     entity.ModeMix,
		Limit:    5,
	})
	if err != nil {
		t.Fatalf("hot search err=%v", err)
	}
	if sidecarCalls.Load() != 1 {
		t.Fatalf("expected 0 extra sidecar calls on hit, got %d", sidecarCalls.Load())
	}
	if res2.Query != "黑神话：悟空 百眼魔君怎么打" {
		t.Fatalf("must preserve caller query on cache hit, got %q", res2.Query)
	}
	if res2.Items[0].Attributes["patch_version"] != "1.0.9" {
		t.Fatalf("cache hit returned mutated attributes: %+v", res2.Items[0].Attributes)
	}

	snap := reg.Snapshot()
	if snap.LightRAG.SearchCacheMiss != 1 || snap.LightRAG.SearchCacheHit != 1 || snap.LightRAG.TotalRequests != 1 || snap.LightRAG.QueriesTotal != 2 {
		t.Fatalf("unexpected metrics snapshot: %+v", snap.LightRAG)
	}

	// Distinct key dimensions must miss (1-char boss diff, GameCode, RegionCode, Mode, Limit, IncludeHistorical).
	distinctQueries := []entity.SearchInput{
		{Query: "黑神话：悟空 晦月魔君怎么打", GameCode: "black-myth-wukong", Mode: entity.ModeMix, Limit: 5},
		{Query: "黑神话：悟空 百眼魔君怎么打", GameCode: "elden-ring", Mode: entity.ModeMix, Limit: 5},
		{Query: "黑神话：悟空 百眼魔君怎么打", GameCode: "black-myth-wukong", RegionCode: "US", Mode: entity.ModeMix, Limit: 5},
		{Query: "黑神话：悟空 百眼魔君怎么打", GameCode: "black-myth-wukong", Mode: entity.ModeLocal, Limit: 5},
		{Query: "黑神话：悟空 百眼魔君怎么打", GameCode: "black-myth-wukong", Mode: entity.ModeMix, Limit: 3},
		{Query: "有毒烟雾改版前是几层中毒", GameCode: "slay-the-spire", Mode: entity.ModeMix, Limit: 5},
	}
	before := sidecarCalls.Load()
	for _, q := range distinctQueries {
		if _, err := client.Search(context.Background(), q); err != nil {
			t.Fatalf("distinct search %+v err=%v", q, err)
		}
	}
	if got := sidecarCalls.Load() - before; got != int32(len(distinctQueries)) {
		t.Fatalf("expected %d distinct misses, got %d", len(distinctQueries), got)
	}
}

func TestGraphitiSingleflightLeaderCancelWaiterCancelAndConcurrentBypass(t *testing.T) {
	startedCh := make(chan struct{}, 4)
	releaseCh := make(chan struct{})
	var sidecarCalls atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := sidecarCalls.Add(1)
		startedCh <- struct{}{}
		if n == 1 {
			<-releaseCh
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"items": []map[string]any{
				{"kind": "chunk", "text": "singleflight-answer-" + strconv.Itoa(int(n)), "source_key": "xlh-g-demo-01.txt", "attributes": map[string]string{"k": "v"}},
			},
		})
	}))
	defer srv.Close()

	store := newVersionedFakeTruthStore()
	cache := newMemorySearchCache()
	reg := platformmetrics.NewRegistry()
	client, err := graphiti.NewClient(graphiti.Config{
		BaseURL:            srv.URL,
		APIKey:             testGraphitiKey,
		AllowInsecure:      true,
		QueryTimeout:       5 * time.Second,
		Metrics:            reg,
		SearchCache:        cache,
		SearchCacheEnabled: true,
	}, store)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	defer func() { _ = client.Shutdown(context.Background()) }()

	// Pre-cancelled context must NOT start singleflight leader.
	preCtx, preCancel := context.WithCancel(context.Background())
	preCancel()
	if _, err := client.Search(preCtx, entity.SearchInput{Query: "pre-cancelled", GameCode: "demo"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled for pre-cancelled ctx, got %v", err)
	}
	if sidecarCalls.Load() != 0 {
		t.Fatalf("pre-cancelled ctx must not trigger sidecar call, got %d", sidecarCalls.Load())
	}

	// Launch leader (caller 0) + 4 waiters (callers 1..4) sharing the same cache key.
	leaderCtx, cancelLeader := context.WithCancel(context.Background())
	waiter1Ctx, cancelWaiter1 := context.WithCancel(context.Background())

	type outcome struct {
		res entity.SearchResult
		err error
	}
	results := make([]outcome, 5)
	var wg sync.WaitGroup
	wg.Add(5)

	go func() {
		defer wg.Done()
		r, e := client.Search(leaderCtx, entity.SearchInput{Query: "并发单飞问题？", GameCode: "demo", Limit: 5})
		results[0] = outcome{r, e}
	}()
	// Wait until leader has actually entered sidecar HTTP handler.
	<-startedCh

	for i := 1; i < 5; i++ {
		idx := i
		q := "并发单飞问题"
		if idx == 2 {
			q = "  并发单飞问题  "
		}
		ctx := context.Background()
		if idx == 1 {
			ctx = waiter1Ctx
		}
		go func() {
			defer wg.Done()
			r, e := client.Search(ctx, entity.SearchInput{Query: q, GameCode: "demo", Limit: 5})
			results[idx] = outcome{r, e}
		}()
	}
	deadline := time.Now().Add(2 * time.Second)
	for reg.Snapshot().LightRAG.SearchCacheMiss < 5 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if s := reg.Snapshot(); s.LightRAG.SearchCacheMiss != 5 || s.AIUsage.Total.Attempts != 0 || sidecarCalls.Load() != 1 {
		close(releaseCh)
		wg.Wait()
		t.Fatalf("five misses must share one sidecar request and incur no chat attempts: %+v", s.LightRAG)
	}

	// Concurrent BypassCache=true MUST penetrate active singleflight and trigger sidecar call #2 without writing cache.
	bypassRes, bypassErr := client.Search(context.Background(), entity.SearchInput{Query: "并发单飞问题", GameCode: "demo", Limit: 5, BypassCache: true})
	if bypassErr != nil || !strings.Contains(bypassRes.Items[0].Text, "singleflight-answer-2") {
		t.Fatalf("expected concurrent bypass to hit sidecar #2, got res=%+v err=%v", bypassRes, bypassErr)
	}
	<-startedCh

	// Cancel BOTH the leader AND waiter 1 while leader's sidecar call #1 is still blocked!
	cancelLeader()
	cancelWaiter1()
	time.Sleep(25 * time.Millisecond)

	close(releaseCh)
	wg.Wait()

	if !errors.Is(results[0].err, context.Canceled) {
		t.Fatalf("expected cancelled leader to return context.Canceled, got %v", results[0].err)
	}
	if !errors.Is(results[1].err, context.Canceled) {
		t.Fatalf("expected cancelled waiter 1 to return context.Canceled, got %v", results[1].err)
	}
	for i := 2; i < 5; i++ {
		if results[i].err != nil || len(results[i].res.Items) != 1 || results[i].res.Items[0].Text != "singleflight-answer-1" {
			t.Fatalf("waiter %d expected singleflight-answer-1, got res=%+v err=%v", i, results[i].res, results[i].err)
		}
		results[i].res.Items[0].Attributes["k"] = "mutated-" + strconv.Itoa(i)
	}
	if results[2].res.Query != "  并发单飞问题  " {
		t.Fatalf("waiter 2 lost original query: %q", results[2].res.Query)
	}
	if sidecarCalls.Load() != 2 {
		t.Fatalf("expected exactly 2 sidecar calls (1 singleflight + 1 bypass), got %d", sidecarCalls.Load())
	}

	// Verify cache was written by the decoupled leader despite leader cancellation!
	afterRes, err := client.Search(context.Background(), entity.SearchInput{Query: "并发单飞问题", GameCode: "demo", Limit: 5})
	if err != nil || sidecarCalls.Load() != 2 || afterRes.Items[0].Text != "singleflight-answer-1" {
		t.Fatalf("expected cached singleflight-answer-1 with 0 new sidecar calls, got calls=%d res=%+v err=%v", sidecarCalls.Load(), afterRes, err)
	}

	snap := reg.Snapshot()
	if snap.LightRAG.SearchCacheMiss != 5 || snap.LightRAG.SearchCacheBypass != 1 || snap.LightRAG.SearchCacheHit != 1 {
		t.Fatalf("unexpected cache counts: %+v", snap.LightRAG)
	}
	if snap.LightRAG.TotalRequests != 2 || snap.LightRAG.QueriesTotal != 8 {
		t.Fatalf("unexpected request/query totals: %+v", snap.LightRAG)
	}
}

func TestGraphitiDegradedEmptyTTLAndFailOpen(t *testing.T) {
	mode := "pg_fallback"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch mode {
		case "pg_fallback":
			w.WriteHeader(http.StatusInternalServerError)
		case "rerank_degraded":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"items":           []map[string]any{{"kind": "chunk", "text": "rrf", "source_key": "xlh-g-demo-01.txt"}},
				"rerank_degraded": true,
			})
		case "resolve_err":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"items": []map[string]any{{"kind": "edge", "text": "edge", "episode_uuid": "ep-1"}},
			})
		case "empty":
			_ = json.NewEncoder(w).Encode(map[string]any{"items": []map[string]any{}})
		case "oversized":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"items": []map[string]any{{"kind": "chunk", "text": strings.Repeat("a", 35*1024), "source_key": "xlh-g-demo-01.txt"}},
			})
		}
	}))
	defer srv.Close()

	store := newVersionedFakeTruthStore()
	cache := newMemorySearchCache()
	reg := platformmetrics.NewRegistry()
	client, err := graphiti.NewClient(graphiti.Config{
		BaseURL:            srv.URL,
		APIKey:             testGraphitiKey,
		AllowInsecure:      true,
		Metrics:            reg,
		SearchCache:        cache,
		SearchCacheEnabled: true,
		SearchCacheTTL:     2 * time.Minute,
		VersionCacheTTL:    time.Millisecond,
	}, store)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	defer func() { _ = client.Shutdown(context.Background()) }()

	// 1. Sidecar 500 PG fallback -> Degraded=true, 0 cache writes.
	res, err := client.Search(context.Background(), entity.SearchInput{Query: "q1", GameCode: "demo"})
	if err != nil || !res.Degraded || cache.setCalls != 0 {
		t.Fatalf("pg fallback must set Degraded=true and skip cache write: res=%+v err=%v sets=%d", res, err, cache.setCalls)
	}

	// 2. RerankDegraded=true -> Degraded=true, 0 cache writes.
	mode = "rerank_degraded"
	res, err = client.Search(context.Background(), entity.SearchInput{Query: "q2", GameCode: "demo"})
	if err != nil || !res.Degraded || cache.setCalls != 0 {
		t.Fatalf("rerank_degraded must set Degraded=true and skip cache write: res=%+v err=%v sets=%d", res, err, cache.setCalls)
	}

	// 3. ResolveEpisodeSources non-cancel error -> Degraded=true, 0 cache writes.
	mode = "resolve_err"
	store.mu.Lock()
	store.resolveErr = errors.New("pg blip")
	store.mu.Unlock()
	res, err = client.Search(context.Background(), entity.SearchInput{Query: "q3", GameCode: "demo"})
	store.mu.Lock()
	store.resolveErr = nil
	store.mu.Unlock()
	if err != nil || !res.Degraded || cache.setCalls != 0 {
		t.Fatalf("resolve_err must set Degraded=true and skip cache write: res=%+v err=%v sets=%d", res, err, cache.setCalls)
	}

	// 4. ListActiveGroupIDs error on unscoped empty query -> Degraded=true, MUST NOT write 5m empty cache!
	mode = "empty"
	store.listGroupsErr = errors.New("pg group err")
	res, err = client.Search(context.Background(), entity.SearchInput{Query: "unscoped empty"})
	store.listGroupsErr = nil
	if err != nil || !res.Degraded || cache.setCalls != 0 {
		t.Fatalf("listGroupsErr must set Degraded=true and forbid empty cache write: res=%+v err=%v sets=%d", res, err, cache.setCalls)
	}

	// 5. Healthy empty result -> cached with min(2m, 5m) == 2m!
	res, err = client.Search(context.Background(), entity.SearchInput{Query: "healthy empty", GameCode: "demo"})
	if err != nil || res.Degraded || cache.setCalls != 1 {
		t.Fatalf("healthy empty must cache once: res=%+v err=%v sets=%d", res, err, cache.setCalls)
	}
	for k, ttl := range cache.ttls {
		if ttl != 2*time.Minute {
			t.Fatalf("short kbTTL=2m must not extend empty TTL cap, got %v", ttl)
		}
		// Corrupt that exact cached entry to test corrupt JSON fail-open below.
		cache.items[k] = []byte("{corrupt")
	}
	if _, err := client.Search(context.Background(), entity.SearchInput{Query: "healthy empty", GameCode: "demo"}); err != nil {
		t.Fatalf("corrupt cache must fail-open, got %v", err)
	}

	// 6. Oversized > 32 KiB -> NOT written to cache.
	mode = "oversized"
	beforeSets := cache.setCalls
	if _, err := client.Search(context.Background(), entity.SearchInput{Query: "huge", GameCode: "demo"}); err != nil {
		t.Fatalf("oversized search err=%v", err)
	}
	if cache.setCalls != beforeSets {
		t.Fatalf("oversized payload must not call cache.Set")
	}

	// 7. Redis GetGeneration non-Nil error, PG KnowledgeVersion error, Redis Get error -> fail-open!
	mode = "empty"
	time.Sleep(5 * time.Millisecond)
	cache.getGenErr = errors.New("redis down")
	if _, err := client.Search(context.Background(), entity.SearchInput{Query: "failopen1", GameCode: "demo"}); err != nil {
		t.Fatalf("getGenErr fail-open err=%v", err)
	}
	cache.getGenErr = nil

	time.Sleep(5 * time.Millisecond)
	store.versionErr = errors.New("pg down")
	if _, err := client.Search(context.Background(), entity.SearchInput{Query: "failopen2", GameCode: "demo"}); err != nil {
		t.Fatalf("versionErr fail-open err=%v", err)
	}
	store.versionErr = nil

	cache.getErr = errors.New("redis timeout")
	if _, err := client.Search(context.Background(), entity.SearchInput{Query: "failopen3", GameCode: "demo"}); err != nil {
		t.Fatalf("getErr fail-open err=%v", err)
	}
	cache.getErr = nil

	if snap := reg.Snapshot(); snap.LightRAG.SearchCacheError < 4 {
		t.Fatalf("expected >=4 cache errors recorded, got %d", snap.LightRAG.SearchCacheError)
	}
}

func TestGraphitiVersionEpochRacePartialDeleteAndTelemetrySuppression(t *testing.T) {
	var deleteCalls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/v1/episodes/"):
			if deleteCalls.Add(1) == 2 {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			w.WriteHeader(http.StatusOK)
		case r.URL.Path == "/v1/search":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"items": []map[string]any{{"kind": "chunk", "text": "ok", "source_key": "xlh-g-demo-01.txt"}},
			})
		}
	}))
	defer srv.Close()

	store := newVersionedFakeTruthStore()
	cache := newMemorySearchCache()
	reg := platformmetrics.NewRegistry()
	client, err := graphiti.NewClient(graphiti.Config{
		BaseURL:            srv.URL,
		APIKey:             testGraphitiKey,
		AllowInsecure:      true,
		Metrics:            reg,
		SearchCache:        cache,
		SearchCacheEnabled: true,
		VersionCacheTTL:    10 * time.Second,
	}, store)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	defer func() { _ = client.Shutdown(context.Background()) }()

	// Seed a doc so Delete triggers real public invalidation during slow version refresh.
	store.mu.Lock()
	store.docs["doc-race"] = knowledgeuc.TruthDocument{ID: "doc-race", GameCode: "demo", Status: knowledgeuc.DocStatusProcessed}
	store.episodes["doc-race"] = []knowledgeuc.TruthEpisode{{ID: 1, DocumentID: "doc-race", SeqIndex: 0, EpisodeUUID: "ep-race", Status: knowledgeuc.DocStatusProcessed}}
	store.mu.Unlock()

	// 1. Lock-free versionEpoch race guard: slow refresh started before Delete must NOT repopulate stale cache.
	entered := make(chan struct{})
	proceed := make(chan struct{})
	store.onVersionCall = func(context.Context) {
		close(entered)
		<-proceed
	}
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		_, _ = client.CurrentKBVersion(context.Background())
	}()
	<-entered
	store.verMu.Lock()
	store.onVersionCall = nil
	store.version = "2:2000:0000000000000002"
	store.verMu.Unlock()
	if _, err := client.Delete(context.Background(), "doc-race"); err != nil {
		t.Fatalf("Delete doc-race err=%v", err)
	}
	close(proceed)
	wg.Wait()

	ver, err := client.CurrentKBVersion(context.Background())
	if err != nil || !strings.Contains(ver, "2:2000:0000000000000002") {
		t.Fatalf("expected fresh post-invalidation version, got %q err=%v", ver, err)
	}

	// 2. 2-episode partial delete failure (delete call #2 returns 500) -> PG row still exists, BumpGeneration invalidates immediately!
	store.mu.Lock()
	store.docs["doc-partial"] = knowledgeuc.TruthDocument{ID: "doc-partial", GameCode: "demo", Status: knowledgeuc.DocStatusProcessed}
	store.episodes["doc-partial"] = []knowledgeuc.TruthEpisode{
		{ID: 10, DocumentID: "doc-partial", SeqIndex: 0, EpisodeUUID: "ep-p1", Status: knowledgeuc.DocStatusProcessed},
		{ID: 11, DocumentID: "doc-partial", SeqIndex: 1, EpisodeUUID: "ep-p2", Status: knowledgeuc.DocStatusProcessed},
	}
	store.mu.Unlock()
	deleteCalls.Store(0) // reset so ep-p1 -> call 1 (200), ep-p2 -> call 2 (500)
	genBefore := cache.gen
	if _, err := client.Delete(context.Background(), "doc-partial"); err == nil {
		t.Fatal("expected partial delete error on 2nd episode")
	}
	if cache.gen <= genBefore {
		t.Fatalf("partial sidecar delete must bump generation: before=%d after=%d", genBefore, cache.gen)
	}
	verAfterPartial, err := client.CurrentKBVersion(context.Background())
	if err != nil || verAfterPartial == ver {
		t.Fatalf("version must change immediately after partial delete: before=%q after=%q err=%v", ver, verAfterPartial, err)
	}

	// 3. WithSuppressTelemetry suppresses ALL graphiti metrics (including cache hit & QueriesTotal).
	supCtx := telemetry.WithSuppressTelemetry(context.Background())
	beforeSnap := reg.Snapshot().LightRAG
	if _, err := client.Search(supCtx, entity.SearchInput{Query: "suppressed-q", GameCode: "demo"}); err != nil {
		t.Fatalf("suppressed miss err=%v", err)
	}
	if _, err := client.Search(supCtx, entity.SearchInput{Query: "suppressed-q", GameCode: "demo"}); err != nil {
		t.Fatalf("suppressed hit err=%v", err)
	}
	afterSnap := reg.Snapshot().LightRAG
	if afterSnap.SearchCacheMiss != beforeSnap.SearchCacheMiss ||
		afterSnap.SearchCacheHit != beforeSnap.SearchCacheHit ||
		afterSnap.QueriesTotal != beforeSnap.QueriesTotal ||
		afterSnap.TotalRequests != beforeSnap.TotalRequests {
		t.Fatalf("suppressed context polluted metrics: before=%+v after=%+v", beforeSnap, afterSnap)
	}

	// 4. SearchCacheEnabled=false with non-nil SearchCache: Search emits 0 kb_search metrics, CurrentKBVersion still works.
	regOff := platformmetrics.NewRegistry()
	cacheOff := newMemorySearchCache()
	clientOff, err := graphiti.NewClient(graphiti.Config{
		BaseURL:            srv.URL,
		APIKey:             testGraphitiKey,
		AllowInsecure:      true,
		Metrics:            regOff,
		SearchCache:        cacheOff,
		SearchCacheEnabled: false,
	}, store)
	if err != nil {
		t.Fatalf("NewClient off: %v", err)
	}
	defer func() { _ = clientOff.Shutdown(context.Background()) }()
	if _, err := clientOff.Search(context.Background(), entity.SearchInput{Query: "disabled-q", GameCode: "demo"}); err != nil {
		t.Fatalf("disabled search err=%v", err)
	}
	if cacheOff.getCalls != 0 || cacheOff.setCalls != 0 {
		t.Fatalf("disabled search cache must not call Get/Set: get=%d set=%d", cacheOff.getCalls, cacheOff.setCalls)
	}
	if s := regOff.Snapshot().LightRAG; s.SearchCacheMiss != 0 || s.SearchCacheHit != 0 || s.SearchCacheBypass != 0 {
		t.Fatalf("disabled search cache must not emit cache metrics: %+v", s)
	}
	if v, err := clientOff.CurrentKBVersion(context.Background()); err != nil || v == "" {
		t.Fatalf("CurrentKBVersion must still work when only reply cache is enabled: ver=%q err=%v", v, err)
	}
}
