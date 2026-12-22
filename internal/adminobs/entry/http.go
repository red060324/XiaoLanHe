package entry

import (
	"context"
	"errors"
	"log/slog"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/protocol/consts"

	"github.com/red060324/XiaoLanHe/internal/adminobs/entity"
	"github.com/red060324/XiaoLanHe/internal/adminobs/presenter"
	adminobs "github.com/red060324/XiaoLanHe/internal/adminobs/usecase"
	"github.com/red060324/XiaoLanHe/internal/platform/auth"
	"github.com/red060324/XiaoLanHe/internal/platform/httpauth"
	"github.com/red060324/XiaoLanHe/internal/platform/httpx"
	"github.com/red060324/XiaoLanHe/internal/platform/telemetry"
)

type HTTP struct {
	service *adminobs.Service
	auth    httpauth.Authenticator
}

func NewHTTP(service *adminobs.Service, authenticator httpauth.Authenticator) *HTTP {
	return &HTTP{
		service: service,
		auth:    authenticator,
	}
}

func noStoreMiddleware() app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		c.Header("Cache-Control", "no-store")
		c.Next(telemetry.WithSuppressInfoLogRing(ctx))
	}
}

func (h *HTTP) Register(router *server.Hertz) {
	if h == nil || h.service == nil || h.auth == nil || router == nil {
		return
	}
	// Group-level Cache-Control: no-store runs BEFORE RequireRole so 401/403
	// responses are also strictly non-cacheable.
	admin := router.Group("/api/admin/observability", noStoreMiddleware(), httpauth.RequireRole(h.auth, auth.RoleAdmin))
	admin.GET("/overview", h.overview)
	admin.GET("/logs", h.logs)
	admin.GET("/traces", h.traces)
	admin.GET("/traces/:traceId", h.traceDetail)
}

func (h *HTTP) overview(ctx context.Context, c *app.RequestContext) {
	result, err := h.service.GetOverview(ctx)
	if err != nil {
		h.writeError(ctx, c, "overview", err)
		return
	}
	c.JSON(consts.StatusOK, presenter.PresentOverview(result))
}

func (h *HTTP) logs(ctx context.Context, c *app.RequestContext) {
	filter, err := entity.ParseLogFilter(
		string(c.Query("level")),
		string(c.Query("requestId")),
		string(c.Query("traceId")),
		string(c.Query("event")),
		string(c.Query("limit")),
	)
	if err != nil {
		h.writeError(ctx, c, "logs", err)
		return
	}
	page, err := h.service.ListLogs(ctx, filter)
	if err != nil {
		h.writeError(ctx, c, "logs", err)
		return
	}
	c.JSON(consts.StatusOK, presenter.PresentLogs(page))
}

func (h *HTTP) traces(ctx context.Context, c *app.RequestContext) {
	filter, err := entity.ParseTraceFilter(
		string(c.Query("requestId")),
		string(c.Query("traceId")),
		string(c.Query("route")),
		string(c.Query("status")),
		string(c.Query("limit")),
	)
	if err != nil {
		h.writeError(ctx, c, "traces", err)
		return
	}
	page, err := h.service.ListTraces(ctx, filter)
	if err != nil {
		h.writeError(ctx, c, "traces", err)
		return
	}
	c.JSON(consts.StatusOK, presenter.PresentTraces(page))
}

func (h *HTTP) traceDetail(ctx context.Context, c *app.RequestContext) {
	traceID := c.Param("traceId")
	detail, err := h.service.GetTrace(ctx, traceID)
	if err != nil {
		h.writeError(ctx, c, "trace_detail", err)
		return
	}
	c.JSON(consts.StatusOK, presenter.PresentTraceDetail(detail))
}

func (h *HTTP) writeError(ctx context.Context, c *app.RequestContext, operation string, err error) {
	if httpx.WriteDeadlineError(c, err) {
		slog.WarnContext(ctx, "admin observability request timed out",
			"event", "admin.observability",
			"operation", operation,
			"outcome", "deadline_exceeded",
		)
		return
	}
	if errors.Is(err, context.Canceled) {
		return
	}
	if errors.Is(err, entity.ErrInvalidFilter) {
		slog.WarnContext(ctx, "admin observability invalid filter",
			"event", "admin.observability",
			"operation", operation,
			"outcome", "invalid_request",
		)
		httpx.WriteError(c, consts.StatusBadRequest, "invalid_request", "invalid observability query parameter", nil)
		return
	}
	if errors.Is(err, entity.ErrNotFound) {
		httpx.WriteError(c, consts.StatusNotFound, "not_found", "trace not found in in-memory ring buffer", nil)
		return
	}
	slog.WarnContext(ctx, "admin observability request failed",
		"event", "admin.observability",
		"operation", operation,
		"outcome", "error",
	)
	httpx.WriteError(c, consts.StatusServiceUnavailable, "dependency_unavailable", "observability data is temporarily unavailable", nil)
}
