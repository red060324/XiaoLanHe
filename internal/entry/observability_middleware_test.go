package entry

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/common/ut"
	"github.com/cloudwego/hertz/pkg/protocol/consts"

	platformmetrics "github.com/red060324/XiaoLanHe/internal/platform/metrics"
	"github.com/red060324/XiaoLanHe/internal/platform/telemetry"
	"github.com/red060324/XiaoLanHe/internal/usecase"
	"go.opentelemetry.io/otel"
)

func TestHTTPFeedbackNormalizesReasonInLog(t *testing.T) {
	store := &httpStore{}
	chat := usecase.NewChat(store, &httpAssistant{})
	srv := NewHTTP(":0", chat)

	var logBuf bytes.Buffer
	logRing := telemetry.NewLogRingBuffer(50)
	prev := slog.Default()
	slog.SetDefault(slog.New(telemetry.NewObservabilitySlogHandler(slog.NewJSONHandler(&logBuf, nil), logRing, false, "test")))
	t.Cleanup(func() { slog.SetDefault(prev) })

	const canary = "CANARY_MALICIOUS_FEEDBACK_REASON_999"
	body := `{"sessionId":"s1","messageId":"m1","rating":"down","reason":"` + canary + `"}`
	resp := ut.PerformRequest(srv.Router().Engine, http.MethodPost, "/api/chat/feedback", &ut.Body{Body: strings.NewReader(body), Len: len(body)},
		ut.Header{Key: "Content-Type", Value: "application/json"},
	)
	if resp.Code != consts.StatusOK {
		t.Fatalf("expected 200, got %d: %s", resp.Code, resp.Body.String())
	}
	if strings.Contains(logBuf.String(), canary) {
		t.Fatalf("feedback log leaked raw body.Reason canary: %s", logBuf.String())
	}
	if !strings.Contains(logBuf.String(), `"reason":"other"`) {
		t.Fatalf("expected normalized reason=other in log, got %s", logBuf.String())
	}
	snap := logRing.Query(telemetry.LogFilter{Event: "assistant.feedback", Limit: 5})
	if len(snap.Items) == 0 || snap.Items[0].Attrs["reason"] != "other" {
		t.Fatalf("expected normalized reason=other in LogRingBuffer, got %+v", snap.Items)
	}
}

func TestHTTPRouteNormalizationTracingExclusionAndMetricsAuth(t *testing.T) {
	prevTP := otel.GetTracerProvider()
	t.Cleanup(func() { otel.SetTracerProvider(prevTP) })

	traceRing := telemetry.NewTraceRingBuffer(100)
	shutdown, err := telemetry.Setup(context.Background(), telemetry.Config{
		Enabled:        false,
		ServiceName:    "test-entry",
		LocalTraceRing: traceRing,
	})
	if err != nil {
		t.Fatalf("telemetry.Setup err=%v", err)
	}
	t.Cleanup(func() { _ = shutdown(context.Background()) })

	// Build Hertz server WITH StaticFS (production-like)
	distDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(distDir, "index.html"), []byte("<html>ok</html>"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(distDir, "assets"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(distDir, "assets", "app.js"), []byte("console.log(1)"), 0o600); err != nil {
		t.Fatal(err)
	}

	srv := NewHTTP(":0", usecase.NewChat(&httpStore{}, &httpAssistant{}))
	const metricsToken = "0123456789abcdef0123456789abcdef"
	srv.RegisterMetrics(metricsToken, platformmetrics.Default())
	srv.RegisterReadiness(func(context.Context) error { return nil })
	srv.Router().GET("/api/games/:slug", func(_ context.Context, c *app.RequestContext) {
		c.JSON(consts.StatusOK, map[string]string{"ok": "true"})
	})
	srv.Router().GET("/api/admin/observability/overview", func(_ context.Context, c *app.RequestContext) {
		c.JSON(consts.StatusOK, map[string]string{"ok": "true"})
	})
	registerWeb(srv.Router(), distDir)

	const secretSlug = "CANARY_ROUTE_SECRET_XYZ"
	// 1. Dynamic registered route -> /api/games/:slug
	r1 := ut.PerformRequest(srv.Router().Engine, http.MethodGet, "/api/games/"+secretSlug, nil)
	if r1.Code != consts.StatusOK {
		t.Fatalf("expected 200 for /api/games/:slug, got %d", r1.Code)
	}
	if tid := r1.Header().Get("X-Trace-Id"); len(tid) != 32 {
		t.Fatalf("expected 32-hex X-Trace-Id on /api/games/:slug, got %q", tid)
	}
	// 2. Unmatched /api/* -> /api/*unmatched
	r2 := ut.PerformRequest(srv.Router().Engine, http.MethodGet, "/api/nonexistent/"+secretSlug, nil)
	if r2.Code != consts.StatusNotFound {
		t.Fatalf("expected 404 for unmatched /api, got %d", r2.Code)
	}
	// 3. Excluded paths must NOT enter TraceRingBuffer
	_ = ut.PerformRequest(srv.Router().Engine, http.MethodGet, "/healthz", nil)
	_ = ut.PerformRequest(srv.Router().Engine, http.MethodGet, "/readyz", nil)
	_ = ut.PerformRequest(srv.Router().Engine, http.MethodGet, "/api/admin/observability/overview", nil)
	_ = ut.PerformRequest(srv.Router().Engine, http.MethodGet, "/admin/observability", nil)
	_ = ut.PerformRequest(srv.Router().Engine, http.MethodGet, "/assets/app.js", nil)

	// 4. GET /metrics Bearer auth retention: 401 without/wrong token, 200 no-store with valid token
	mUnauth := ut.PerformRequest(srv.Router().Engine, http.MethodGet, "/metrics", nil)
	if mUnauth.Code != consts.StatusUnauthorized {
		t.Fatalf("expected 401 on unauthenticated /metrics, got %d", mUnauth.Code)
	}
	mWrong := ut.PerformRequest(srv.Router().Engine, http.MethodGet, "/metrics", nil, ut.Header{Key: "Authorization", Value: "Bearer wrong"})
	if mWrong.Code != consts.StatusUnauthorized {
		t.Fatalf("expected 401 on wrong /metrics token, got %d", mWrong.Code)
	}
	mOK := ut.PerformRequest(srv.Router().Engine, http.MethodGet, "/metrics", nil, ut.Header{Key: "Authorization", Value: "Bearer " + metricsToken})
	if mOK.Code != consts.StatusOK || mOK.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("expected 200 no-store on valid /metrics, got %d cc=%q", mOK.Code, mOK.Header().Get("Cache-Control"))
	}
	metricsText := mOK.Body.String()
	for _, want := range []string{
		`xiaolanhe_http_requests_total{method="GET",route="/api/games/:slug",status_class="2xx"}`,
		`xiaolanhe_http_requests_total{method="GET",route="/api/*unmatched",status_class="4xx"}`,
		`xiaolanhe_http_requests_total{method="GET",route="/static",status_class="2xx"}`,
	} {
		if !strings.Contains(metricsText, want) {
			t.Fatalf("metrics output missing %q", want)
		}
	}
	if strings.Contains(metricsText, secretSlug) {
		t.Fatalf("metrics output leaked dynamic secret slug %q", secretSlug)
	}

	// Verify TraceRingBuffer has ONLY the 2 business /api/* traces (NOT /healthz, /readyz, /metrics, /api/admin/observability/*, /static)
	tSnap := traceRing.List(telemetry.TraceFilter{Limit: 50})
	if tSnap.TotalBuffered != 2 {
		t.Fatalf("expected exactly 2 traces (games + api unmatched), got %d: %+v", tSnap.TotalBuffered, tSnap.Items)
	}
	for _, tr := range tSnap.Items {
		if strings.Contains(tr.RootName, secretSlug) || strings.Contains(tr.Route, secretSlug) {
			t.Fatalf("trace leaked raw dynamic path: %+v", tr)
		}
		if tr.Route != "/api/games/:slug" && tr.Route != "/api/*unmatched" {
			t.Fatalf("unexpected trace route in ring: %+v", tr)
		}
	}

	// 5. Non-StaticFS environment -> unmatched non-API route maps to "/unmatched"
	bare := newHTTPWithServices(newHertzServer(":0"), usecase.NewChat(&httpStore{}, &httpAssistant{}), nil, nil)
	_ = ut.PerformRequest(bare.Router().Engine, http.MethodPost, "/non-existent-no-static", nil)
	bareMetrics := string(platformmetrics.Default().Prometheus())
	if !strings.Contains(bareMetrics, `xiaolanhe_http_requests_total{method="POST",route="/unmatched",status_class="4xx"}`) {
		t.Fatalf("expected /unmatched route in non-StaticFS metrics")
	}
}
