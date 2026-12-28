package telemetry

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"github.com/red060324/XiaoLanHe/internal/platform/httpx"
	"go.opentelemetry.io/contrib/bridges/otelslog"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploghttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/log/global"
	"go.opentelemetry.io/otel/propagation"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.26.0"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"
)

const instrumentationScope = "github.com/red060324/XiaoLanHe"

type suppressTelemetryKey struct{}

// WithSuppressTelemetry marks ctx so synthetic offline replay runs do not emit
// Prometheus metrics or slog entries into live observability buffers.
func WithSuppressTelemetry(ctx context.Context) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, suppressTelemetryKey{}, true)
}

// IsTelemetrySuppressed reports whether ctx suppresses Prometheus metrics/logs.
func IsTelemetrySuppressed(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	v, _ := ctx.Value(suppressTelemetryKey{}).(bool)
	return v
}

type Config struct {
	Enabled        bool
	OTLPEndpoint   string
	ServiceName    string
	SampleRatio    float64
	LocalTraceRing *TraceRingBuffer
}

// Setup initializes the process-wide OpenTelemetry TracerProvider and optional
// LoggerProvider.
//
// Three operating modes are supported:
//  1. Enabled=false, LocalTraceRing=nil: installs a zero-overhead noop provider
//     and makes zero external network calls.
//  2. Enabled=false, LocalTraceRing!=nil: installs an in-process TracerProvider
//     backed solely by localRingSpanProcessor with zero external network calls.
//  3. Enabled=true: exports spans/logs over OTLP/HTTP and, when LocalTraceRing
//     is non-nil, simultaneously captures bounded local traces.
func Setup(ctx context.Context, cfg Config) (func(context.Context) error, error) {
	if !cfg.Enabled && cfg.LocalTraceRing == nil {
		otel.SetTracerProvider(noop.NewTracerProvider())
		return func(context.Context) error { return nil }, nil
	}

	serviceName := strings.TrimSpace(cfg.ServiceName)
	if serviceName == "" {
		serviceName = "xiaolanhe"
	}

	res, err := resource.New(ctx,
		resource.WithAttributes(
			semconv.ServiceName(serviceName),
		),
	)
	if err != nil {
		return nil, fmt.Errorf("create OTel resource: %w", err)
	}

	tpOpts := []sdktrace.TracerProviderOption{
		sdktrace.WithResource(res),
	}
	if cfg.LocalTraceRing != nil {
		tpOpts = append(tpOpts, sdktrace.WithSpanProcessor(NewLocalRingSpanProcessor(cfg.LocalTraceRing)))
	}

	var lp *sdklog.LoggerProvider
	if cfg.Enabled {
		sampleRatio := cfg.SampleRatio
		if sampleRatio <= 0 || sampleRatio > 1 {
			sampleRatio = 1.0
		}

		traceOpts := []otlptracehttp.Option{
			otlptracehttp.WithTimeout(3 * time.Second),
		}
		logOpts := []otlploghttp.Option{
			otlploghttp.WithTimeout(3 * time.Second),
		}
		endpoint := strings.TrimRight(strings.TrimSpace(cfg.OTLPEndpoint), "/")
		if endpoint != "" {
			parsed, parseErr := url.Parse(endpoint)
			if parseErr != nil || parsed.Host == "" {
				return nil, fmt.Errorf("parse OTLP endpoint: %w", parseErr)
			}
			traceOpts = append(traceOpts, otlptracehttp.WithEndpoint(parsed.Host))
			logOpts = append(logOpts, otlploghttp.WithEndpoint(parsed.Host))
			if parsed.Path != "" && parsed.Path != "/" {
				basePath := strings.TrimRight(parsed.Path, "/")
				traceOpts = append(traceOpts, otlptracehttp.WithURLPath(basePath+"/v1/traces"))
				logOpts = append(logOpts, otlploghttp.WithURLPath(basePath+"/v1/logs"))
			}
			if parsed.Scheme == "http" {
				traceOpts = append(traceOpts, otlptracehttp.WithInsecure())
				logOpts = append(logOpts, otlploghttp.WithInsecure())
			}
		}

		traceExporter, exportErr := otlptracehttp.New(ctx, traceOpts...)
		if exportErr != nil {
			return nil, fmt.Errorf("create OTLP trace exporter: %w", exportErr)
		}
		tpOpts = append(tpOpts,
			sdktrace.WithBatcher(traceExporter,
				sdktrace.WithBatchTimeout(2*time.Second),
				sdktrace.WithExportTimeout(3*time.Second),
			),
			sdktrace.WithSampler(sdktrace.ParentBased(sdktrace.TraceIDRatioBased(sampleRatio))),
		)

		if logExporter, logErr := otlploghttp.New(ctx, logOpts...); logErr == nil {
			lp = sdklog.NewLoggerProvider(
				sdklog.WithProcessor(sdklog.NewBatchProcessor(logExporter,
					sdklog.WithExportInterval(2*time.Second),
					sdklog.WithExportTimeout(3*time.Second),
				)),
				sdklog.WithResource(res),
			)
			global.SetLoggerProvider(lp)
		}
	} else {
		tpOpts = append(tpOpts, sdktrace.WithSampler(sdktrace.AlwaysSample()))
	}

	tp := sdktrace.NewTracerProvider(tpOpts...)
	otel.SetTracerProvider(tp)
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	))

	return func(shutdownCtx context.Context) error {
		var errs []error
		if tp != nil {
			errs = append(errs, tp.Shutdown(shutdownCtx))
		}
		if lp != nil {
			errs = append(errs, lp.Shutdown(shutdownCtx))
		}
		return errors.Join(errs...)
	}, nil
}

// Tracer returns the shared XiaoLanHe tracer backed by the active global provider.
func Tracer() trace.Tracer {
	return otel.Tracer(instrumentationScope)
}

// StartSpan starts a child span with safe bounded attributes.
func StartSpan(ctx context.Context, name string, attrs ...attribute.KeyValue) (context.Context, trace.Span) {
	return Tracer().Start(ctx, name, trace.WithAttributes(attrs...))
}

type telemetryErrorClassifier interface {
	TelemetryErrorClass() string
}

// ErrorClass maps an arbitrary error to a low-cardinality, secret-free category.
// It deliberately never returns raw err.Error().
func ErrorClass(err error) string {
	if err == nil {
		return ""
	}
	switch {
	case errors.Is(err, context.Canceled):
		return "cancelled"
	case errors.Is(err, context.DeadlineExceeded):
		return "deadline"
	}
	var classifier telemetryErrorClassifier
	if errors.As(err, &classifier) && classifier != nil {
		return sanitizeErrorClassLabel(classifier.TelemetryErrorClass())
	}
	lower := strings.ToLower(err.Error())
	switch {
	case strings.Contains(lower, "timeout") || strings.Contains(lower, "deadline"):
		return "deadline"
	case strings.Contains(lower, "canceled") || strings.Contains(lower, "cancelled"):
		return "cancelled"
	case strings.Contains(lower, "content insufficient") || strings.Contains(lower, "js shell") || strings.Contains(lower, "insufficient readable content") || strings.Contains(lower, "anti-bot shell"):
		return "empty_shell"
	case strings.Contains(lower, "invalid") || strings.Contains(lower, "bad request") || strings.Contains(lower, "malformed"):
		return "invalid_input"
	case strings.Contains(lower, "not found") || strings.Contains(lower, "no rows"):
		return "not_found"
	case strings.Contains(lower, "conflict") || strings.Contains(lower, "duplicate"):
		return "conflict"
	case strings.Contains(lower, "unauthenticated") || strings.Contains(lower, "unauthorized"):
		return "unauthorized"
	case strings.Contains(lower, "forbidden") || strings.Contains(lower, "permission") || strings.Contains(lower, "blocked"):
		return "forbidden"
	case strings.Contains(lower, "unavailable") || strings.Contains(lower, "connection refused") || strings.Contains(lower, "dial ") || strings.Contains(lower, "http 5") || strings.Contains(lower, "eof"):
		return "dependency_unavailable"
	default:
		return "internal_error"
	}
}

var validErrorClasses = map[string]bool{
	"cancelled":              true,
	"deadline":               true,
	"empty_shell":            true,
	"invalid_input":          true,
	"not_found":              true,
	"conflict":               true,
	"unauthorized":           true,
	"forbidden":              true,
	"dependency_unavailable": true,
	"internal_error":         true,
	"http_error":             true,
}

func sanitizeErrorClassLabel(raw string) string {
	lower := strings.ToLower(strings.TrimSpace(raw))
	if validErrorClasses[lower] {
		return lower
	}
	return "internal_error"
}

// RecordError records a bounded, secret-free error classification on span
// without emitting raw err.Error() or exception events.
func RecordError(span trace.Span, err error) {
	if span == nil || err == nil {
		return
	}
	class := ErrorClass(err)
	span.SetAttributes(attribute.String("error.class", class))
	span.SetStatus(codes.Error, class)
}

// TraceIDFromContext returns the hex trace ID if ctx carries a valid recording span.
func TraceIDFromContext(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	sc := trace.SpanContextFromContext(ctx)
	if !sc.IsValid() {
		return ""
	}
	return sc.TraceID().String()
}

// NewSlogHandler returns a centrally redacted, context-enriched slog.Handler
// that writes to primary and, when OTLP export is enabled, also ships sanitized
// structured logs to the OpenTelemetry LoggerProvider.
func NewSlogHandler(primary slog.Handler, otelEnabled bool, serviceName string) slog.Handler {
	return NewObservabilitySlogHandler(primary, nil, otelEnabled, serviceName)
}

// NewObservabilitySlogHandler wraps primary, optional in-process LogRingBuffer,
// and optional OTLP log bridge behind a single outermost SanitizeAndEnrichHandler
// so every sink receives identical redacted, context-correlated records.
func NewObservabilitySlogHandler(primary slog.Handler, logRing *LogRingBuffer, otelEnabled bool, serviceName string) slog.Handler {
	sinks := make([]slog.Handler, 0, 3)
	if primary != nil {
		sinks = append(sinks, primary)
	}
	if logRing != nil {
		sinks = append(sinks, newRingBufferSlogHandler(logRing))
	}
	if otelEnabled {
		name := strings.TrimSpace(serviceName)
		if name == "" {
			name = "xiaolanhe"
		}
		sinks = append(sinks, otelslog.NewHandler(name))
	}
	if len(sinks) == 0 {
		return nil
	}
	var target slog.Handler
	if len(sinks) == 1 {
		target = sinks[0]
	} else {
		target = &multiHandler{handlers: sinks}
	}
	return NewSanitizeAndEnrichHandler(target)
}

type multiHandler struct {
	handlers []slog.Handler
}

func (m *multiHandler) Enabled(ctx context.Context, level slog.Level) bool {
	for _, h := range m.handlers {
		if h.Enabled(ctx, level) {
			return true
		}
	}
	return false
}

func (m *multiHandler) Handle(ctx context.Context, rec slog.Record) error {
	var errs []error
	for _, h := range m.handlers {
		if h.Enabled(ctx, rec.Level) {
			if err := h.Handle(ctx, rec.Clone()); err != nil {
				errs = append(errs, err)
			}
		}
	}
	return errors.Join(errs...)
}

func (m *multiHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	next := make([]slog.Handler, len(m.handlers))
	for i, h := range m.handlers {
		next[i] = h.WithAttrs(attrs)
	}
	return &multiHandler{handlers: next}
}

func (m *multiHandler) WithGroup(name string) slog.Handler {
	next := make([]slog.Handler, len(m.handlers))
	for i, h := range m.handlers {
		next[i] = h.WithGroup(name)
	}
	return &multiHandler{handlers: next}
}

// TraceContextHandler wraps an slog.Handler and automatically attaches
// request_id, trace_id, and span_id attributes whenever present in ctx.
type TraceContextHandler struct {
	next slog.Handler
}

func NewTraceContextHandler(next slog.Handler) slog.Handler {
	if next == nil {
		return nil
	}
	return &TraceContextHandler{next: next}
}

func (h *TraceContextHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.next.Enabled(ctx, level)
}

func (h *TraceContextHandler) Handle(ctx context.Context, rec slog.Record) error {
	if ctx != nil {
		reqID := httpx.RequestIDFromContext(ctx)
		sc := trace.SpanContextFromContext(ctx)
		if reqID != "" || sc.IsValid() {
			cloned := rec.Clone()
			if reqID != "" {
				cloned.AddAttrs(slog.String("request_id", reqID))
			}
			if sc.IsValid() {
				cloned.AddAttrs(
					slog.String("trace_id", sc.TraceID().String()),
					slog.String("span_id", sc.SpanID().String()),
				)
			}
			return h.next.Handle(ctx, cloned)
		}
	}
	return h.next.Handle(ctx, rec)
}

func (h *TraceContextHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &TraceContextHandler{next: h.next.WithAttrs(attrs)}
}

func (h *TraceContextHandler) WithGroup(name string) slog.Handler {
	return &TraceContextHandler{next: h.next.WithGroup(name)}
}
