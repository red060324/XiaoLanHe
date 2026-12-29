package entity

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/red060324/XiaoLanHe/internal/platform/aiusage"
)

var (
	ErrInvalidFilter = errors.New("invalid observability filter")
	ErrNotFound      = errors.New("trace not found")
)

var (
	safeIDRegex      = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)
	safeTraceIDRegex = regexp.MustCompile(`^[0-9a-fA-F]{1,64}$`)
	exactTraceRegex  = regexp.MustCompile(`^[0-9a-fA-F]{16,64}$`)
	safeRouteRegex   = regexp.MustCompile(`^/[A-Za-z0-9/_:*.-]{0,63}$`)
)

type DependencyHealth struct {
	Name       string
	Status     string // ok | unavailable
	LatencyMs  float64
	ErrorClass string // "" | deadline | unavailable
	CheckedAt  time.Time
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

type HTTPSummary struct {
	TotalRequests uint64
	Status2xx     uint64
	Status3xx     uint64
	Status4xx     uint64
	Status5xx     uint64
	P95LatencyMs  float64
	Routes        []RouteStat
}

type PostgresSummary struct {
	MaxConnections       int64
	TotalConnections     int64
	AcquiredConnections  int64
	IdleConnections      int64
	EmptyAcquireCount    int64
	EmptyAcquireWaitMs   float64
	CanceledAcquireCount int64
	AppliedMigrations    int
}

type RedisPoolSummary struct {
	TotalConns uint32
	IdleConns  uint32
	StaleConns uint32
	Hits       uint32
	Misses     uint32
	Timeouts   uint32
}

type AssistantSummary struct {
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

type ModelSummary struct {
	TotalRequests    uint64
	ErrorRequests    uint64
	PromptTokens     uint64
	CompletionTokens uint64
	TotalTokens      uint64
}

type LightRAGSummary struct {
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

type RuntimeSummary struct {
	Goroutines     int
	HeapAllocBytes uint64
	HeapSysBytes   uint64
	NumGC          uint32
	UptimeSeconds  float64
}

type MetricsSnapshot struct {
	AIUsage   aiusage.Snapshot
	HTTP      HTTPSummary
	Postgres  PostgresSummary
	Assistant AssistantSummary
	Model     ModelSummary
	LightRAG  LightRAGSummary
	Runtime   RuntimeSummary
}

type BufferSummary struct {
	LogsBuffered         int
	LogsCapacity         int
	LogsDropped          uint64
	LogsEstimatedBytes   int
	TracesBuffered       int
	TracesCapacity       int
	TracesInflight       int
	TracesDropped        uint64
	TracesEstimatedBytes int
	OTelExportEnabled    bool
}

type Overview struct {
	AIUsage      aiusage.Snapshot
	GeneratedAt  time.Time
	Dependencies []DependencyHealth
	HTTP         HTTPSummary
	Postgres     PostgresSummary
	Redis        RedisPoolSummary
	LightRAG     LightRAGSummary
	Assistant    AssistantSummary
	Model        ModelSummary
	Runtime      RuntimeSummary
	Buffers      BufferSummary
}

type LogEntry struct {
	Seq       uint64
	Timestamp time.Time
	Level     string
	Message   string
	Event     string
	RequestID string
	TraceID   string
	SpanID    string
	Attrs     map[string]string
}

type LogPage struct {
	Items          []LogEntry
	TotalBuffered  int
	Capacity       int
	DroppedTotal   uint64
	EstimatedBytes int
}

type LogFilter struct {
	Level     string // all | info | warn | error
	RequestID string
	TraceID   string
	Event     string
	Limit     int
}

type TraceSpan struct {
	SpanID       string
	ParentSpanID string
	Name         string
	StartTime    time.Time
	EndTime      time.Time
	DurationMs   float64
	Status       string
	ErrorClass   string
	Attrs        map[string]string
}

type TraceSummary struct {
	TraceID        string
	RequestID      string
	RootName       string
	Method         string
	Route          string
	HTTPStatus     int
	Status         string
	StartTime      time.Time
	EndTime        time.Time
	DurationMs     float64
	SpanCount      int
	TruncatedSpans int
}

type TraceDetail struct {
	TraceSummary
	Spans []TraceSpan
}

type TracePage struct {
	Items          []TraceSummary
	TotalBuffered  int
	Capacity       int
	InflightCount  int
	DroppedTotal   uint64
	EstimatedBytes int
}

type TraceFilter struct {
	RequestID string
	TraceID   string
	Route     string
	Status    string // all | ok | error
	Limit     int
}

func ParseLogFilter(level, requestID, traceID, event, limitRaw string) (LogFilter, error) {
	lvl := strings.ToLower(strings.TrimSpace(level))
	if lvl == "" {
		lvl = "all"
	}
	switch lvl {
	case "all", "info", "warn", "error":
	default:
		return LogFilter{}, ErrInvalidFilter
	}

	reqID := strings.TrimSpace(requestID)
	if reqID != "" && !safeIDRegex.MatchString(reqID) {
		return LogFilter{}, ErrInvalidFilter
	}
	trID := strings.ToLower(strings.TrimSpace(traceID))
	if trID != "" && !safeTraceIDRegex.MatchString(trID) {
		return LogFilter{}, ErrInvalidFilter
	}
	ev := strings.TrimSpace(event)
	if ev != "" && !safeIDRegex.MatchString(ev) {
		return LogFilter{}, ErrInvalidFilter
	}

	limit := 100
	if raw := strings.TrimSpace(limitRaw); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > 300 {
			return LogFilter{}, ErrInvalidFilter
		}
		limit = parsed
	}
	return LogFilter{
		Level:     lvl,
		RequestID: reqID,
		TraceID:   trID,
		Event:     ev,
		Limit:     limit,
	}, nil
}

func ParseTraceFilter(requestID, traceID, route, status, limitRaw string) (TraceFilter, error) {
	st := strings.ToLower(strings.TrimSpace(status))
	if st == "" {
		st = "all"
	}
	switch st {
	case "all", "ok", "error":
	default:
		return TraceFilter{}, ErrInvalidFilter
	}

	reqID := strings.TrimSpace(requestID)
	if reqID != "" && !safeIDRegex.MatchString(reqID) {
		return TraceFilter{}, ErrInvalidFilter
	}
	trID := strings.ToLower(strings.TrimSpace(traceID))
	if trID != "" && !safeTraceIDRegex.MatchString(trID) {
		return TraceFilter{}, ErrInvalidFilter
	}
	rt := strings.TrimSpace(route)
	if rt != "" && !safeRouteRegex.MatchString(rt) {
		return TraceFilter{}, ErrInvalidFilter
	}

	limit := 50
	if raw := strings.TrimSpace(limitRaw); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > 100 {
			return TraceFilter{}, ErrInvalidFilter
		}
		limit = parsed
	}
	return TraceFilter{
		RequestID: reqID,
		TraceID:   trID,
		Route:     rt,
		Status:    st,
		Limit:     limit,
	}, nil
}

func ValidateTraceID(raw string) (string, error) {
	trimmed := strings.ToLower(strings.TrimSpace(raw))
	if !exactTraceRegex.MatchString(trimmed) {
		return "", ErrInvalidFilter
	}
	return trimmed, nil
}
