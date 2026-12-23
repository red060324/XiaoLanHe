package telemetry

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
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

type stubClassifiedErr struct {
	msg   string
	class string
}

func (e *stubClassifiedErr) Error() string               { return e.msg }
func (e *stubClassifiedErr) TelemetryErrorClass() string { return e.class }

func TestErrorClassEmptyShellAndWhitelistSanitization(t *testing.T) {
	emptyErr := &stubClassifiedErr{msg: "extracted web page content insufficient or JS shell", class: "empty_shell"}
	if got := ErrorClass(emptyErr); got != "empty_shell" {
		t.Fatalf("ErrorClass(emptyErr)=%q, want empty_shell", got)
	}
	if got := ErrorClass(fmt.Errorf("wrapped: %w", emptyErr)); got != "empty_shell" {
		t.Fatalf("ErrorClass(wrapped emptyErr)=%q, want empty_shell", got)
	}

	// Non-whitelisted TelemetryErrorClass must collapse to internal_error (low-cardinality guard).
	arbitraryErr := &stubClassifiedErr{msg: "raw secret url https://secret.example", class: "custom_high_cardinality_value"}
	if got := ErrorClass(arbitraryErr); got != "internal_error" {
		t.Fatalf("ErrorClass(non-whitelisted)=%q, want internal_error", got)
	}

	// TraceRingBuffer preserves empty_shell on recorded span.
	ring := NewTraceRingBuffer(8)
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(NewLocalRingSpanProcessor(ring)))
	t.Cleanup(func() { _ = tp.Shutdown(context.Background()) })
	prev := otel.GetTracerProvider()
	otel.SetTracerProvider(tp)
	t.Cleanup(func() { otel.SetTracerProvider(prev) })

	rootCtx, rootSpan := tp.Tracer("test").Start(context.Background(), "POST /api/chat/stream", trace.WithSpanKind(trace.SpanKindServer))
	_, child := StartSpan(rootCtx, "assistant.web_fetch")
	RecordError(child, emptyErr)
	child.End()
	rootSpan.End()

	snap := ring.List(TraceFilter{Limit: 5})
	if len(snap.Items) != 1 {
		t.Fatalf("expected 1 trace, got %d", len(snap.Items))
	}
	detail, ok := ring.Get(snap.Items[0].TraceID)
	if !ok {
		t.Fatal("missing trace detail")
	}
	found := false
	for _, sp := range detail.Spans {
		if sp.Name == "assistant.web_fetch" && sp.Attrs["error.class"] == "empty_shell" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected error.class=empty_shell in TraceRingBuffer, got %+v", detail.Spans)
	}
}
