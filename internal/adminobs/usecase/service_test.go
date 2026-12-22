package usecase

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/red060324/XiaoLanHe/internal/adminobs/entity"
)

type stubMetricsReader struct{}

func (stubMetricsReader) Snapshot() entity.MetricsSnapshot {
	return entity.MetricsSnapshot{
		HTTP:     entity.HTTPSummary{TotalRequests: 12, Status2xx: 10, Status5xx: 2},
		Postgres: entity.PostgresSummary{MaxConnections: 25, TotalConnections: 4, AppliedMigrations: 5},
		Runtime:  entity.RuntimeSummary{Goroutines: 18, HeapAllocBytes: 4 << 20},
	}
}

type stubRedisPool struct{}

func (stubRedisPool) PoolStats() entity.RedisPoolSummary {
	return entity.RedisPoolSummary{TotalConns: 3, IdleConns: 2, Hits: 99}
}

type stubLogReader struct {
	entries []entity.LogEntry
}

func (s *stubLogReader) QueryLogs(filter entity.LogFilter) entity.LogPage {
	minRank := map[string]int{"all": 0, "info": 1, "warn": 2, "error": 3}[filter.Level]
	rank := map[string]int{"DEBUG": 0, "INFO": 1, "WARN": 2, "ERROR": 3}
	var out []entity.LogEntry
	for i := len(s.entries) - 1; i >= 0; i-- {
		e := s.entries[i]
		if rank[e.Level] < minRank {
			continue
		}
		if filter.RequestID != "" && e.RequestID != filter.RequestID {
			continue
		}
		if filter.TraceID != "" && strings.ToLower(e.TraceID) != strings.ToLower(filter.TraceID) {
			continue
		}
		if filter.Event != "" && e.Event != filter.Event {
			continue
		}
		out = append(out, e)
		if len(out) >= filter.Limit {
			break
		}
	}
	return entity.LogPage{Items: out, TotalBuffered: len(s.entries), Capacity: 300}
}

func (s *stubLogReader) LogStats() (int, int, uint64, int) {
	return len(s.entries), 300, 0, 1024
}

type stubTraceReader struct {
	items []entity.TraceDetail
}

func (s *stubTraceReader) ListTraces(filter entity.TraceFilter) entity.TracePage {
	var out []entity.TraceSummary
	for i := len(s.items) - 1; i >= 0; i-- {
		tr := s.items[i].TraceSummary
		if filter.RequestID != "" && tr.RequestID != filter.RequestID {
			continue
		}
		if filter.TraceID != "" && strings.ToLower(tr.TraceID) != strings.ToLower(filter.TraceID) {
			continue
		}
		if filter.Route != "" && tr.Route != filter.Route {
			continue
		}
		if (filter.Status == "ok" || filter.Status == "error") && tr.Status != filter.Status {
			continue
		}
		out = append(out, tr)
		if len(out) >= filter.Limit {
			break
		}
	}
	return entity.TracePage{Items: out, TotalBuffered: len(s.items), Capacity: 100}
}

func (s *stubTraceReader) GetTrace(traceID string) (entity.TraceDetail, bool) {
	for _, tr := range s.items {
		if strings.EqualFold(tr.TraceID, traceID) {
			return tr, true
		}
	}
	return entity.TraceDetail{}, false
}

func (s *stubTraceReader) TraceStats() (int, int, int, uint64, int) {
	return len(s.items), 100, 0, 0, 2048
}

// V6: Probe defaults, 10s cache + singleflight, pre-cancel, single-caller cancel isolation, timeout & partial failure isolation, secret suppression, and filter/order semantics
func TestServiceProbesCachingSingleflightTimeoutsAndFilters(t *testing.T) {
	if DefaultProbeTimeout != 1500*time.Millisecond || DefaultProbeOverallTimeout != 2*time.Second || DefaultHealthCacheTTL != 10*time.Second {
		t.Fatalf("unexpected default budgets: probe=%v overall=%v ttl=%v", DefaultProbeTimeout, DefaultProbeOverallTimeout, DefaultHealthCacheTTL)
	}

	var mu sync.Mutex
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return now
	}

	var pgCalls atomic.Int64
	gate := make(chan struct{})
	probes := []NamedProbe{
		{
			Name: "postgres",
			Check: func(ctx context.Context) error {
				pgCalls.Add(1)
				select {
				case <-gate:
					return nil
				case <-ctx.Done():
					return ctx.Err()
				}
			},
		},
		{
			Name: "redis",
			Check: func(ctx context.Context) error {
				return errors.New("dial tcp: redis://:CANARY_REDIS_PASS@127.0.0.1:6379 refused")
			},
		},
		{
			Name: "lightrag",
			Check: func(ctx context.Context) error {
				<-ctx.Done()
				return ctx.Err()
			},
		},
	}

	logs := &stubLogReader{entries: []entity.LogEntry{
		{Seq: 1, Level: "INFO", Event: "chat.ok", RequestID: "r1", TraceID: "00000000000000000000000000000001"},
		{Seq: 2, Level: "WARN", Event: "chat.warn", RequestID: "r1", TraceID: "00000000000000000000000000000001"},
		{Seq: 3, Level: "ERROR", Event: "chat.err", RequestID: "r2", TraceID: "00000000000000000000000000000002"},
	}}
	traces := &stubTraceReader{items: []entity.TraceDetail{
		{TraceSummary: entity.TraceSummary{TraceID: "00000000000000000000000000000001", RequestID: "r1", Route: "/api/games/:slug", Status: "ok"}},
		{TraceSummary: entity.TraceSummary{TraceID: "00000000000000000000000000000002", RequestID: "r2", Route: "/api/chat/stream", Status: "error"}},
	}}

	svc := NewService(stubMetricsReader{}, stubRedisPool{}, logs, traces, probes, Config{
		OTelExportEnabled: false,
		ProbeTimeout:      40 * time.Millisecond,
		OverallTimeout:    120 * time.Millisecond,
		CacheTTL:          10 * time.Second,
		Now:               clock,
	})

	// 1. Pre-canceled context short-circuits without touching probes
	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := svc.GetOverview(canceledCtx); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled on pre-canceled ctx, got %v", err)
	}
	if pgCalls.Load() != 0 {
		t.Fatalf("pre-canceled ctx must not invoke probes, got %d calls", pgCalls.Load())
	}

	// 2. Concurrent callers share singleflight; canceling 1 caller does NOT abort peer
	caller1Ctx, cancelCaller1 := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	var err1 error
	var ov2 entity.Overview
	var err2 error

	wg.Add(2)
	go func() {
		defer wg.Done()
		_, err1 = svc.GetOverview(caller1Ctx)
	}()
	go func() {
		defer wg.Done()
		ov2, err2 = svc.GetOverview(context.Background())
	}()

	time.Sleep(15 * time.Millisecond)
	cancelCaller1()
	close(gate)
	wg.Wait()

	if !errors.Is(err1, context.Canceled) {
		t.Fatalf("expected caller1 to receive context.Canceled, got %v", err1)
	}
	if err2 != nil {
		t.Fatalf("expected peer caller2 to succeed despite caller1 cancel, got %v", err2)
	}
	if pgCalls.Load() != 1 {
		t.Fatalf("expected singleflight to collapse concurrent probes into 1 call, got %d", pgCalls.Load())
	}

	// Verify partial failure & timeout isolation + zero raw error leakage
	byName := make(map[string]entity.DependencyHealth)
	for _, d := range ov2.Dependencies {
		byName[d.Name] = d
		if strings.Contains(d.ErrorClass, "CANARY_REDIS_PASS") {
			t.Fatalf("dependency health leaked raw error secret: %+v", d)
		}
	}
	if byName["postgres"].Status != "ok" {
		t.Fatalf("expected healthy sibling postgres=ok, got %+v", byName["postgres"])
	}
	if byName["redis"].Status != "unavailable" || byName["redis"].ErrorClass != "unavailable" {
		t.Fatalf("expected redis unavailable, got %+v", byName["redis"])
	}
	if byName["lightrag"].Status != "unavailable" || byName["lightrag"].ErrorClass != "deadline" {
		t.Fatalf("expected slow lightrag deadline, got %+v", byName["lightrag"])
	}

	// 3. Cached within 10s TTL -> 0 new probe calls; advance > 10s -> triggers 2nd probe
	if _, err := svc.GetOverview(context.Background()); err != nil {
		t.Fatalf("cached GetOverview err=%v", err)
	}
	if pgCalls.Load() != 1 {
		t.Fatalf("expected 10s cache hit (still 1 call), got %d", pgCalls.Load())
	}
	mu.Lock()
	now = now.Add(11 * time.Second)
	mu.Unlock()
	if _, err := svc.GetOverview(context.Background()); err != nil {
		t.Fatalf("post-TTL GetOverview err=%v", err)
	}
	if pgCalls.Load() != 2 {
		t.Fatalf("expected cache expiry after 11s (2 calls), got %d", pgCalls.Load())
	}

	// 4. Log & Trace filter & newest-first ordering
	warnFilter, err := entity.ParseLogFilter("warn", "", "", "", "10")
	if err != nil {
		t.Fatalf("ParseLogFilter err=%v", err)
	}
	logPage, err := svc.ListLogs(context.Background(), warnFilter)
	if err != nil || len(logPage.Items) != 2 || logPage.Items[0].Seq != 3 || logPage.Items[1].Seq != 2 {
		t.Fatalf("expected newest-first WARN+ERROR logs [3,2], got %+v err=%v", logPage.Items, err)
	}
	traceFilter, err := entity.ParseTraceFilter("", "", "/api/chat/stream", "error", "10")
	if err != nil {
		t.Fatalf("ParseTraceFilter err=%v", err)
	}
	tracePage, err := svc.ListTraces(context.Background(), traceFilter)
	if err != nil || len(tracePage.Items) != 1 || tracePage.Items[0].RequestID != "r2" {
		t.Fatalf("expected filtered error trace r2, got %+v err=%v", tracePage.Items, err)
	}
	if _, err := svc.GetTrace(context.Background(), "00000000000000000000000000000099"); !errors.Is(err, entity.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for missing trace, got %v", err)
	}
}
