package entry

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/ut"

	adminops "github.com/red060324/XiaoLanHe/internal/adminops/usecase"
	"github.com/red060324/XiaoLanHe/internal/platform/auth"
	"github.com/red060324/XiaoLanHe/internal/platform/httpauth"
)

type stubAuth struct {
	tokens map[string]auth.Principal
}

func (a stubAuth) Authenticate(_ context.Context, token string) (auth.Principal, error) {
	p, ok := a.tokens[token]
	if !ok {
		return auth.Principal{}, auth.ErrUnauthenticated
	}
	return p, nil
}

type stubStore struct {
	raw adminops.RawOverview
	err error
}

func (s *stubStore) QueryOverview(_ context.Context, _, _ time.Time) (adminops.RawOverview, error) {
	if s.err != nil {
		return adminops.RawOverview{}, s.err
	}
	return s.raw, nil
}

func newTestRouter(store adminops.OverviewStore) *server.Hertz {
	h := server.New()
	authStub := stubAuth{tokens: map[string]auth.Principal{
		"user-token":  {UserID: 10, Username: "alice", Role: auth.RoleUser},
		"admin-token": {UserID: 1, Username: "red", Role: auth.RoleAdmin},
	}}
	svc := adminops.NewService(store).
		WithClock(func() time.Time { return time.Date(2026, 12, 21, 15, 0, 0, 0, adminops.BeijingLocation) }).
		WithCacheTTL(0)
	NewHTTP(svc, authStub).Register(h)
	return h
}

func TestAdminOpsOverviewHTTPContract(t *testing.T) {
	t.Run("guest returns 401 and regular user returns 403", func(t *testing.T) {
		router := newTestRouter(&stubStore{})

		wGuest := ut.PerformRequest(router.Engine, http.MethodGet, "/api/admin/ops/overview?window=7d", nil)
		if wGuest.Code != http.StatusUnauthorized {
			t.Fatalf("guest status = %d, want 401; body=%s", wGuest.Code, wGuest.Body.String())
		}

		wUser := ut.PerformRequest(router.Engine, http.MethodGet, "/api/admin/ops/overview?window=7d", nil,
			ut.Header{Key: "Cookie", Value: httpauth.CookieName + "=user-token"})
		if wUser.Code != http.StatusForbidden {
			t.Fatalf("user status = %d, want 403; body=%s", wUser.Code, wUser.Body.String())
		}
	})

	t.Run("invalid window returns 400", func(t *testing.T) {
		router := newTestRouter(&stubStore{})
		w := ut.PerformRequest(router.Engine, http.MethodGet, "/api/admin/ops/overview?window=90d", nil,
			ut.Header{Key: "Cookie", Value: httpauth.CookieName + "=admin-token"})
		if w.Code != http.StatusBadRequest {
			t.Fatalf("invalid window status = %d, want 400; body=%s", w.Code, w.Body.String())
		}
	})

	t.Run("timeout maps to 504 and dependency error maps to 503", func(t *testing.T) {
		timeoutRouter := newTestRouter(&stubStore{err: context.DeadlineExceeded})
		wTimeout := ut.PerformRequest(timeoutRouter.Engine, http.MethodGet, "/api/admin/ops/overview?window=7d", nil,
			ut.Header{Key: "Cookie", Value: httpauth.CookieName + "=admin-token"})
		if wTimeout.Code != http.StatusGatewayTimeout {
			t.Fatalf("timeout status = %d, want 504; body=%s", wTimeout.Code, wTimeout.Body.String())
		}

		errRouter := newTestRouter(&stubStore{err: errors.New("pg connection reset")})
		wErr := ut.PerformRequest(errRouter.Engine, http.MethodGet, "/api/admin/ops/overview?window=7d", nil,
			ut.Header{Key: "Cookie", Value: httpauth.CookieName + "=admin-token"})
		if wErr.Code != http.StatusServiceUnavailable {
			t.Fatalf("store error status = %d, want 503; body=%s", wErr.Code, wErr.Body.String())
		}
	})

	t.Run("admin receives 200 with Cache-Control no-store and default 7d contract", func(t *testing.T) {
		router := newTestRouter(&stubStore{raw: adminops.RawOverview{
			WindowUniquePostAuthors: 1,
			PublishedPosts:          12,
			PublishedComments:       34,
			Days: []adminops.RawDayCounts{
				{Date: "2026-12-21", NewUsers: 2, PostsCreated: 3, UniquePostAuthors: 1, CommentsCreated: 4, TotalAnswers: 5, TrackedAnswers: 5, DegradedAnswers: 1},
			},
		}})
		w := ut.PerformRequest(router.Engine, http.MethodGet, "/api/admin/ops/overview", nil,
			ut.Header{Key: "Cookie", Value: httpauth.CookieName + "=admin-token"})
		if w.Code != http.StatusOK {
			t.Fatalf("admin status = %d, want 200; body=%s", w.Code, w.Body.String())
		}
		if got := w.Header().Get("Cache-Control"); got != "no-store" {
			t.Fatalf("Cache-Control = %q, want no-store", got)
		}
		var payload struct {
			Window   string `json:"window"`
			Timezone string `json:"timezone"`
			Summary  struct {
				NewUsers          int64 `json:"newUsers"`
				PostsCreated      int64 `json:"postsCreated"`
				UniquePostAuthors int64 `json:"uniquePostAuthors"`
				CommentsCreated   int64 `json:"commentsCreated"`
				Assistant         struct {
					TotalAnswers int64    `json:"totalAnswers"`
					Coverage     string   `json:"coverage"`
					DegradedRate *float64 `json:"degradedRate"`
				} `json:"assistant"`
			} `json:"summary"`
			Stock struct {
				PublishedPosts    int64 `json:"publishedPosts"`
				PublishedComments int64 `json:"publishedComments"`
			} `json:"stock"`
			Days []struct {
				Date string `json:"date"`
			} `json:"days"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &payload); err != nil {
			t.Fatalf("unmarshal response: %v", err)
		}
		if payload.Window != "7d" || payload.Timezone != "Asia/Shanghai" || len(payload.Days) != 7 {
			t.Fatalf("unexpected window payload: %+v", payload)
		}
		if payload.Summary.NewUsers != 2 || payload.Summary.PostsCreated != 3 || payload.Summary.UniquePostAuthors != 1 || payload.Summary.CommentsCreated != 4 {
			t.Fatalf("unexpected summary: %+v", payload.Summary)
		}
		if payload.Stock.PublishedPosts != 12 || payload.Stock.PublishedComments != 34 {
			t.Fatalf("unexpected stock: %+v", payload.Stock)
		}
		if payload.Summary.Assistant.Coverage != "complete" || payload.Summary.Assistant.DegradedRate == nil || *payload.Summary.Assistant.DegradedRate != 0.2 {
			t.Fatalf("unexpected assistant summary: %+v", payload.Summary.Assistant)
		}
	})
}
