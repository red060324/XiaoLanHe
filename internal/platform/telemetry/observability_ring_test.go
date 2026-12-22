package telemetry

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/red060324/XiaoLanHe/internal/platform/httpx"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	otellog "go.opentelemetry.io/otel/log"
	"go.opentelemetry.io/otel/log/global"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
)

type secretLogValuer struct {
	secret string
}

func (v secretLogValuer) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("token", v.secret),
		slog.String("note", "Bearer "+v.secret),
	)
}

type memoryOTLPLogExporter struct {
	mu      sync.Mutex
	records []sdklog.Record
}

func (e *memoryOTLPLogExporter) Export(_ context.Context, records []sdklog.Record) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, r := range records {
		e.records = append(e.records, r.Clone())
	}
	return nil
}

func (e *memoryOTLPLogExporter) Shutdown(context.Context) error   { return nil }
func (e *memoryOTLPLogExporter) ForceFlush(context.Context) error { return nil }

// formatOTLPLogRecords renders body + all attributes from recorded sdklog records.
func formatOTLPLogRecords(e *memoryOTLPLogExporter) (int, string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	var sb strings.Builder
	for _, r := range e.records {
		sb.WriteString(r.Body().AsString())
		sb.WriteByte(' ')
		r.WalkAttributes(func(kv otellog.KeyValue) bool {
			sb.WriteString(kv.Key)
			sb.WriteByte('=')
			sb.WriteString(kv.Value.String())
			sb.WriteByte(' ')
			return true
		})
		sb.WriteByte('\n')
	}
	return len(e.records), sb.String()
}

// V1: Bounded LogRingBuffer + TraceRingBuffer (Root slot reservation, 128 inflight cap, 5m TTL, <=12 attrs, <=64 runes, <=4 MiB, -race, deep-copy isolation)
func TestLogAndTraceRingBuffersEnforceBoundsAndConcurrency(t *testing.T) {
	// 1. LogRingBuffer bounds (350 pushed -> 300 buffered, 50 dropped, <=16 attrs, <=256 runes)
	logRing := NewLogRingBuffer(DefaultLogRingCapacity)
	longVal := strings.Repeat("a", 400)
	for i := range 350 {
		attrs := make(map[string]string, 24)
		attrs["long"] = longVal
		for k := range 23 {
			attrs[fmt.Sprintf("k%02d", k)] = fmt.Sprintf("v-%d-%d", i, k)
		}
		logRing.Push(LogEntry{
			Level:   "INFO",
			Message: fmt.Sprintf("msg-%03d-%s", i, longVal),
			Event:   "test.event",
			Attrs:   attrs,
		})
	}
	// Self-observation INFO noise must be dropped without touching DroppedTotal
	logRing.Push(LogEntry{Level: "INFO", Message: "routine read", Event: "admin.observability"})
	logRing.Push(LogEntry{Level: "WARN", Message: "probe degraded", Event: "admin.observability"})

	snap := logRing.Query(LogFilter{Limit: 300})
	if snap.TotalBuffered != 300 {
		t.Fatalf("expected 300 buffered logs, got %d", snap.TotalBuffered)
	}
	if snap.DroppedTotal != 51 {
		t.Fatalf("expected 51 dropped logs (50 from 350 + 1 from WARN), got %d", snap.DroppedTotal)
	}
	if snap.Items[0].Event != "admin.observability" || snap.Items[0].Level != "WARN" {
		t.Fatalf("expected newest entry to be admin.observability WARN, got %+v", snap.Items[0])
	}
	for _, item := range snap.Items {
		if utf8.RuneCountInString(item.Message) > MaxLogMessageRunes {
			t.Fatalf("message exceeded %d runes: %d", MaxLogMessageRunes, utf8.RuneCountInString(item.Message))
		}
		if len(item.Attrs) > MaxLogAttrs {
			t.Fatalf("attrs exceeded %d: %d", MaxLogAttrs, len(item.Attrs))
		}
		for k, v := range item.Attrs {
			if utf8.RuneCountInString(v) > MaxLogAttrRunes {
				t.Fatalf("attr %s exceeded %d runes: %d", k, MaxLogAttrRunes, utf8.RuneCountInString(v))
			}
		}
	}
	// Mutate returned copy and ensure internal ring is unaffected
	snap.Items[1].Message = "MUTATED"
	if snap.Items[1].Attrs != nil {
		snap.Items[1].Attrs["k00"] = "MUTATED"
	}
	recheck := logRing.Query(LogFilter{Limit: 2})
	if recheck.Items[1].Message == "MUTATED" || recheck.Items[1].Attrs["k00"] == "MUTATED" {
		t.Fatal("LogRingBuffer returned shared reference instead of deep copy")
	}

	// 2. TraceRingBuffer bounds: 120 root traces -> 100 buffered, 20 dropped
	traceRing := NewTraceRingBuffer(DefaultTraceRingCapacity)
	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	var mu sync.Mutex
	traceRing.SetClock(func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return now
	})

	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(NewLocalRingSpanProcessor(traceRing)))
	defer func() { _ = tp.Shutdown(context.Background()) }()
	tracer := tp.Tracer("test")

	for i := range 120 {
		_, sp := tracer.Start(context.Background(), fmt.Sprintf("GET /api/item/%d", i),
			trace.WithAttributes(
				attribute.String("http.method", "GET"),
				attribute.String("http.route", "/api/items"),
				attribute.Int("http.status_code", 200),
				attribute.String("http.request_id", fmt.Sprintf("req-%03d", i)),
			),
		)
		sp.End()
	}
	tSnap := traceRing.List(TraceFilter{Limit: 100})
	if tSnap.TotalBuffered != 100 || tSnap.DroppedTotal != 20 {
		t.Fatalf("expected 100 buffered / 20 dropped traces, got %d / %d", tSnap.TotalBuffered, tSnap.DroppedTotal)
	}

	// 3. 60-span trace (1 Root + 59 children) -> Root slot permanently reserved (1 Root + 47 children = 48, truncatedSpans = 12)
	// Plus verify whitelist filtering, <= 12 attrs, <= 64 rune truncation, and late async child drop
	rootCtx, rootSpan := tracer.Start(context.Background(), "POST /api/chat/stream",
		trace.WithAttributes(
			attribute.String("http.method", "POST"),
			attribute.String("http.route", "/api/chat/stream"),
			attribute.Int("http.status_code", 200),
			attribute.String("http.request_id", "req-60"),
			// Non-whitelisted must be dropped
			attribute.String("user.prompt", "SECRET_PROMPT"),
			attribute.String("raw.body", "SECRET_BODY"),
			attribute.String("game.query", "SECRET_GAME_QUERY"),
			// Many allowlisted attrs (> 12 total with HTTP attrs) + > 64 rune value
			attribute.String("assistant.tier", "T4_DEEP_SEARCH"),
			attribute.String("assistant.route", strings.Repeat("r", 100)),
			attribute.String("assistant.skill_id", "research_guide"),
			attribute.String("assistant.response_mode", "stream"),
			attribute.Int("assistant.evidence_count", 5),
			attribute.Int("assistant.citations_count", 3),
			attribute.String("assistant.fallback_reason", "none"),
			attribute.String("lightrag.mode", "mix"),
			attribute.Int("lightrag.limit", 10),
			attribute.Int("lightrag.results", 4),
			attribute.Int("react.turns", 2),
		),
	)
	rootTraceID := rootSpan.SpanContext().TraceID().String()
	for i := range 59 {
		_, child := tracer.Start(rootCtx, fmt.Sprintf("child-%02d", i))
		child.End()
	}
	rootSpan.End()

	// Simulate late async child span arriving after root already ended
	_, lateChild := tracer.Start(rootCtx, "late.async.child")
	lateChild.End()

	rec, ok := traceRing.Get(rootTraceID)
	if !ok {
		t.Fatalf("expected 60-span trace %s in ring", rootTraceID)
	}
	if rec.SpanCount != DefaultTraceMaxSpans || len(rec.Spans) != DefaultTraceMaxSpans {
		t.Fatalf("expected %d spans (Root + 47 children), got %d", DefaultTraceMaxSpans, rec.SpanCount)
	}
	if rec.TruncatedSpans != 12 {
		t.Fatalf("expected truncatedSpans=12, got %d", rec.TruncatedSpans)
	}
	if rec.Spans[0].ParentSpanID != "" || rec.Spans[0].Name != "POST /api/chat/stream" {
		t.Fatalf("Root span was not preserved in slot 0: %+v", rec.Spans[0])
	}
	if len(rec.Spans[0].Attrs) > DefaultTraceMaxAttrs {
		t.Fatalf("expected <= %d span attrs, got %d", DefaultTraceMaxAttrs, len(rec.Spans[0].Attrs))
	}
	for _, forbidden := range []string{"user.prompt", "raw.body", "game.query"} {
		if _, exists := rec.Spans[0].Attrs[forbidden]; exists {
			t.Fatalf("non-whitelisted span attribute %q leaked", forbidden)
		}
	}
	if utf8.RuneCountInString(rec.Spans[0].Attrs["assistant.route"]) > DefaultTraceAttrRunes {
		t.Fatalf("span attr value exceeded %d runes: %d", DefaultTraceAttrRunes, utf8.RuneCountInString(rec.Spans[0].Attrs["assistant.route"]))
	}
	// Late child must not create an inflight orphan entry
	_, _, inflightAfterLate, _, _ := traceRing.Stats()
	if inflightAfterLate != 0 {
		t.Fatalf("expected 0 inflight traces after late async child, got %d", inflightAfterLate)
	}

	// Mutate deep copy and verify isolation
	rec.Spans[0].Name = "MUTATED"
	rec.Spans[0].Attrs["http.route"] = "MUTATED"
	rec2, _ := traceRing.Get(rootTraceID)
	if rec2.Spans[0].Name == "MUTATED" || rec2.Spans[0].Attrs["http.route"] == "MUTATED" {
		t.Fatal("TraceRingBuffer returned shared reference instead of deep copy")
	}

	// 4a. Orphan span count cap: 140 active orphan spans -> inflight <= 128
	orphanRing := NewTraceRingBuffer(DefaultTraceRingCapacity)
	orphanRing.SetClock(func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return now
	})
	for i := range 140 {
		orphanRing.recordConvertedSpan(fmt.Sprintf("%032x", i+1), false, TraceSpan{SpanID: "child", ParentSpanID: "root", Name: "orphan"})
	}
	_, _, inflightCapCount, _, _ := orphanRing.Stats()
	if inflightCapCount > DefaultTraceInflightCap {
		t.Fatalf("expected inflight <= %d, got %d", DefaultTraceInflightCap, inflightCapCount)
	}

	// 4b. Orphan span TTL expiry (injectable clock): 10 active spans, advance > 5m -> 0
	ttlRing := NewTraceRingBuffer(DefaultTraceRingCapacity)
	ttlRing.SetClock(func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return now
	})
	for i := range 10 {
		ttlRing.recordConvertedSpan(fmt.Sprintf("%032x", i+1000), false, TraceSpan{SpanID: "child", ParentSpanID: "root", Name: "orphan-ttl"})
	}
	_, _, beforeTTL, _, _ := ttlRing.Stats()
	if beforeTTL != 10 {
		t.Fatalf("expected 10 inflight before TTL, got %d", beforeTTL)
	}
	mu.Lock()
	now = now.Add(DefaultTraceInflightTTL + time.Second)
	mu.Unlock()
	ttlRing.SweepExpired()
	_, _, afterTTL, _, _ := ttlRing.Stats()
	if afterTTL != 0 {
		t.Fatalf("expected 0 inflight after 5m TTL expiry, got %d", afterTTL)
	}

	// 5. Global estimated byte cap (adversarial multi-byte CJK load stays strictly <= 1 MiB logs + <= 3 MiB traces <= 4 MiB)
	heavyLogRing := NewLogRingBuffer(DefaultLogRingCapacity)
	cjk := strings.Repeat("字", 400)
	for i := range 350 {
		attrs := make(map[string]string, MaxLogAttrs)
		for k := range MaxLogAttrs {
			attrs[fmt.Sprintf("k%02d", k)] = cjk
		}
		heavyLogRing.Push(LogEntry{Level: "INFO", Message: fmt.Sprintf("heavy-%d-%s", i, cjk), Attrs: attrs})
	}
	_, _, _, heavyLogBytes := heavyLogRing.Stats()
	_, _, _, _, traceBytes := traceRing.Stats()
	if heavyLogBytes > DefaultLogRingMaxBytes || traceBytes > DefaultTraceRingMaxBytes || heavyLogBytes+traceBytes > (4<<20) {
		t.Fatalf("buffer byte cap exceeded: log=%d trace=%d total=%d", heavyLogBytes, traceBytes, heavyLogBytes+traceBytes)
	}

	// 6. Concurrent -race stress on both rings
	var wg sync.WaitGroup
	for g := range 12 {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for j := range 40 {
				logRing.Push(LogEntry{Level: "INFO", Message: fmt.Sprintf("g%d-%d", id, j), RequestID: fmt.Sprintf("r-%d", id)})
				_ = logRing.Query(LogFilter{Limit: 20})
				_, sp := tracer.Start(context.Background(), "GET /api/concurrent", trace.WithAttributes(attribute.String("http.route", "/api/concurrent")))
				sp.End()
				_ = traceRing.List(TraceFilter{Limit: 10})
			}
		}(g)
	}
	wg.Wait()
}

// V2: Outermost redaction (stderr + LogRingBuffer + in-memory OTLP sdklog.Exporter) + raw tracetest.SpanRecorder RecordError & whitelist
func TestOutermostRedactionAndSafeRecordErrorAcrossAllSinks(t *testing.T) {
	// Setup in-memory OTLP log exporter
	otlpLogExp := &memoryOTLPLogExporter{}
	lp := sdklog.NewLoggerProvider(sdklog.WithProcessor(sdklog.NewSimpleProcessor(otlpLogExp)))
	prevLP := global.GetLoggerProvider()
	global.SetLoggerProvider(lp)
	t.Cleanup(func() {
		global.SetLoggerProvider(prevLP)
		_ = lp.Shutdown(context.Background())
	})

	// Setup raw SpanRecorder + TraceRingBuffer on the same TracerProvider
	spanRecorder := tracetest.NewSpanRecorder()
	traceRing := NewTraceRingBuffer(DefaultTraceRingCapacity)
	tp := sdktrace.NewTracerProvider(
		sdktrace.WithSpanProcessor(spanRecorder),
		sdktrace.WithSpanProcessor(NewLocalRingSpanProcessor(traceRing)),
	)
	prevTP := otel.GetTracerProvider()
	otel.SetTracerProvider(tp)
	t.Cleanup(func() {
		otel.SetTracerProvider(prevTP)
		_ = tp.Shutdown(context.Background())
	})

	var stderrBuf bytes.Buffer
	logRing := NewLogRingBuffer(DefaultLogRingCapacity)
	handler := NewObservabilitySlogHandler(slog.NewJSONHandler(&stderrBuf, nil), logRing, true, "xiaolanhe-test")
	logger := slog.New(handler)

	canaries := []string{
		"CANARY_PASS_991",
		"CANARY_BEARER_882",
		"CANARY_PG_SECRET_773",
		"CANARY_REDIS_SECRET_664",
		"CANARY_QUERY_KEY_555",
		"CANARY_USER_PROMPT_446",
		"CANARY_ASSISTANT_ANSWER_337",
		"CANARY_WITH_TOKEN_228",
		"CANARY_VALUER_119",
		"CANARY_ANY_MAP_010",
		"CANARY_SPAN_ERR_SECRET_011",
		"CANARY_SK_KEY_012",
		"CANARY_REDIS_VAL_013",
		"CANARY_QUOTED_PASS_014",
	}

	reqCtx := httpx.WithRequestID(context.Background(), "req-canary-01")
	spanCtx, rootSpan := StartSpan(reqCtx, "POST /api/chat/message",
		attribute.String("http.method", "POST"),
		attribute.String("http.route", "/api/chat/message"),
		attribute.Int("http.status_code", 500),
		attribute.String("http.request_id", "req-canary-01"),
	)
	traceID := TraceIDFromContext(spanCtx)

	// Child span with real codebase allowlisted attributes + RecordError containing secret
	_, childSpan := StartSpan(spanCtx, "assistant.triage",
		attribute.String("assistant.tier", "T2_RESEARCH"),
		attribute.String("assistant.skill_id", "research_guide"),
		attribute.String("lightrag.mode", "mix"),
		attribute.String("react.stop_reason", "complete"),
	)
	RecordError(childSpan, fmt.Errorf("upstream failed: postgres://xlh:CANARY_SPAN_ERR_SECRET_011@pg:5432/xlh timeout"))
	childSpan.End()

	// Log #1: flat attrs + safe diagnostic keys + long error + value-level userless Redis DSN & quoted secret
	longErr := errors.New("dial failed postgres://xlh:CANARY_PG_SECRET_773@db:5432/xlh?api_key=CANARY_QUERY_KEY_555 redis://:CANARY_REDIS_VAL_013@redis:6379/0 " + strings.Repeat("x", 300))
	logger.ErrorContext(spanCtx, `request failed Bearer CANARY_BEARER_882 sk-CANARY_SK_KEY_012 redis://:CANARY_REDIS_VAL_013@redis:6379/0 password="CANARY_QUOTED_PASS_014"`,
		"event", "chat.failed",
		"password", "CANARY_PASS_991",
		"prompt", "CANARY_USER_PROMPT_446",
		"answer", "CANARY_ASSISTANT_ANSWER_337",
		"redis_url", "redis://:CANARY_REDIS_SECRET_664@redis:6379/0",
		"error", longErr,
		"prompt_version", "summary-v1",
		"content_length", 1024,
		"total_tokens", 512,
	)

	// Log #2: logger.With + WithGroup + slog.Group + slog.LogValuer + slog.Any(map)
	groupedLogger := logger.WithGroup("auth").With("token", "CANARY_WITH_TOKEN_228")
	groupedLogger.WarnContext(spanCtx, "grouped warning",
		slog.Group("nested", slog.String("secret", "CANARY_PASS_991")),
		slog.Any("valuer", secretLogValuer{secret: "CANARY_VALUER_119"}),
		slog.Any("meta", map[string]string{"dsn": "postgres://u:CANARY_ANY_MAP_010@h/db"}),
	)

	rootSpan.End()

	// 1. Verify stderr, LogRingBuffer, and in-memory OTLP exporter ALL received records, IDs, [REDACTED], safe keys, and ZERO canaries
	otlpCount, otlpDump := formatOTLPLogRecords(otlpLogExp)
	if otlpCount != 2 {
		t.Fatalf("expected exactly 2 exported OTLP logs, got %d", otlpCount)
	}
	ringSnap := logRing.Query(LogFilter{Limit: 10})
	if len(ringSnap.Items) != 2 {
		t.Fatalf("expected 2 buffered logs, got %d", len(ringSnap.Items))
	}

	var ringDump strings.Builder
	for _, item := range ringSnap.Items {
		if item.RequestID != "req-canary-01" || item.TraceID != traceID || item.SpanID == "" {
			t.Fatalf("missing correlation IDs in buffered log: %+v", item)
		}
		if errVal, ok := item.Attrs["error"]; ok && utf8.RuneCountInString(errVal) > MaxLogErrorRunes {
			t.Fatalf("error attr exceeded %d runes: %d", MaxLogErrorRunes, utf8.RuneCountInString(errVal))
		}
		ringDump.WriteString(item.Message)
		ringDump.WriteByte(' ')
		ringDump.WriteString("request_id=" + item.RequestID + " trace_id=" + item.TraceID + " span_id=" + item.SpanID + " ")
		for k, v := range item.Attrs {
			ringDump.WriteString(k + "=" + v + " ")
		}
	}

	// Verify safe diagnostic keys preserved in ring + stderr
	flatEntry := ringSnap.Items[1] // newest-first -> Log #1 is index 1
	if flatEntry.Attrs["prompt_version"] != "summary-v1" || flatEntry.Attrs["content_length"] != "1024" || flatEntry.Attrs["total_tokens"] != "512" {
		t.Fatalf("safe diagnostic keys were unexpectedly masked or dropped: %+v", flatEntry.Attrs)
	}

	sinks := map[string]string{
		"stderr":   stderrBuf.String(),
		"log_ring": ringDump.String(),
		"otlp":     otlpDump,
	}
	for name, payload := range sinks {
		if !strings.Contains(payload, redactedValue) {
			t.Fatalf("sink %s missing [REDACTED]: %s", name, payload)
		}
		if !strings.Contains(payload, "req-canary-01") || !strings.Contains(payload, traceID) {
			t.Fatalf("sink %s missing request_id/trace_id: %s", name, payload)
		}
		for _, canary := range canaries {
			if strings.Contains(payload, canary) {
				t.Fatalf("sink %s LEAKED canary %q in payload:\n%s", name, canary, payload)
			}
		}
	}

	// 2. Verify raw tracetest.SpanRecorder for RecordError (zero exception events, bounded Status.Description, zero raw err)
	endedSpans := spanRecorder.Ended()
	foundChild := false
	for _, sp := range endedSpans {
		if sp.Name() != "assistant.triage" {
			continue
		}
		foundChild = true
		if len(sp.Events()) != 0 {
			t.Fatalf("RecordError must emit 0 span exception events, got %d", len(sp.Events()))
		}
		if sp.Status().Code != codes.Error || sp.Status().Description != "deadline" {
			t.Fatalf("unexpected span status: code=%v desc=%q", sp.Status().Code, sp.Status().Description)
		}
		if strings.Contains(sp.Status().Description, "CANARY_SPAN_ERR_SECRET_011") {
			t.Fatalf("span status leaked secret")
		}
	}
	if !foundChild {
		t.Fatal("expected assistant.triage span in raw SpanRecorder")
	}

	// 3. Verify TraceRingBuffer preserved real allowlisted assistant/LightRAG/ReAct attrs
	storedTrace, ok := traceRing.Get(traceID)
	if !ok || len(storedTrace.Spans) != 2 {
		t.Fatalf("expected 2-span trace in TraceRingBuffer, ok=%v spans=%d", ok, len(storedTrace.Spans))
	}
	childStored := storedTrace.Spans[1]
	for k, want := range map[string]string{
		"assistant.tier":     "T2_RESEARCH",
		"assistant.skill_id": "research_guide",
		"lightrag.mode":      "mix",
		"react.stop_reason":  "complete",
		"error.class":        "deadline",
	} {
		if childStored.Attrs[k] != want {
			t.Fatalf("expected trace span attr %s=%q, got %q", k, want, childStored.Attrs[k])
		}
	}
}

// V3: telemetry.Setup three modes (noop, local-only zero-network, dual OTLP non-blocking)
func TestSetupThreeModesZeroNetworkAndNonBlocking(t *testing.T) {
	prevTP := otel.GetTracerProvider()
	prevLP := global.GetLoggerProvider()
	t.Cleanup(func() {
		otel.SetTracerProvider(prevTP)
		global.SetLoggerProvider(prevLP)
	})

	var hits atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	// Mode (a): Enabled=false, LocalTraceRing=nil -> noop, 0 HTTP hits
	shutdownA, err := Setup(context.Background(), Config{Enabled: false, OTLPEndpoint: srv.URL})
	if err != nil {
		t.Fatalf("mode(a) Setup err=%v", err)
	}
	ctxA, spanA := StartSpan(context.Background(), "mode.a")
	spanA.End()
	if got := TraceIDFromContext(ctxA); got != "" {
		t.Fatalf("mode(a) expected empty trace ID, got %q", got)
	}
	if err := shutdownA(context.Background()); err != nil {
		t.Fatalf("mode(a) Shutdown err=%v", err)
	}
	if hits.Load() != 0 {
		t.Fatalf("mode(a) made %d external HTTP calls", hits.Load())
	}

	// Mode (b): Enabled=false, LocalTraceRing!=nil -> local traces captured, 0 HTTP hits
	ringB := NewTraceRingBuffer(16)
	shutdownB, err := Setup(context.Background(), Config{Enabled: false, OTLPEndpoint: srv.URL, LocalTraceRing: ringB})
	if err != nil {
		t.Fatalf("mode(b) Setup err=%v", err)
	}
	ctxB, spanB := StartSpan(context.Background(), "GET /api/games", attribute.String("http.route", "/api/games"))
	traceIDB := TraceIDFromContext(ctxB)
	spanB.End()
	if traceIDB == "" {
		t.Fatal("mode(b) expected valid trace ID")
	}
	if _, ok := ringB.Get(traceIDB); !ok {
		t.Fatalf("mode(b) expected trace %s in LocalTraceRing", traceIDB)
	}
	if err := shutdownB(context.Background()); err != nil {
		t.Fatalf("mode(b) Shutdown err=%v", err)
	}
	if hits.Load() != 0 {
		t.Fatalf("mode(b) made %d external HTTP calls", hits.Load())
	}

	// Mode (c): Enabled=true, LocalTraceRing!=nil, deterministic refused localhost port -> <50ms span capture & bounded shutdown
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	closedAddr := ln.Addr().String()
	_ = ln.Close()

	ringC := NewTraceRingBuffer(16)
	shutdownC, err := Setup(context.Background(), Config{
		Enabled:        true,
		OTLPEndpoint:   "http://" + closedAddr,
		ServiceName:    "xiaolanhe-test",
		SampleRatio:    1.0,
		LocalTraceRing: ringC,
	})
	if err != nil {
		t.Fatalf("mode(c) Setup err=%v", err)
	}
	started := time.Now()
	ctxC, spanC := StartSpan(context.Background(), "GET /api/ping", attribute.String("http.route", "/api/ping"))
	traceIDC := TraceIDFromContext(ctxC)
	spanC.End()
	elapsed := time.Since(started)
	if elapsed >= 50*time.Millisecond {
		t.Fatalf("mode(c) StartSpan+End took %v (expected < 50ms)", elapsed)
	}
	if _, ok := ringC.Get(traceIDC); !ok {
		t.Fatalf("mode(c) expected trace %s immediately in LocalTraceRing", traceIDC)
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	shutdownStarted := time.Now()
	_ = shutdownC(shutdownCtx)
	if time.Since(shutdownStarted) > 2*time.Second {
		t.Fatalf("mode(c) Shutdown exceeded bounded timeout")
	}
}
