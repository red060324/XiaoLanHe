package telemetry

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"time"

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

type Config struct {
	Enabled      bool
	OTLPEndpoint string
	ServiceName  string
	SampleRatio  float64
}

// Setup initializes the process-wide OpenTelemetry TracerProvider and LoggerProvider.
// When Enabled is false, it installs a zero-overhead noop provider and never
// initiates network traffic.
func Setup(ctx context.Context, cfg Config) (func(context.Context) error, error) {
	if !cfg.Enabled {
		otel.SetTracerProvider(noop.NewTracerProvider())
		return func(context.Context) error { return nil }, nil
	}

	serviceName := strings.TrimSpace(cfg.ServiceName)
	if serviceName == "" {
		serviceName = "xiaolanhe"
	}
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
		parsed, err := url.Parse(endpoint)
		if err != nil || parsed.Host == "" {
			return nil, fmt.Errorf("parse OTLP endpoint: %w", err)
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

	traceExporter, err := otlptracehttp.New(ctx, traceOpts...)
	if err != nil {
		return nil, fmt.Errorf("create OTLP trace exporter: %w", err)
	}

	res, err := resource.New(ctx,
		resource.WithAttributes(
			semconv.ServiceName(serviceName),
		),
	)
	if err != nil {
		return nil, fmt.Errorf("create OTel resource: %w", err)
	}

	tp := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(traceExporter,
			sdktrace.WithBatchTimeout(2*time.Second),
			sdktrace.WithExportTimeout(3*time.Second),
		),
		sdktrace.WithSampler(sdktrace.ParentBased(sdktrace.TraceIDRatioBased(sampleRatio))),
		sdktrace.WithResource(res),
	)
	otel.SetTracerProvider(tp)
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	))

	var lp *sdklog.LoggerProvider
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

// RecordError records a non-nil error and sets span error status.
func RecordError(span trace.Span, err error) {
	if span == nil || err == nil {
		return
	}
	span.RecordError(err)
	span.SetStatus(codes.Error, err.Error())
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

// NewSlogHandler returns a TraceContext-enriched slog.Handler that always writes
// to primary (e.g. stderr) and, when OTLP export is enabled, also ships structured
// logs to the OpenTelemetry LoggerProvider (e.g. Grafana Loki via OTLP/HTTP).
func NewSlogHandler(primary slog.Handler, otelEnabled bool, serviceName string) slog.Handler {
	enriched := NewTraceContextHandler(primary)
	if !otelEnabled {
		return enriched
	}
	name := strings.TrimSpace(serviceName)
	if name == "" {
		name = "xiaolanhe"
	}
	otelHandler := otelslog.NewHandler(name)
	return &multiHandler{handlers: []slog.Handler{enriched, otelHandler}}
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

// TraceContextHandler wraps an slog.Handler and automatically attaches trace_id
// and span_id attributes whenever a log call passes a context carrying a valid span.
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
		if sc := trace.SpanContextFromContext(ctx); sc.IsValid() {
			cloned := rec.Clone()
			cloned.AddAttrs(
				slog.String("trace_id", sc.TraceID().String()),
				slog.String("span_id", sc.SpanID().String()),
			)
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
