package entry

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/ut"
	"github.com/cloudwego/hertz/pkg/protocol/consts"

	"github.com/red060324/XiaoLanHe/internal/adminobs/entity"
	adminobs "github.com/red060324/XiaoLanHe/internal/adminobs/usecase"
	"github.com/red060324/XiaoLanHe/internal/platform/auth"
)

type stubAuth struct {
	principals map[string]auth.Principal
}

func (s stubAuth) Authenticate(_ context.Context, token string) (auth.Principal, error) {
	if p, ok := s.principals[token]; ok {
		return p, nil
	}
	return auth.Principal{}, auth.ErrUnauthenticated
}

type stubMetrics struct{}

func (stubMetrics) Snapshot() entity.MetricsSnapshot { return entity.MetricsSnapshot{} }

type stubLogs struct{}

func (stubLogs) QueryLogs(entity.LogFilter) entity.LogPage { return entity.LogPage{Capacity: 300} }
func (stubLogs) LogStats() (int, int, uint64, int)         { return 0, 300, 0, 0 }

type stubTraces struct{}

func (stubTraces) ListTraces(entity.TraceFilter) entity.TracePage {
	return entity.TracePage{Capacity: 100}
}
func (stubTraces) GetTrace(string) (entity.TraceDetail, bool) { return entity.TraceDetail{}, false }
func (stubTraces) TraceStats() (int, int, int, uint64, int)   { return 0, 100, 0, 0, 0 }

func TestAdminObsHTTPAuthValidationAndNoStore(t *testing.T) {
	h := server.New()
	svc := adminobs.NewService(stubMetrics{}, nil, stubLogs{}, stubTraces{}, []adminobs.NamedProbe{
		{Name: "postgres", Check: func(context.Context) error { return nil }},
	}, adminobs.Config{})
	authenticator := stubAuth{principals: map[string]auth.Principal{
		"user-tok":  {UserID: 1, Role: auth.RoleUser},
		"admin-tok": {UserID: 2, Role: auth.RoleAdmin},
	}}
	NewHTTP(svc, authenticator).Register(h)

	// Guest -> 401 + Cache-Control: no-store
	rGuest := ut.PerformRequest(h.Engine, http.MethodGet, "/api/admin/observability/overview", nil)
	if rGuest.Code != consts.StatusUnauthorized || rGuest.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("guest expected 401 no-store, got %d cc=%q", rGuest.Code, rGuest.Header().Get("Cache-Control"))
	}

	// Non-admin -> 403 + Cache-Control: no-store
	rUser := ut.PerformRequest(h.Engine, http.MethodGet, "/api/admin/observability/overview", nil,
		ut.Header{Key: "Cookie", Value: "xlh_session=user-tok"},
	)
	if rUser.Code != consts.StatusForbidden || rUser.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("user expected 403 no-store, got %d cc=%q", rUser.Code, rUser.Header().Get("Cache-Control"))
	}

	// Admin valid -> 200 + Cache-Control: no-store
	rAdmin := ut.PerformRequest(h.Engine, http.MethodGet, "/api/admin/observability/overview", nil,
		ut.Header{Key: "Cookie", Value: "xlh_session=admin-tok"},
	)
	if rAdmin.Code != consts.StatusOK || rAdmin.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("admin expected 200 no-store, got %d cc=%q body=%s", rAdmin.Code, rAdmin.Header().Get("Cache-Control"), rAdmin.Body.String())
	}

	// Invalid filter -> 400 + no-store
	rBad := ut.PerformRequest(h.Engine, http.MethodGet, "/api/admin/observability/logs?level=bogus", nil,
		ut.Header{Key: "Cookie", Value: "xlh_session=admin-tok"},
	)
	if rBad.Code != consts.StatusBadRequest || rBad.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("invalid filter expected 400 no-store, got %d cc=%q", rBad.Code, rBad.Header().Get("Cache-Control"))
	}

	// Missing trace -> 404 + no-store
	rMiss := ut.PerformRequest(h.Engine, http.MethodGet, "/api/admin/observability/traces/00000000000000000000000000000001", nil,
		ut.Header{Key: "Cookie", Value: "xlh_session=admin-tok"},
	)
	if rMiss.Code != consts.StatusNotFound || rMiss.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("missing trace expected 404 no-store, got %d cc=%q", rMiss.Code, rMiss.Header().Get("Cache-Control"))
	}
	if !strings.Contains(rMiss.Body.String(), `"not_found"`) {
		t.Fatalf("expected not_found error code, got %s", rMiss.Body.String())
	}
}
