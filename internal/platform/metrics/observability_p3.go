package metrics

import (
	"math"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/red060324/XiaoLanHe/internal/platform/aiusage"
)

const MaxDistinctHTTPRoutes = 128

var safeHTTPRouteRegex = regexp.MustCompile(`^/[A-Za-z0-9/_:*.-]{0,63}$`)

var (
	httpMethods       = vocabulary("GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS")
	httpStatusClasses = vocabulary("2xx", "3xx", "4xx", "5xx")
)

type PostgresPoolObservation struct {
	MaxConnections           int64
	TotalConnections         int64
	AcquiredConnections      int64
	IdleConnections          int64
	EmptyAcquireCount        int64
	EmptyAcquireWaitDuration time.Duration
	CanceledAcquireCount     int64
}

type RouteStat struct {
	Method       string
	Route        string
	Total        uint64
	Status2xx    uint64
	Status3xx    uint64
	Status4xx    uint64
	Status5xx    uint64
	P95LatencyMs float64
}

type HTTPSnapshot struct {
	TotalRequests uint64
	Status2xx     uint64
	Status3xx     uint64
	Status4xx     uint64
	Status5xx     uint64
	P95LatencyMs  float64
	Routes        []RouteStat
}

type PostgresSnapshot struct {
	MaxConnections       int64
	TotalConnections     int64
	AcquiredConnections  int64
	IdleConnections      int64
	EmptyAcquireCount    int64
	EmptyAcquireWaitMs   float64
	CanceledAcquireCount int64
	AppliedMigrations    int
}

type AssistantSnapshot struct {
	TotalRuns               uint64
	ErrorRuns               uint64
	TTFTP50Ms               float64
	TTFTP95Ms               float64
	FallbacksTotal          uint64
	FallbackByReason        map[string]uint64
	FeedbackUp              uint64
	FeedbackDown            uint64
	WebSearchOK             uint64
	WebSearchFallback       uint64
	WebSearchError          uint64
	WebFetchOK              uint64
	WebFetchError           uint64
	WebFetchSSRFBlock       uint64
	ReplyCacheHit           uint64
	ReplyCacheMiss          uint64
	ReplyCacheBypass        uint64
	ReplyCacheError         uint64
	GuardrailStaticRefusals uint64
}

type ModelSnapshot struct {
	TotalRequests    uint64
	ErrorRequests    uint64
	PromptTokens     uint64
	CompletionTokens uint64
	TotalTokens      uint64
}

type LightRAGSnapshot struct {
	TotalRequests     uint64
	ErrorRequests     uint64
	QueriesTotal      uint64
	QueryP95Ms        float64
	Healthy           bool
	PipelineActive    bool
	RecoveryRequired  bool
	Documents         map[string]int
	SearchCacheHit    uint64
	SearchCacheMiss   uint64
	SearchCacheBypass uint64
	SearchCacheError  uint64
}

type RuntimeSnapshot struct {
	Goroutines     int
	HeapAllocBytes uint64
	HeapSysBytes   uint64
	NumGC          uint32
	UptimeSeconds  float64
}

type MetricsSnapshot struct {
	AIUsage   aiusage.Snapshot
	HTTP      HTTPSnapshot
	Postgres  PostgresSnapshot
	Assistant AssistantSnapshot
	Model     ModelSnapshot
	LightRAG  LightRAGSnapshot
	Runtime   RuntimeSnapshot
}

func httpStatusClass(code int) string {
	switch {
	case code >= 200 && code < 300:
		return "2xx"
	case code >= 300 && code < 400:
		return "3xx"
	case code >= 400 && code < 500:
		return "4xx"
	case code >= 500 && code < 600:
		return "5xx"
	default:
		return "other"
	}
}

func boundedHTTPMethod(method string) string {
	upper := strings.ToUpper(strings.TrimSpace(method))
	if httpMethods[upper] {
		return upper
	}
	return "other"
}

func (r *Registry) normalizeAndCapRouteLocked(route string) string {
	trimmed := strings.TrimSpace(route)
	if !safeHTTPRouteRegex.MatchString(trimmed) || trimmed == "/other" {
		return "/other"
	}
	if r.httpRoutes == nil {
		r.httpRoutes = make(map[string]struct{}, 32)
	}
	if _, exists := r.httpRoutes[trimmed]; exists {
		return trimmed
	}
	// Reserve 1 label slot for "/other" so total distinct emitted route values stay <= MaxDistinctHTTPRoutes.
	if len(r.httpRoutes) >= MaxDistinctHTTPRoutes-1 {
		return "/other"
	}
	r.httpRoutes[trimmed] = struct{}{}
	return trimmed
}

func (r *Registry) ObserveHTTP(method, route string, statusCode int, duration time.Duration) {
	cleanMethod := boundedHTTPMethod(method)
	statusClass := bounded(httpStatusClass(statusCode), httpStatusClasses)
	if statusClass == "unknown" {
		statusClass = "other"
	}

	r.mu.Lock()
	cleanRoute := r.normalizeAndCapRouteLocked(route)
	r.mu.Unlock()

	metricLabels := labels{
		{"method", cleanMethod},
		{"route", cleanRoute},
		{"status_class", statusClass},
	}
	r.increment("xiaolanhe_http_requests_total", metricLabels, 1)
	r.observe("xiaolanhe_http_request_duration_seconds", metricLabels, seconds(duration))
}

// BindPostgresPool installs an absolute snapshot callback for pgxpool stats.
// The callback runs once immediately before each scrape/snapshot outside the
// registry lock; a panic retains the previous snapshot.
func (r *Registry) BindPostgresPool(snapshot func() PostgresPoolObservation) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.postgresPoolSnapshot = snapshot
	r.postgresPoolSnapshotSeq++
	if snapshot == nil {
		for _, name := range postgresPoolMetricNames {
			delete(r.gauges, name)
		}
	}
}

func (r *Registry) SetPostgresMigrations(applied int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.gauges["xiaolanhe_postgres_migrations"] = map[string]float64{
		labels{{"state", "applied"}}.key(): float64(nonNegativeInt(applied)),
	}
}

func (r *Registry) refreshPostgresPool() {
	r.postgresPoolSnapshotMu.Lock()
	defer r.postgresPoolSnapshotMu.Unlock()

	r.mu.RLock()
	snapshot, sequence := r.postgresPoolSnapshot, r.postgresPoolSnapshotSeq
	r.mu.RUnlock()
	if snapshot == nil {
		return
	}
	value, ok := safePostgresPoolSnapshot(snapshot)
	if !ok {
		return
	}
	series := map[string]float64{
		"xiaolanhe_postgres_pool_max_connections":                  float64(nonNegativeInt64(value.MaxConnections)),
		"xiaolanhe_postgres_pool_total_connections":                float64(nonNegativeInt64(value.TotalConnections)),
		"xiaolanhe_postgres_pool_acquired_connections":             float64(nonNegativeInt64(value.AcquiredConnections)),
		"xiaolanhe_postgres_pool_idle_connections":                 float64(nonNegativeInt64(value.IdleConnections)),
		"xiaolanhe_postgres_pool_empty_acquire_count_total":        float64(nonNegativeInt64(value.EmptyAcquireCount)),
		"xiaolanhe_postgres_pool_empty_acquire_wait_seconds_total": seconds(value.EmptyAcquireWaitDuration),
		"xiaolanhe_postgres_pool_canceled_acquire_count_total":     float64(nonNegativeInt64(value.CanceledAcquireCount)),
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if sequence != r.postgresPoolSnapshotSeq || r.postgresPoolSnapshot == nil {
		return
	}
	for name, metricValue := range series {
		r.gauges[name] = map[string]float64{"": metricValue}
	}
}

func safePostgresPoolSnapshot(snapshot func() PostgresPoolObservation) (value PostgresPoolObservation, ok bool) {
	ok = true
	defer func() {
		if recover() != nil {
			value = PostgresPoolObservation{}
			ok = false
		}
	}()
	value = snapshot()
	return value, ok
}

func (r *Registry) refreshProcessRuntime() RuntimeSnapshot {
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	uptime := time.Since(r.startedAt).Seconds()
	if uptime < 0 {
		uptime = 0
	}
	snap := RuntimeSnapshot{
		Goroutines:     runtime.NumGoroutine(),
		HeapAllocBytes: mem.HeapAlloc,
		HeapSysBytes:   mem.HeapSys,
		NumGC:          mem.NumGC,
		UptimeSeconds:  uptime,
	}
	r.mu.Lock()
	r.gauges["xiaolanhe_process_goroutines"] = map[string]float64{"": float64(snap.Goroutines)}
	r.gauges["xiaolanhe_process_heap_alloc_bytes"] = map[string]float64{"": float64(snap.HeapAllocBytes)}
	r.gauges["xiaolanhe_process_uptime_seconds"] = map[string]float64{"": snap.UptimeSeconds}
	r.mu.Unlock()
	return snap
}

// Snapshot returns a structured, immutable view of the registry suitable for
// the in-process /admin/observability overview without parsing Prometheus text.
func (r *Registry) Snapshot() MetricsSnapshot {
	r.refreshPostgresPool()
	rt := r.refreshProcessRuntime()

	r.mu.RLock()
	defer r.mu.RUnlock()

	snap := MetricsSnapshot{
		AIUsage: r.usage,
		Runtime: rt,
		Assistant: AssistantSnapshot{
			FallbackByReason: make(map[string]uint64),
		},
		LightRAG: LightRAGSnapshot{
			Documents: make(map[string]int),
		},
	}

	snap.AIUsage.Since = r.startedAt
	// HTTP counters + per-route histograms
	routeMap := make(map[string]*RouteStat)
	routeHists := make(map[string]*histogram)
	var allHTTPBuckets []uint64
	var allHTTPCount uint64

	for labelKey, count := range r.counters["xiaolanhe_http_requests_total"] {
		m := parseLabelKey(labelKey)
		method := m["method"]
		route := m["route"]
		sc := m["status_class"]
		rk := method + " " + route
		rs, ok := routeMap[rk]
		if !ok {
			rs = &RouteStat{Method: method, Route: route}
			routeMap[rk] = rs
		}
		rs.Total += count
		snap.HTTP.TotalRequests += count
		switch sc {
		case "2xx":
			rs.Status2xx += count
			snap.HTTP.Status2xx += count
		case "3xx":
			rs.Status3xx += count
			snap.HTTP.Status3xx += count
		case "4xx":
			rs.Status4xx += count
			snap.HTTP.Status4xx += count
		case "5xx":
			rs.Status5xx += count
			snap.HTTP.Status5xx += count
		}
	}
	for _, h := range r.histograms["xiaolanhe_http_request_duration_seconds"] {
		if allHTTPBuckets == nil {
			allHTTPBuckets = make([]uint64, len(h.buckets))
		}
		for i, c := range h.buckets {
			allHTTPBuckets[i] += c
		}
		allHTTPCount += h.count

		m := labelsToMap(h.labels)
		rk := m["method"] + " " + m["route"]
		agg, ok := routeHists[rk]
		if !ok {
			agg = &histogram{buckets: make([]uint64, len(h.buckets)), upperBounds: h.upperBounds}
			routeHists[rk] = agg
		}
		for i, c := range h.buckets {
			agg.buckets[i] += c
		}
		agg.count += h.count
	}
	if allHTTPCount > 0 {
		snap.HTTP.P95LatencyMs = histogramQuantileMs(allHTTPBuckets, durationBuckets, allHTTPCount, 0.95)
	}
	routes := make([]RouteStat, 0, len(routeMap))
	for rk, rs := range routeMap {
		if agg, ok := routeHists[rk]; ok && agg.count > 0 {
			rs.P95LatencyMs = histogramQuantileMs(agg.buckets, agg.upperBounds, agg.count, 0.95)
		}
		routes = append(routes, *rs)
	}
	sort.Slice(routes, func(i, j int) bool {
		if routes[i].Total != routes[j].Total {
			return routes[i].Total > routes[j].Total
		}
		return routes[i].Route < routes[j].Route
	})
	snap.HTTP.Routes = routes

	// PostgreSQL pool + migrations
	snap.Postgres = PostgresSnapshot{
		MaxConnections:       int64(r.gaugeSingle("xiaolanhe_postgres_pool_max_connections")),
		TotalConnections:     int64(r.gaugeSingle("xiaolanhe_postgres_pool_total_connections")),
		AcquiredConnections:  int64(r.gaugeSingle("xiaolanhe_postgres_pool_acquired_connections")),
		IdleConnections:      int64(r.gaugeSingle("xiaolanhe_postgres_pool_idle_connections")),
		EmptyAcquireCount:    int64(r.gaugeSingle("xiaolanhe_postgres_pool_empty_acquire_count_total")),
		EmptyAcquireWaitMs:   round2(r.gaugeSingle("xiaolanhe_postgres_pool_empty_acquire_wait_seconds_total") * 1000.0),
		CanceledAcquireCount: int64(r.gaugeSingle("xiaolanhe_postgres_pool_canceled_acquire_count_total")),
		AppliedMigrations:    int(r.gauges["xiaolanhe_postgres_migrations"][labels{{"state", "applied"}}.key()]),
	}

	// Assistant
	for labelKey, count := range r.counters["xiaolanhe_assistant_operations_total"] {
		m := parseLabelKey(labelKey)
		if m["event"] != "assistant.run" {
			continue
		}
		snap.Assistant.TotalRuns += count
		if m["outcome"] == "error" || m["outcome"] == "failed" {
			snap.Assistant.ErrorRuns += count
		}
	}
	var ttftBuckets []uint64
	var ttftCount uint64
	for _, h := range r.histograms["xiaolanhe_assistant_ttft_seconds"] {
		if ttftBuckets == nil {
			ttftBuckets = make([]uint64, len(h.buckets))
		}
		for i, c := range h.buckets {
			ttftBuckets[i] += c
		}
		ttftCount += h.count
	}
	if ttftCount > 0 {
		snap.Assistant.TTFTP50Ms = histogramQuantileMs(ttftBuckets, durationBuckets, ttftCount, 0.50)
		snap.Assistant.TTFTP95Ms = histogramQuantileMs(ttftBuckets, durationBuckets, ttftCount, 0.95)
	}
	for labelKey, count := range r.counters["xiaolanhe_assistant_fallbacks_total"] {
		m := parseLabelKey(labelKey)
		snap.Assistant.FallbacksTotal += count
		reason := m["reason"]
		if reason != "" {
			snap.Assistant.FallbackByReason[reason] += count
		}
	}
	for labelKey, count := range r.counters["xiaolanhe_assistant_feedback_total"] {
		m := parseLabelKey(labelKey)
		switch m["rating"] {
		case "up":
			snap.Assistant.FeedbackUp += count
		case "down":
			snap.Assistant.FeedbackDown += count
		}
	}
	for labelKey, count := range r.counters["xiaolanhe_assistant_web_search_total"] {
		m := parseLabelKey(labelKey)
		switch m["outcome"] {
		case "ok":
			snap.Assistant.WebSearchOK += count
		case "fallback_ok":
			snap.Assistant.WebSearchFallback += count
		case "primary_error", "fallback_error":
			snap.Assistant.WebSearchError += count
		}
	}
	for labelKey, count := range r.counters["xiaolanhe_assistant_web_fetch_total"] {
		m := parseLabelKey(labelKey)
		switch m["outcome"] {
		case "ok", "extracted":
			snap.Assistant.WebFetchOK += count
		case "ssrf_blocked":
			snap.Assistant.WebFetchSSRFBlock += count
		case "error", "empty_shell":
			snap.Assistant.WebFetchError += count
		}
	}
	for labelKey, count := range r.counters["xiaolanhe_cache_operations_total"] {
		m := parseLabelKey(labelKey)
		switch m["layer"] {
		case "assistant_reply":
			switch m["outcome"] {
			case "hit":
				snap.Assistant.ReplyCacheHit += count
			case "miss":
				snap.Assistant.ReplyCacheMiss += count
			case "bypass":
				snap.Assistant.ReplyCacheBypass += count
			case "error":
				snap.Assistant.ReplyCacheError += count
			}
		case "kb_search":
			switch m["outcome"] {
			case "hit":
				snap.LightRAG.SearchCacheHit += count
			case "miss":
				snap.LightRAG.SearchCacheMiss += count
			case "bypass":
				snap.LightRAG.SearchCacheBypass += count
			case "error":
				snap.LightRAG.SearchCacheError += count
			}
		}
	}
	for _, count := range r.counters["xiaolanhe_assistant_guardrail_static_refusals_total"] {
		snap.Assistant.GuardrailStaticRefusals += count
	}

	// Model
	for labelKey, count := range r.counters["xiaolanhe_model_requests_total"] {
		m := parseLabelKey(labelKey)
		snap.Model.TotalRequests += count
		if m["outcome"] != "ok" {
			snap.Model.ErrorRequests += count
		}
	}
	for labelKey, count := range r.counters["xiaolanhe_model_tokens_total"] {
		m := parseLabelKey(labelKey)
		switch m["kind"] {
		case "prompt":
			snap.Model.PromptTokens += count
		case "completion":
			snap.Model.CompletionTokens += count
		case "total":
			snap.Model.TotalTokens += count
		}
	}

	// LightRAG
	for labelKey, count := range r.counters["xiaolanhe_lightrag_requests_total"] {
		m := parseLabelKey(labelKey)
		snap.LightRAG.TotalRequests += count
		if m["outcome"] != "ok" {
			snap.LightRAG.ErrorRequests += count
		}
	}
	var ragBuckets []uint64
	var ragCount uint64
	for _, h := range r.histograms["xiaolanhe_lightrag_query_duration_seconds"] {
		if ragBuckets == nil {
			ragBuckets = make([]uint64, len(h.buckets))
		}
		for i, c := range h.buckets {
			ragBuckets[i] += c
		}
		ragCount += h.count
	}
	snap.LightRAG.QueriesTotal = ragCount
	if ragCount > 0 {
		snap.LightRAG.QueryP95Ms = histogramQuantileMs(ragBuckets, durationBuckets, ragCount, 0.95)
	}
	snap.LightRAG.Healthy = r.gaugeSingle("xiaolanhe_lightrag_storage_contract_healthy") >= 1 || r.gaugeSingle("xiaolanhe_lightrag_service_healthy") >= 1
	snap.LightRAG.PipelineActive = r.gaugeSingle("xiaolanhe_lightrag_pipeline_active") >= 1
	snap.LightRAG.RecoveryRequired = r.gaugeSingle("xiaolanhe_lightrag_recovery_required") >= 1
	for labelKey, val := range r.gauges["xiaolanhe_lightrag_documents"] {
		m := parseLabelKey(labelKey)
		if st := m["status"]; st != "" {
			snap.LightRAG.Documents[st] = int(val)
		}
	}

	return snap
}

func (r *Registry) gaugeSingle(name string) float64 {
	if series := r.gauges[name]; series != nil {
		return series[""]
	}
	return 0
}

func labelsToMap(ls labels) map[string]string {
	out := make(map[string]string, len(ls))
	for _, item := range ls {
		out[item.name] = item.value
	}
	return out
}

func parseLabelKey(key string) map[string]string {
	out := make(map[string]string)
	trimmed := strings.TrimPrefix(strings.TrimSuffix(key, "}"), "{")
	if trimmed == "" {
		return out
	}
	for _, part := range strings.Split(trimmed, ",") {
		eq := strings.IndexByte(part, '=')
		if eq <= 0 {
			continue
		}
		k := part[:eq]
		v := strings.Trim(part[eq+1:], `"`)
		out[k] = v
	}
	return out
}

func histogramQuantileMs(buckets []uint64, upperBounds []float64, total uint64, q float64) float64 {
	if total == 0 || len(buckets) == 0 || len(buckets) != len(upperBounds) {
		return 0
	}
	rank := q * float64(total)
	var prevCount uint64
	var prevBound float64
	for i, c := range buckets {
		if float64(c) >= rank {
			bound := upperBounds[i]
			if c == prevCount {
				return round2(bound * 1000.0)
			}
			fraction := (rank - float64(prevCount)) / float64(c-prevCount)
			return round2((prevBound + (bound-prevBound)*fraction) * 1000.0)
		}
		prevCount = c
		prevBound = upperBounds[i]
	}
	return round2(upperBounds[len(upperBounds)-1] * 1000.0)
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

var postgresPoolMetricNames = []string{
	"xiaolanhe_postgres_pool_max_connections",
	"xiaolanhe_postgres_pool_total_connections",
	"xiaolanhe_postgres_pool_acquired_connections",
	"xiaolanhe_postgres_pool_idle_connections",
	"xiaolanhe_postgres_pool_empty_acquire_count_total",
	"xiaolanhe_postgres_pool_empty_acquire_wait_seconds_total",
	"xiaolanhe_postgres_pool_canceled_acquire_count_total",
}
