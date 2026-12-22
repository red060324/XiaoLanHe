package metrics

import (
	"fmt"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestRegistryHTTPPostgresRuntimeTavilyAndSnapshot(t *testing.T) {
	reg := NewRegistry()

	// 1. HTTP route cap <= 128 + invalid route folding + Tavily allowlists
	for i := range 150 {
		reg.ObserveHTTP("GET", fmt.Sprintf("/api/route-%03d", i), 200, 25*time.Millisecond)
	}
	reg.ObserveHTTP("POST", "/api/games/:slug", 201, 40*time.Millisecond)
	reg.ObserveHTTP("GET", "/api/invalid?secret=abc", 404, 10*time.Millisecond)
	reg.ObserveHTTP("GET", "/api/games/:slug", 500, 120*time.Millisecond)

	reg.RecordWebSearch("tavily", "ok")
	reg.RecordWebFetch("tavily", "ok")
	reg.RecordWebFetch("tavily", "empty_shell")
	reg.RecordWebFetch("tavily", "error")

	// 2. PostgreSQL pool absolute snapshot + panic safety + migrations
	var calls int
	reg.BindPostgresPool(func() PostgresPoolObservation {
		calls++
		if calls == 2 {
			panic("transient pool read panic")
		}
		return PostgresPoolObservation{
			MaxConnections:           25,
			TotalConnections:         6,
			AcquiredConnections:      2,
			IdleConnections:          4,
			EmptyAcquireCount:        3,
			EmptyAcquireWaitDuration: 150 * time.Millisecond,
			CanceledAcquireCount:     1,
		}
	})
	reg.SetPostgresMigrations(5)

	first := string(reg.Prometheus())
	second := string(reg.Prometheus()) // panic retains previous snapshot

	for _, want := range []string{
		`xiaolanhe_http_requests_total{method="GET",route="/api/route-000",status_class="2xx"} 1`,
		`xiaolanhe_http_requests_total{method="GET",route="/other",status_class="2xx"} 23`,
		`xiaolanhe_http_requests_total{method="GET",route="/other",status_class="4xx"} 1`,
		`xiaolanhe_postgres_pool_max_connections 25`,
		`xiaolanhe_postgres_pool_total_connections 6`,
		`xiaolanhe_postgres_pool_acquired_connections 2`,
		`xiaolanhe_postgres_pool_idle_connections 4`,
		`xiaolanhe_postgres_pool_empty_acquire_count_total 3`,
		`xiaolanhe_postgres_pool_canceled_acquire_count_total 1`,
		`xiaolanhe_postgres_migrations{state="applied"} 5`,
		`xiaolanhe_process_goroutines `,
		`xiaolanhe_process_heap_alloc_bytes `,
		`xiaolanhe_process_uptime_seconds `,
		`xiaolanhe_assistant_web_search_total{provider="tavily",outcome="ok"} 1`,
		`xiaolanhe_assistant_web_fetch_total{provider="tavily",outcome="ok"} 1`,
		`xiaolanhe_assistant_web_fetch_total{provider="tavily",outcome="empty_shell"} 1`,
		`xiaolanhe_assistant_web_fetch_total{provider="tavily",outcome="error"} 1`,
	} {
		if !strings.Contains(first, want) {
			t.Fatalf("first scrape missing %q\n%s", want, first)
		}
	}
	if !strings.Contains(second, `xiaolanhe_postgres_pool_max_connections 25`) {
		t.Fatalf("panic scrape did not retain prior PG pool snapshot:\n%s", second)
	}
	if strings.Contains(first, "secret=abc") || strings.Contains(first, "/api/route-140") {
		t.Fatalf("unbounded or invalid route leaked to metrics:\n%s", first)
	}
	routeLabelRe := regexp.MustCompile(`xiaolanhe_http_requests_total\{[^}]*route="([^"]+)"`)
	distinctRoutes := make(map[string]struct{})
	for _, match := range routeLabelRe.FindAllStringSubmatch(first, -1) {
		distinctRoutes[match[1]] = struct{}{}
	}
	if len(distinctRoutes) > MaxDistinctHTTPRoutes {
		t.Fatalf("distinct route labels exceeded cap %d: got %d", MaxDistinctHTTPRoutes, len(distinctRoutes))
	}

	// 3. Structured Snapshot() check
	snap := reg.Snapshot()
	if snap.HTTP.TotalRequests != 153 || snap.HTTP.Status4xx != 1 || snap.HTTP.Status5xx != 1 {
		t.Fatalf("unexpected HTTP snapshot totals: %+v", snap.HTTP)
	}
	if snap.Postgres.MaxConnections != 25 || snap.Postgres.AppliedMigrations != 5 {
		t.Fatalf("unexpected PG snapshot: %+v", snap.Postgres)
	}
	if snap.Assistant.WebSearchOK != 1 || snap.Assistant.WebFetchOK != 1 || snap.Assistant.WebFetchError != 2 {
		t.Fatalf("unexpected Assistant snapshot: %+v", snap.Assistant)
	}
	if snap.Runtime.Goroutines <= 0 || snap.Runtime.HeapAllocBytes == 0 {
		t.Fatalf("unexpected Runtime snapshot: %+v", snap.Runtime)
	}

	// 4. Concurrency -race check
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			reg.ObserveHTTP("GET", fmt.Sprintf("/api/conc-%d", id), 200, time.Millisecond)
			_ = reg.Snapshot()
		}(i)
	}
	wg.Wait()
}
