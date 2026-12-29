package runtime

import (
	redisclient "github.com/redis/go-redis/v9"

	"github.com/red060324/XiaoLanHe/internal/adminobs/entity"
	platformmetrics "github.com/red060324/XiaoLanHe/internal/platform/metrics"
	"github.com/red060324/XiaoLanHe/internal/platform/telemetry"
)

type MetricsAdapter struct {
	registry *platformmetrics.Registry
}

func NewMetricsAdapter(registry *platformmetrics.Registry) *MetricsAdapter {
	return &MetricsAdapter{registry: registry}
}

func (a *MetricsAdapter) Snapshot() entity.MetricsSnapshot {
	if a == nil || a.registry == nil {
		return entity.MetricsSnapshot{}
	}
	src := a.registry.Snapshot()
	routes := make([]entity.RouteStat, 0, len(src.HTTP.Routes))
	for _, r := range src.HTTP.Routes {
		routes = append(routes, entity.RouteStat{
			Method:       r.Method,
			Route:        r.Route,
			Total:        r.Total,
			Status2xx:    r.Status2xx,
			Status3xx:    r.Status3xx,
			Status4xx:    r.Status4xx,
			Status5xx:    r.Status5xx,
			P95LatencyMs: r.P95LatencyMs,
		})
	}
	return entity.MetricsSnapshot{
		AIUsage: src.AIUsage,
		HTTP: entity.HTTPSummary{
			TotalRequests: src.HTTP.TotalRequests,
			Status2xx:     src.HTTP.Status2xx,
			Status3xx:     src.HTTP.Status3xx,
			Status4xx:     src.HTTP.Status4xx,
			Status5xx:     src.HTTP.Status5xx,
			P95LatencyMs:  src.HTTP.P95LatencyMs,
			Routes:        routes,
		},
		Postgres: entity.PostgresSummary{
			MaxConnections:       src.Postgres.MaxConnections,
			TotalConnections:     src.Postgres.TotalConnections,
			AcquiredConnections:  src.Postgres.AcquiredConnections,
			IdleConnections:      src.Postgres.IdleConnections,
			EmptyAcquireCount:    src.Postgres.EmptyAcquireCount,
			EmptyAcquireWaitMs:   src.Postgres.EmptyAcquireWaitMs,
			CanceledAcquireCount: src.Postgres.CanceledAcquireCount,
			AppliedMigrations:    src.Postgres.AppliedMigrations,
		},
		Assistant: entity.AssistantSummary{
			TotalRuns:               src.Assistant.TotalRuns,
			ErrorRuns:               src.Assistant.ErrorRuns,
			TTFTP50Ms:               src.Assistant.TTFTP50Ms,
			TTFTP95Ms:               src.Assistant.TTFTP95Ms,
			FallbacksTotal:          src.Assistant.FallbacksTotal,
			FallbackByReason:        src.Assistant.FallbackByReason,
			FeedbackUp:              src.Assistant.FeedbackUp,
			FeedbackDown:            src.Assistant.FeedbackDown,
			WebSearchOK:             src.Assistant.WebSearchOK,
			WebSearchFallback:       src.Assistant.WebSearchFallback,
			WebSearchError:          src.Assistant.WebSearchError,
			WebFetchOK:              src.Assistant.WebFetchOK,
			WebFetchError:           src.Assistant.WebFetchError,
			WebFetchSSRFBlock:       src.Assistant.WebFetchSSRFBlock,
			ReplyCacheHit:           src.Assistant.ReplyCacheHit,
			ReplyCacheMiss:          src.Assistant.ReplyCacheMiss,
			ReplyCacheBypass:        src.Assistant.ReplyCacheBypass,
			ReplyCacheError:         src.Assistant.ReplyCacheError,
			GuardrailStaticRefusals: src.Assistant.GuardrailStaticRefusals,
		},
		Model: entity.ModelSummary{
			TotalRequests:    src.Model.TotalRequests,
			ErrorRequests:    src.Model.ErrorRequests,
			PromptTokens:     src.Model.PromptTokens,
			CompletionTokens: src.Model.CompletionTokens,
			TotalTokens:      src.Model.TotalTokens,
		},
		LightRAG: entity.LightRAGSummary{
			TotalRequests:     src.LightRAG.TotalRequests,
			ErrorRequests:     src.LightRAG.ErrorRequests,
			QueriesTotal:      src.LightRAG.QueriesTotal,
			QueryP95Ms:        src.LightRAG.QueryP95Ms,
			Healthy:           src.LightRAG.Healthy,
			PipelineActive:    src.LightRAG.PipelineActive,
			RecoveryRequired:  src.LightRAG.RecoveryRequired,
			Documents:         src.LightRAG.Documents,
			SearchCacheHit:    src.LightRAG.SearchCacheHit,
			SearchCacheMiss:   src.LightRAG.SearchCacheMiss,
			SearchCacheBypass: src.LightRAG.SearchCacheBypass,
			SearchCacheError:  src.LightRAG.SearchCacheError,
		},
		Runtime: entity.RuntimeSummary{
			Goroutines:     src.Runtime.Goroutines,
			HeapAllocBytes: src.Runtime.HeapAllocBytes,
			HeapSysBytes:   src.Runtime.HeapSysBytes,
			NumGC:          src.Runtime.NumGC,
			UptimeSeconds:  src.Runtime.UptimeSeconds,
		},
	}
}

type RedisPoolAdapter struct {
	client *redisclient.Client
}

func NewRedisPoolAdapter(client *redisclient.Client) *RedisPoolAdapter {
	return &RedisPoolAdapter{client: client}
}

func (a *RedisPoolAdapter) PoolStats() entity.RedisPoolSummary {
	if a == nil || a.client == nil {
		return entity.RedisPoolSummary{}
	}
	st := a.client.PoolStats()
	if st == nil {
		return entity.RedisPoolSummary{}
	}
	return entity.RedisPoolSummary{
		TotalConns: st.TotalConns,
		IdleConns:  st.IdleConns,
		StaleConns: st.StaleConns,
		Hits:       st.Hits,
		Misses:     st.Misses,
		Timeouts:   st.Timeouts,
	}
}

type LogRingAdapter struct {
	ring *telemetry.LogRingBuffer
}

func NewLogRingAdapter(ring *telemetry.LogRingBuffer) *LogRingAdapter {
	return &LogRingAdapter{ring: ring}
}

func (a *LogRingAdapter) QueryLogs(filter entity.LogFilter) entity.LogPage {
	if a == nil || a.ring == nil {
		return entity.LogPage{}
	}
	snap := a.ring.Query(telemetry.LogFilter{
		Level:     filter.Level,
		RequestID: filter.RequestID,
		TraceID:   filter.TraceID,
		Event:     filter.Event,
		Limit:     filter.Limit,
	})
	items := make([]entity.LogEntry, 0, len(snap.Items))
	for _, e := range snap.Items {
		items = append(items, entity.LogEntry{
			Seq:       e.Seq,
			Timestamp: e.Timestamp,
			Level:     e.Level,
			Message:   e.Message,
			Event:     e.Event,
			RequestID: e.RequestID,
			TraceID:   e.TraceID,
			SpanID:    e.SpanID,
			Attrs:     e.Attrs,
		})
	}
	return entity.LogPage{
		Items:          items,
		TotalBuffered:  snap.TotalBuffered,
		Capacity:       snap.Capacity,
		DroppedTotal:   snap.DroppedTotal,
		EstimatedBytes: snap.EstimatedBytes,
	}
}

func (a *LogRingAdapter) LogStats() (buffered, capacity int, dropped uint64, estimatedBytes int) {
	if a == nil || a.ring == nil {
		return 0, 0, 0, 0
	}
	return a.ring.Stats()
}

type TraceRingAdapter struct {
	ring *telemetry.TraceRingBuffer
}

func NewTraceRingAdapter(ring *telemetry.TraceRingBuffer) *TraceRingAdapter {
	return &TraceRingAdapter{ring: ring}
}

func (a *TraceRingAdapter) ListTraces(filter entity.TraceFilter) entity.TracePage {
	if a == nil || a.ring == nil {
		return entity.TracePage{}
	}
	snap := a.ring.List(telemetry.TraceFilter{
		RequestID: filter.RequestID,
		TraceID:   filter.TraceID,
		Route:     filter.Route,
		Status:    filter.Status,
		Limit:     filter.Limit,
	})
	items := make([]entity.TraceSummary, 0, len(snap.Items))
	for _, tr := range snap.Items {
		items = append(items, entity.TraceSummary{
			TraceID:        tr.TraceID,
			RequestID:      tr.RequestID,
			RootName:       tr.RootName,
			Method:         tr.Method,
			Route:          tr.Route,
			HTTPStatus:     tr.HTTPStatus,
			Status:         tr.Status,
			StartTime:      tr.StartTime,
			EndTime:        tr.EndTime,
			DurationMs:     tr.DurationMs,
			SpanCount:      tr.SpanCount,
			TruncatedSpans: tr.TruncatedSpans,
		})
	}
	return entity.TracePage{
		Items:          items,
		TotalBuffered:  snap.TotalBuffered,
		Capacity:       snap.Capacity,
		InflightCount:  snap.InflightCount,
		DroppedTotal:   snap.DroppedTotal,
		EstimatedBytes: snap.EstimatedBytes,
	}
}

func (a *TraceRingAdapter) GetTrace(traceID string) (entity.TraceDetail, bool) {
	if a == nil || a.ring == nil {
		return entity.TraceDetail{}, false
	}
	tr, ok := a.ring.Get(traceID)
	if !ok {
		return entity.TraceDetail{}, false
	}
	spans := make([]entity.TraceSpan, 0, len(tr.Spans))
	for _, sp := range tr.Spans {
		spans = append(spans, entity.TraceSpan{
			SpanID:       sp.SpanID,
			ParentSpanID: sp.ParentSpanID,
			Name:         sp.Name,
			StartTime:    sp.StartTime,
			EndTime:      sp.EndTime,
			DurationMs:   sp.DurationMs,
			Status:       sp.Status,
			ErrorClass:   sp.ErrorClass,
			Attrs:        sp.Attrs,
		})
	}
	return entity.TraceDetail{
		TraceSummary: entity.TraceSummary{
			TraceID:        tr.TraceID,
			RequestID:      tr.RequestID,
			RootName:       tr.RootName,
			Method:         tr.Method,
			Route:          tr.Route,
			HTTPStatus:     tr.HTTPStatus,
			Status:         tr.Status,
			StartTime:      tr.StartTime,
			EndTime:        tr.EndTime,
			DurationMs:     tr.DurationMs,
			SpanCount:      tr.SpanCount,
			TruncatedSpans: tr.TruncatedSpans,
		},
		Spans: spans,
	}, true
}

func (a *TraceRingAdapter) TraceStats() (buffered, capacity, inflight int, dropped uint64, estimatedBytes int) {
	if a == nil || a.ring == nil {
		return 0, 0, 0, 0, 0
	}
	return a.ring.Stats()
}
