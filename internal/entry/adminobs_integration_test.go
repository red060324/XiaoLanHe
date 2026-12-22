package entry

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/cloudwego/hertz/pkg/common/ut"
	"github.com/cloudwego/hertz/pkg/protocol/consts"

	adminobsentry "github.com/red060324/XiaoLanHe/internal/adminobs/entry"
	adminobsruntime "github.com/red060324/XiaoLanHe/internal/adminobs/repository/runtime"
	adminobs "github.com/red060324/XiaoLanHe/internal/adminobs/usecase"
	"github.com/red060324/XiaoLanHe/internal/platform/auth"
	platformmetrics "github.com/red060324/XiaoLanHe/internal/platform/metrics"
	"github.com/red060324/XiaoLanHe/internal/platform/telemetry"
	"github.com/red060324/XiaoLanHe/internal/usecase"
	"go.opentelemetry.io/otel"
)

type roleAuthStub struct{}

func (roleAuthStub) Authenticate(_ context.Context, token string) (auth.Principal, error) {
	switch token {
	case "admin-session":
		return auth.Principal{UserID: 1, Role: auth.RoleAdmin}, nil
	case "user-session":
		return auth.Principal{UserID: 2, Role: auth.RoleUser}, nil
	default:
		return auth.Principal{}, errors.New("unauthenticated")
	}
}

// V7: Full Hertz integration with real tracingMiddleware, NewObservabilitySlogHandler, canary XLH_METRICS_TOKEN, positive controls, and shared /readyz named probes
func TestAdminObsFullHertzMiddlewareSelfExclusionAndReadyz(t *testing.T) {
	prevTP := otel.GetTracerProvider()
	prevLog := slog.Default()
	t.Cleanup(func() {
		otel.SetTracerProvider(prevTP)
		slog.SetDefault(prevLog)
	})

	logRing := telemetry.NewLogRingBuffer(telemetry.DefaultLogRingCapacity)
	traceRing := telemetry.NewTraceRingBuffer(telemetry.DefaultTraceRingCapacity)
	shutdown, err := telemetry.Setup(context.Background(), telemetry.Config{
		Enabled:        false,
		ServiceName:    "test-adminobs-v7",
		LocalTraceRing: traceRing,
	})
	if err != nil {
		t.Fatalf("telemetry.Setup err=%v", err)
	}
	t.Cleanup(func() { _ = shutdown(context.Background()) })

	var stderrBuf bytes.Buffer
	slog.SetDefault(slog.New(telemetry.NewObservabilitySlogHandler(slog.NewJSONHandler(&stderrBuf, nil), logRing, false, "test-adminobs-v7")))

	var failDependency atomic.Bool
	namedProbes := []adminobs.NamedProbe{
		{Name: "postgres", Check: func(context.Context) error { return nil }},
		{Name: "redis", Check: func(context.Context) error {
			if failDependency.Load() {
				return errors.New("redis down")
			}
			return nil
		}},
		{Name: "lightrag", Check: func(context.Context) error { return nil }},
	}

	srv := NewHTTP(":0", usecase.NewChat(&httpStore{}, &httpAssistant{}))
	const canaryMetricsToken = "CANARY_METRICS_TOKEN_0123456789abcdef0123456789"
	srv.RegisterMetrics(canaryMetricsToken, platformmetrics.Default())
	checks := make([]func(context.Context) error, 0, len(namedProbes))
	for _, p := range namedProbes {
		checks = append(checks, p.Check)
	}
	srv.RegisterReadinessChecks(checks...)

	obsSvc := adminobs.NewService(
		adminobsruntime.NewMetricsAdapter(platformmetrics.Default()),
		nil,
		adminobsruntime.NewLogRingAdapter(logRing),
		adminobsruntime.NewTraceRingAdapter(traceRing),
		namedProbes,
		adminobs.Config{OTelExportEnabled: false},
	)
	adminobsentry.NewHTTP(obsSvc, roleAuthStub{}).Register(srv.Router())

	// Positive control #1: real business /api/system/ping DOES enter TraceRingBuffer
	pingResp := ut.PerformRequest(srv.Router().Engine, http.MethodGet, "/api/system/ping", nil)
	if pingResp.Code != consts.StatusOK {
		t.Fatalf("ping expected 200, got %d", pingResp.Code)
	}
	pingTraceID := pingResp.Header().Get("X-Trace-Id")
	if len(pingTraceID) != 32 {
		t.Fatalf("expected 32-hex X-Trace-Id on /api/system/ping, got %q", pingTraceID)
	}
	if _, ok := traceRing.Get(pingTraceID); !ok {
		t.Fatalf("positive control failed: /api/system/ping trace %s missing from TraceRingBuffer", pingTraceID)
	}
	beforeTraces := traceRing.List(telemetry.TraceFilter{Limit: 100}).TotalBuffered
	beforeLogs := logRing.Query(telemetry.LogFilter{Limit: 300}).TotalBuffered

	// Routine 200 /api/admin/observability/* reads must add 0 traces and 0 INFO logs, and never leak canaryMetricsToken
	adminCookie := ut.Header{Key: "Cookie", Value: "xlh_session=admin-session"}
	for _, path := range []string{
		"/api/admin/observability/overview",
		"/api/admin/observability/logs",
		"/api/admin/observability/traces",
		"/api/admin/observability/traces/" + pingTraceID,
	} {
		resp := ut.PerformRequest(srv.Router().Engine, http.MethodGet, path, nil, adminCookie)
		if resp.Code != consts.StatusOK {
			t.Fatalf("%s expected 200, got %d: %s", path, resp.Code, resp.Body.String())
		}
		if resp.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s missing Cache-Control: no-store", path)
		}
		if strings.Contains(resp.Body.String(), canaryMetricsToken) {
			t.Fatalf("%s leaked XLH_METRICS_TOKEN canary!", path)
		}
	}
	afterTraces := traceRing.List(telemetry.TraceFilter{Limit: 100}).TotalBuffered
	afterLogs := logRing.Query(telemetry.LogFilter{Limit: 300}).TotalBuffered
	if afterTraces != beforeTraces {
		t.Fatalf("routine 200 observability reads polluted TraceRingBuffer: before=%d after=%d", beforeTraces, afterTraces)
	}
	if afterLogs != beforeLogs {
		t.Fatalf("routine 200 observability reads polluted LogRingBuffer with INFO noise: before=%d after=%d", beforeLogs, afterLogs)
	}

	// Positive control #2: invalid filter triggers 400 + WARN log which DOES enter LogRingBuffer
	badResp := ut.PerformRequest(srv.Router().Engine, http.MethodGet, "/api/admin/observability/logs?level=invalid", nil, adminCookie)
	if badResp.Code != consts.StatusBadRequest {
		t.Fatalf("expected 400 on invalid level, got %d", badResp.Code)
	}
	warnSnap := logRing.Query(telemetry.LogFilter{Level: "warn", Event: "admin.observability", Limit: 10})
	if len(warnSnap.Items) == 0 {
		t.Fatal("positive control failed: admin.observability WARN log did not enter LogRingBuffer")
	}

	// Shared named probes keep /readyz contract intact (200 all-ok, 503 on single probe failure)
	readyOK := ut.PerformRequest(srv.Router().Engine, http.MethodGet, "/readyz", nil)
	if readyOK.Code != consts.StatusOK {
		t.Fatalf("/readyz expected 200 when all named probes healthy, got %d", readyOK.Code)
	}
	failDependency.Store(true)
	readyFail := ut.PerformRequest(srv.Router().Engine, http.MethodGet, "/readyz", nil)
	if readyFail.Code != consts.StatusServiceUnavailable {
		t.Fatalf("/readyz expected 503 when 1 named probe fails, got %d", readyFail.Code)
	}

	// Verify trace detail JSON contains expected root span
	detailResp := ut.PerformRequest(srv.Router().Engine, http.MethodGet, "/api/admin/observability/traces/"+pingTraceID, nil, adminCookie)
	var detail struct {
		TraceID string `json:"traceId"`
		Route   string `json:"route"`
		Spans   []any  `json:"spans"`
	}
	if err := json.Unmarshal(detailResp.Body.Bytes(), &detail); err != nil {
		t.Fatalf("decode trace detail: %v", err)
	}
	if detail.TraceID != pingTraceID || detail.Route != "/api/system/ping" || len(detail.Spans) != 1 {
		t.Fatalf("unexpected trace detail payload: %+v", detail)
	}
}
