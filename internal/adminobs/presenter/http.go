package presenter

import (
	"time"

	"github.com/red060324/XiaoLanHe/internal/adminobs/entity"
)

type DependencyHealthDTO struct {
	Name       string  `json:"name"`
	Status     string  `json:"status"`
	LatencyMs  float64 `json:"latencyMs"`
	ErrorClass string  `json:"errorClass,omitempty"`
	CheckedAt  string  `json:"checkedAt"`
}

type RouteStatDTO struct {
	Method       string  `json:"method"`
	Route        string  `json:"route"`
	Total        uint64  `json:"total"`
	Status2xx    uint64  `json:"status2xx"`
	Status3xx    uint64  `json:"status3xx"`
	Status4xx    uint64  `json:"status4xx"`
	Status5xx    uint64  `json:"status5xx"`
	P95LatencyMs float64 `json:"p95LatencyMs"`
}

type HTTPSummaryDTO struct {
	TotalRequests uint64         `json:"totalRequests"`
	Status2xx     uint64         `json:"status2xx"`
	Status3xx     uint64         `json:"status3xx"`
	Status4xx     uint64         `json:"status4xx"`
	Status5xx     uint64         `json:"status5xx"`
	P95LatencyMs  float64        `json:"p95LatencyMs"`
	Routes        []RouteStatDTO `json:"routes"`
}

type PostgresSummaryDTO struct {
	MaxConnections       int64   `json:"maxConnections"`
	TotalConnections     int64   `json:"totalConnections"`
	AcquiredConnections  int64   `json:"acquiredConnections"`
	IdleConnections      int64   `json:"idleConnections"`
	EmptyAcquireCount    int64   `json:"emptyAcquireCount"`
	EmptyAcquireWaitMs   float64 `json:"emptyAcquireWaitMs"`
	CanceledAcquireCount int64   `json:"canceledAcquireCount"`
	AppliedMigrations    int     `json:"appliedMigrations"`
}

type RedisPoolSummaryDTO struct {
	TotalConns uint32 `json:"totalConns"`
	IdleConns  uint32 `json:"idleConns"`
	StaleConns uint32 `json:"staleConns"`
	Hits       uint32 `json:"hits"`
	Misses     uint32 `json:"misses"`
	Timeouts   uint32 `json:"timeouts"`
}

type AssistantSummaryDTO struct {
	TotalRuns               uint64            `json:"totalRuns"`
	ErrorRuns               uint64            `json:"errorRuns"`
	TTFTP50Ms               float64           `json:"ttftP50Ms"`
	TTFTP95Ms               float64           `json:"ttftP95Ms"`
	FallbacksTotal          uint64            `json:"fallbacksTotal"`
	FallbackByReason        map[string]uint64 `json:"fallbackByReason"`
	FeedbackUp              uint64            `json:"feedbackUp"`
	FeedbackDown            uint64            `json:"feedbackDown"`
	WebSearchOK             uint64            `json:"webSearchOk"`
	WebSearchFallback       uint64            `json:"webSearchFallback"`
	WebSearchError          uint64            `json:"webSearchError"`
	WebFetchOK              uint64            `json:"webFetchOk"`
	WebFetchError           uint64            `json:"webFetchError"`
	WebFetchSSRFBlock       uint64            `json:"webFetchSsrfBlocked"`
	ReplyCacheHit           uint64            `json:"replyCacheHit"`
	ReplyCacheMiss          uint64            `json:"replyCacheMiss"`
	ReplyCacheBypass        uint64            `json:"replyCacheBypass"`
	ReplyCacheError         uint64            `json:"replyCacheError"`
	GuardrailStaticRefusals uint64            `json:"guardrailStaticRefusals"`
}

type ModelSummaryDTO struct {
	TotalRequests    uint64 `json:"totalRequests"`
	ErrorRequests    uint64 `json:"errorRequests"`
	PromptTokens     uint64 `json:"promptTokens"`
	CompletionTokens uint64 `json:"completionTokens"`
	TotalTokens      uint64 `json:"totalTokens"`
}

type LightRAGSummaryDTO struct {
	TotalRequests     uint64         `json:"totalRequests"`
	ErrorRequests     uint64         `json:"errorRequests"`
	QueriesTotal      uint64         `json:"queriesTotal"`
	QueryP95Ms        float64        `json:"queryP95Ms"`
	Healthy           bool           `json:"healthy"`
	PipelineActive    bool           `json:"pipelineActive"`
	RecoveryRequired  bool           `json:"recoveryRequired"`
	Documents         map[string]int `json:"documents"`
	SearchCacheHit    uint64         `json:"searchCacheHit"`
	SearchCacheMiss   uint64         `json:"searchCacheMiss"`
	SearchCacheBypass uint64         `json:"searchCacheBypass"`
	SearchCacheError  uint64         `json:"searchCacheError"`
}

type RuntimeSummaryDTO struct {
	Goroutines     int     `json:"goroutines"`
	HeapAllocBytes uint64  `json:"heapAllocBytes"`
	HeapSysBytes   uint64  `json:"heapSysBytes"`
	NumGC          uint32  `json:"numGc"`
	UptimeSeconds  float64 `json:"uptimeSeconds"`
}

type BufferSummaryDTO struct {
	LogsBuffered         int    `json:"logsBuffered"`
	LogsCapacity         int    `json:"logsCapacity"`
	LogsDropped          uint64 `json:"logsDropped"`
	LogsEstimatedBytes   int    `json:"logsEstimatedBytes"`
	TracesBuffered       int    `json:"tracesBuffered"`
	TracesCapacity       int    `json:"tracesCapacity"`
	TracesInflight       int    `json:"tracesInflight"`
	TracesDropped        uint64 `json:"tracesDropped"`
	TracesEstimatedBytes int    `json:"tracesEstimatedBytes"`
	OTelExportEnabled    bool   `json:"otelExportEnabled"`
}

type OverviewResponse struct {
	AIUsage      *AIUsageDTO           `json:"aiUsage,omitempty"`
	GeneratedAt  string                `json:"generatedAt"`
	Dependencies []DependencyHealthDTO `json:"dependencies"`
	HTTP         HTTPSummaryDTO        `json:"http"`
	Postgres     PostgresSummaryDTO    `json:"postgres"`
	Redis        RedisPoolSummaryDTO   `json:"redis"`
	LightRAG     LightRAGSummaryDTO    `json:"lightrag"`
	Assistant    AssistantSummaryDTO   `json:"assistant"`
	Model        ModelSummaryDTO       `json:"model"`
	Runtime      RuntimeSummaryDTO     `json:"runtime"`
	Buffers      BufferSummaryDTO      `json:"buffers"`
}

type LogEntryDTO struct {
	Seq       uint64            `json:"seq"`
	Timestamp string            `json:"timestamp"`
	Level     string            `json:"level"`
	Message   string            `json:"message"`
	Event     string            `json:"event,omitempty"`
	RequestID string            `json:"requestId,omitempty"`
	TraceID   string            `json:"traceId,omitempty"`
	SpanID    string            `json:"spanId,omitempty"`
	Attrs     map[string]string `json:"attrs,omitempty"`
}

type LogPageResponse struct {
	Items          []LogEntryDTO `json:"items"`
	TotalBuffered  int           `json:"totalBuffered"`
	Capacity       int           `json:"capacity"`
	DroppedTotal   uint64        `json:"droppedTotal"`
	EstimatedBytes int           `json:"estimatedBytes"`
}

type TraceSpanDTO struct {
	SpanID       string            `json:"spanId"`
	ParentSpanID string            `json:"parentSpanId,omitempty"`
	Name         string            `json:"name"`
	StartTime    string            `json:"startTime"`
	EndTime      string            `json:"endTime"`
	DurationMs   float64           `json:"durationMs"`
	Status       string            `json:"status"`
	ErrorClass   string            `json:"errorClass,omitempty"`
	Attrs        map[string]string `json:"attrs,omitempty"`
}

type TraceSummaryDTO struct {
	TraceID        string  `json:"traceId"`
	RequestID      string  `json:"requestId,omitempty"`
	RootName       string  `json:"rootName"`
	Method         string  `json:"method,omitempty"`
	Route          string  `json:"route,omitempty"`
	HTTPStatus     int     `json:"httpStatus,omitempty"`
	Status         string  `json:"status"`
	StartTime      string  `json:"startTime"`
	EndTime        string  `json:"endTime"`
	DurationMs     float64 `json:"durationMs"`
	SpanCount      int     `json:"spanCount"`
	TruncatedSpans int     `json:"truncatedSpans"`
}

type TracePageResponse struct {
	Items          []TraceSummaryDTO `json:"items"`
	TotalBuffered  int               `json:"totalBuffered"`
	Capacity       int               `json:"capacity"`
	InflightCount  int               `json:"inflightCount"`
	DroppedTotal   uint64            `json:"droppedTotal"`
	EstimatedBytes int               `json:"estimatedBytes"`
}

type TraceDetailResponse struct {
	TraceSummaryDTO
	Spans []TraceSpanDTO `json:"spans"`
}

func PresentOverview(in entity.Overview) OverviewResponse {
	deps := make([]DependencyHealthDTO, 0, len(in.Dependencies))
	for _, d := range in.Dependencies {
		deps = append(deps, DependencyHealthDTO{
			Name:       d.Name,
			Status:     d.Status,
			LatencyMs:  d.LatencyMs,
			ErrorClass: d.ErrorClass,
			CheckedAt:  d.CheckedAt.UTC().Format(time.RFC3339),
		})
	}
	routes := make([]RouteStatDTO, 0, len(in.HTTP.Routes))
	for _, r := range in.HTTP.Routes {
		routes = append(routes, RouteStatDTO{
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
	fallbacks := in.Assistant.FallbackByReason
	if fallbacks == nil {
		fallbacks = map[string]uint64{}
	}
	docs := in.LightRAG.Documents
	if docs == nil {
		docs = map[string]int{}
	}
	return OverviewResponse{
		AIUsage:      presentUsage(in.AIUsage),
		GeneratedAt:  in.GeneratedAt.UTC().Format(time.RFC3339),
		Dependencies: deps,
		HTTP: HTTPSummaryDTO{
			TotalRequests: in.HTTP.TotalRequests,
			Status2xx:     in.HTTP.Status2xx,
			Status3xx:     in.HTTP.Status3xx,
			Status4xx:     in.HTTP.Status4xx,
			Status5xx:     in.HTTP.Status5xx,
			P95LatencyMs:  in.HTTP.P95LatencyMs,
			Routes:        routes,
		},
		Postgres: PostgresSummaryDTO{
			MaxConnections:       in.Postgres.MaxConnections,
			TotalConnections:     in.Postgres.TotalConnections,
			AcquiredConnections:  in.Postgres.AcquiredConnections,
			IdleConnections:      in.Postgres.IdleConnections,
			EmptyAcquireCount:    in.Postgres.EmptyAcquireCount,
			EmptyAcquireWaitMs:   in.Postgres.EmptyAcquireWaitMs,
			CanceledAcquireCount: in.Postgres.CanceledAcquireCount,
			AppliedMigrations:    in.Postgres.AppliedMigrations,
		},
		Redis: RedisPoolSummaryDTO{
			TotalConns: in.Redis.TotalConns,
			IdleConns:  in.Redis.IdleConns,
			StaleConns: in.Redis.StaleConns,
			Hits:       in.Redis.Hits,
			Misses:     in.Redis.Misses,
			Timeouts:   in.Redis.Timeouts,
		},
		LightRAG: LightRAGSummaryDTO{
			TotalRequests:     in.LightRAG.TotalRequests,
			ErrorRequests:     in.LightRAG.ErrorRequests,
			QueriesTotal:      in.LightRAG.QueriesTotal,
			QueryP95Ms:        in.LightRAG.QueryP95Ms,
			Healthy:           in.LightRAG.Healthy,
			PipelineActive:    in.LightRAG.PipelineActive,
			RecoveryRequired:  in.LightRAG.RecoveryRequired,
			Documents:         docs,
			SearchCacheHit:    in.LightRAG.SearchCacheHit,
			SearchCacheMiss:   in.LightRAG.SearchCacheMiss,
			SearchCacheBypass: in.LightRAG.SearchCacheBypass,
			SearchCacheError:  in.LightRAG.SearchCacheError,
		},
		Assistant: AssistantSummaryDTO{
			TotalRuns:               in.Assistant.TotalRuns,
			ErrorRuns:               in.Assistant.ErrorRuns,
			TTFTP50Ms:               in.Assistant.TTFTP50Ms,
			TTFTP95Ms:               in.Assistant.TTFTP95Ms,
			FallbacksTotal:          in.Assistant.FallbacksTotal,
			FallbackByReason:        fallbacks,
			FeedbackUp:              in.Assistant.FeedbackUp,
			FeedbackDown:            in.Assistant.FeedbackDown,
			WebSearchOK:             in.Assistant.WebSearchOK,
			WebSearchFallback:       in.Assistant.WebSearchFallback,
			WebSearchError:          in.Assistant.WebSearchError,
			WebFetchOK:              in.Assistant.WebFetchOK,
			WebFetchError:           in.Assistant.WebFetchError,
			WebFetchSSRFBlock:       in.Assistant.WebFetchSSRFBlock,
			ReplyCacheHit:           in.Assistant.ReplyCacheHit,
			ReplyCacheMiss:          in.Assistant.ReplyCacheMiss,
			ReplyCacheBypass:        in.Assistant.ReplyCacheBypass,
			ReplyCacheError:         in.Assistant.ReplyCacheError,
			GuardrailStaticRefusals: in.Assistant.GuardrailStaticRefusals,
		},
		Model: ModelSummaryDTO{
			TotalRequests:    in.Model.TotalRequests,
			ErrorRequests:    in.Model.ErrorRequests,
			PromptTokens:     in.Model.PromptTokens,
			CompletionTokens: in.Model.CompletionTokens,
			TotalTokens:      in.Model.TotalTokens,
		},
		Runtime: RuntimeSummaryDTO{
			Goroutines:     in.Runtime.Goroutines,
			HeapAllocBytes: in.Runtime.HeapAllocBytes,
			HeapSysBytes:   in.Runtime.HeapSysBytes,
			NumGC:          in.Runtime.NumGC,
			UptimeSeconds:  in.Runtime.UptimeSeconds,
		},
		Buffers: BufferSummaryDTO{
			LogsBuffered:         in.Buffers.LogsBuffered,
			LogsCapacity:         in.Buffers.LogsCapacity,
			LogsDropped:          in.Buffers.LogsDropped,
			LogsEstimatedBytes:   in.Buffers.LogsEstimatedBytes,
			TracesBuffered:       in.Buffers.TracesBuffered,
			TracesCapacity:       in.Buffers.TracesCapacity,
			TracesInflight:       in.Buffers.TracesInflight,
			TracesDropped:        in.Buffers.TracesDropped,
			TracesEstimatedBytes: in.Buffers.TracesEstimatedBytes,
			OTelExportEnabled:    in.Buffers.OTelExportEnabled,
		},
	}
}

func PresentLogs(in entity.LogPage) LogPageResponse {
	items := make([]LogEntryDTO, 0, len(in.Items))
	for _, e := range in.Items {
		items = append(items, LogEntryDTO{
			Seq:       e.Seq,
			Timestamp: e.Timestamp.UTC().Format(time.RFC3339Nano),
			Level:     e.Level,
			Message:   e.Message,
			Event:     e.Event,
			RequestID: e.RequestID,
			TraceID:   e.TraceID,
			SpanID:    e.SpanID,
			Attrs:     e.Attrs,
		})
	}
	return LogPageResponse{
		Items:          items,
		TotalBuffered:  in.TotalBuffered,
		Capacity:       in.Capacity,
		DroppedTotal:   in.DroppedTotal,
		EstimatedBytes: in.EstimatedBytes,
	}
}

func PresentTraces(in entity.TracePage) TracePageResponse {
	items := make([]TraceSummaryDTO, 0, len(in.Items))
	for _, tr := range in.Items {
		items = append(items, presentTraceSummary(tr))
	}
	return TracePageResponse{
		Items:          items,
		TotalBuffered:  in.TotalBuffered,
		Capacity:       in.Capacity,
		InflightCount:  in.InflightCount,
		DroppedTotal:   in.DroppedTotal,
		EstimatedBytes: in.EstimatedBytes,
	}
}

func PresentTraceDetail(in entity.TraceDetail) TraceDetailResponse {
	spans := make([]TraceSpanDTO, 0, len(in.Spans))
	for _, sp := range in.Spans {
		spans = append(spans, TraceSpanDTO{
			SpanID:       sp.SpanID,
			ParentSpanID: sp.ParentSpanID,
			Name:         sp.Name,
			StartTime:    sp.StartTime.UTC().Format(time.RFC3339Nano),
			EndTime:      sp.EndTime.UTC().Format(time.RFC3339Nano),
			DurationMs:   sp.DurationMs,
			Status:       sp.Status,
			ErrorClass:   sp.ErrorClass,
			Attrs:        sp.Attrs,
		})
	}
	return TraceDetailResponse{
		TraceSummaryDTO: presentTraceSummary(in.TraceSummary),
		Spans:           spans,
	}
}

func presentTraceSummary(tr entity.TraceSummary) TraceSummaryDTO {
	return TraceSummaryDTO{
		TraceID:        tr.TraceID,
		RequestID:      tr.RequestID,
		RootName:       tr.RootName,
		Method:         tr.Method,
		Route:          tr.Route,
		HTTPStatus:     tr.HTTPStatus,
		Status:         tr.Status,
		StartTime:      tr.StartTime.UTC().Format(time.RFC3339Nano),
		EndTime:        tr.EndTime.UTC().Format(time.RFC3339Nano),
		DurationMs:     tr.DurationMs,
		SpanCount:      tr.SpanCount,
		TruncatedSpans: tr.TruncatedSpans,
	}
}
