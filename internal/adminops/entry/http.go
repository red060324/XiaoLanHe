package entry

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/protocol/consts"

	"github.com/red060324/XiaoLanHe/internal/adminops/entity"
	"github.com/red060324/XiaoLanHe/internal/adminops/presenter"
	adminops "github.com/red060324/XiaoLanHe/internal/adminops/usecase"
	"github.com/red060324/XiaoLanHe/internal/platform/auth"
	"github.com/red060324/XiaoLanHe/internal/platform/httpauth"
	"github.com/red060324/XiaoLanHe/internal/platform/httpx"
)

type HTTP struct {
	service *adminops.Service
	auth    httpauth.Authenticator
}

func NewHTTP(service *adminops.Service, authenticator httpauth.Authenticator) *HTTP {
	return &HTTP{
		service: service,
		auth:    authenticator,
	}
}

func (h *HTTP) Register(router *server.Hertz) {
	if h == nil || h.service == nil || h.auth == nil || router == nil {
		return
	}
	admin := router.Group("/api/admin/ops", httpauth.RequireRole(h.auth, auth.RoleAdmin))
	admin.GET("/overview", h.overview)
}

func (h *HTTP) overview(ctx context.Context, c *app.RequestContext) {
	started := time.Now()
	c.Header("Cache-Control", "no-store")

	window, err := entity.ParseWindow(string(c.Query("window")))
	if err != nil {
		slog.WarnContext(ctx, "admin ops overview rejected",
			"event", "admin.ops.overview",
			"request_id", httpx.RequestID(c),
			"outcome", "invalid_request",
			"latency_ms", time.Since(started).Milliseconds(),
		)
		httpx.WriteError(c, consts.StatusBadRequest, "invalid_request", "window must be today, 7d, or 30d", nil)
		return
	}

	overview, cacheHit, err := h.service.GetOverview(ctx, window)
	if err != nil {
		outcome := "error"
		if errors.Is(err, context.DeadlineExceeded) {
			outcome = "deadline_exceeded"
		} else if errors.Is(err, context.Canceled) {
			outcome = "cancelled"
		}
		slog.WarnContext(ctx, "admin ops overview failed",
			"event", "admin.ops.overview",
			"request_id", httpx.RequestID(c),
			"window", string(window),
			"cache_hit", cacheHit,
			"outcome", outcome,
			"latency_ms", time.Since(started).Milliseconds(),
		)
		if httpx.WriteDeadlineError(c, err) {
			return
		}
		if errors.Is(err, entity.ErrInvalidWindow) {
			httpx.WriteError(c, consts.StatusBadRequest, "invalid_request", "window must be today, 7d, or 30d", nil)
			return
		}
		httpx.WriteError(c, consts.StatusServiceUnavailable, "dependency_unavailable", "admin ops overview is temporarily unavailable", nil)
		return
	}

	slog.InfoContext(ctx, "admin ops overview served",
		"event", "admin.ops.overview",
		"request_id", httpx.RequestID(c),
		"window", string(window),
		"cache_hit", cacheHit,
		"outcome", "ok",
		"latency_ms", time.Since(started).Milliseconds(),
	)
	c.JSON(consts.StatusOK, presenter.PresentOverview(overview))
}
