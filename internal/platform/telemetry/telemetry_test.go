package telemetry

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func TestSetupDisabledIsNoop(t *testing.T) {
	shutdown, err := Setup(context.Background(), Config{Enabled: false})
	if err != nil {
		t.Fatalf("Setup(disabled) err=%v", err)
	}
	defer func() { _ = shutdown(context.Background()) }()

	ctx, span := StartSpan(context.Background(), "noop.test")
	defer span.End()
	if got := TraceIDFromContext(ctx); got != "" {
		t.Fatalf("expected empty trace ID when disabled, got %q", got)
	}
}

func TestTraceContextHandlerInjectsTraceAndSpanIDs(t *testing.T) {
	exporter := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter))
	prev := otel.GetTracerProvider()
	otel.SetTracerProvider(tp)
	defer func() {
		otel.SetTracerProvider(prev)
		_ = tp.Shutdown(context.Background())
	}()

	var buf bytes.Buffer
	logger := slog.New(NewTraceContextHandler(slog.NewJSONHandler(&buf, nil)))

	ctx, span := StartSpan(context.Background(), "assistant.triage", attribute.String("tier", "T2_RESEARCH"))
	traceID := TraceIDFromContext(ctx)
	if traceID == "" {
		t.Fatal("expected valid trace ID in active span context")
	}
	logger.InfoContext(ctx, "triage finished", "outcome", "ok")
	span.End()

	out := buf.String()
	if !strings.Contains(out, `"trace_id":"`+traceID+`"`) {
		t.Fatalf("expected log to contain trace_id %q, got %s", traceID, out)
	}
	if !strings.Contains(out, `"span_id":"`) {
		t.Fatalf("expected log to contain span_id, got %s", out)
	}

	spans := exporter.GetSpans()
	if len(spans) != 1 || spans[0].Name != "assistant.triage" {
		t.Fatalf("unexpected exported spans: %+v", spans)
	}
}

func TestTraceContextHandlerOmitsIDsWithoutSpan(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(NewTraceContextHandler(slog.NewJSONHandler(&buf, nil)))
	logger.InfoContext(context.Background(), "plain log")
	out := buf.String()
	if strings.Contains(out, "trace_id") || strings.Contains(out, "span_id") {
		t.Fatalf("expected no trace/span IDs without active span, got %s", out)
	}
}
