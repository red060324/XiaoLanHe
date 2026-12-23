package entry

import (
	"context"
	"errors"
	"log/slog"
	"net/url"
	"strings"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/protocol/consts"

	"github.com/red060324/XiaoLanHe/internal/admineval/entity"
	"github.com/red060324/XiaoLanHe/internal/admineval/presenter"
	admineval "github.com/red060324/XiaoLanHe/internal/admineval/usecase"
	"github.com/red060324/XiaoLanHe/internal/platform/auth"
	"github.com/red060324/XiaoLanHe/internal/platform/httpauth"
	"github.com/red060324/XiaoLanHe/internal/platform/httpx"
	"github.com/red060324/XiaoLanHe/internal/platform/telemetry"
)

const maxEvalBodyBytes = 64 << 10 // 64 KiB cap for admin eval JSON payloads

type HTTP struct {
	service *admineval.Service
	auth    httpauth.Authenticator
	origin  string
}

func NewHTTP(service *admineval.Service, authenticator httpauth.Authenticator, publicOrigin string) *HTTP {
	return &HTTP{
		service: service,
		auth:    authenticator,
		origin:  strings.TrimRight(strings.TrimSpace(publicOrigin), "/"),
	}
}

func noStoreMiddleware() app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		c.Header("Cache-Control", "no-store")
		c.Next(telemetry.WithSuppressInfoLogRing(ctx))
	}
}

// requireStrictOrigin enforces explicit same-origin CSRF protection for all
// /api/admin/eval write and execution triggers. It runs AFTER RequireRole so
// anonymous callers receive 401 and non-admin users receive 403 before Origin
// validation, while authenticated admins missing or sending a mismatched Origin
// receive 403 with zero handler side effects. Global httpauth.RequireOrigin is
// intentionally left untouched.
func requireStrictOrigin(allowedOrigin string) app.HandlerFunc {
	allowedOrigin = strings.TrimRight(strings.TrimSpace(allowedOrigin), "/")
	return func(ctx context.Context, c *app.RequestContext) {
		origin := strings.TrimRight(strings.TrimSpace(string(c.Request.Header.Peek("Origin"))), "/")
		if origin == "" {
			httpx.WriteError(c, consts.StatusForbidden, "forbidden", "origin header is required", nil)
			c.Abort()
			return
		}
		parsed, err := url.Parse(origin)
		validScheme := err == nil && parsed != nil &&
			(parsed.Scheme == "http" || parsed.Scheme == "https") &&
			parsed.Host != "" &&
			parsed.User == nil &&
			parsed.Path == "" &&
			parsed.RawQuery == "" &&
			parsed.Fragment == ""
		sameHost := validScheme && strings.EqualFold(parsed.Host, string(c.Host()))
		allowedMatch := allowedOrigin != "" && strings.EqualFold(origin, allowedOrigin)
		if !validScheme || (!allowedMatch && !sameHost) {
			httpx.WriteError(c, consts.StatusForbidden, "forbidden", "origin is not allowed", nil)
			c.Abort()
			return
		}
		c.Next(ctx)
	}
}

func (h *HTTP) Register(router *server.Hertz) {
	if h == nil || h.service == nil || h.auth == nil || router == nil {
		return
	}
	// Group-level Cache-Control: no-store runs BEFORE auth so 400/401/403/404/409/5xx
	// are all strictly non-cacheable.
	base := router.Group("/api/admin/eval", noStoreMiddleware())

	read := base.Group("", httpauth.RequireRole(h.auth, auth.RoleAdmin))
	read.GET("/badcases", h.listBadcases)
	read.GET("/cases", h.listCases)
	read.GET("/runs", h.listRuns)
	read.GET("/runs/:runId", h.getRun)
	read.GET("/compare", h.compareRuns)

	write := base.Group("", httpauth.RequireRole(h.auth, auth.RoleAdmin), requireStrictOrigin(h.origin))
	write.POST("/cases", h.createCase)
	write.PUT("/cases/:caseId", h.updateCase)
	write.DELETE("/cases/:caseId", h.deleteCase)
	write.POST("/badcases/promote", h.promoteBadcase)
	write.POST("/runs/offline", h.runOffline)
	write.POST("/runs/live", h.runLive)
}

func (h *HTTP) listBadcases(ctx context.Context, c *app.RequestContext) {
	window, err := entity.ParseWindow(string(c.Query("window")))
	if err != nil {
		h.writeError(ctx, c, "badcases", err)
		return
	}
	kind, err := entity.ParseBadcaseKind(string(c.Query("kind")))
	if err != nil {
		h.writeError(ctx, c, "badcases", err)
		return
	}
	limit, err := entity.ParseLimit(string(c.Query("limit")), entity.DefaultBadcaseLimit, entity.MaxBadcaseLimit)
	if err != nil {
		h.writeError(ctx, c, "badcases", err)
		return
	}
	res, err := h.service.QueryBadcases(ctx, entity.BadcaseFilter{
		Window: window,
		Kind:   kind,
		Reason: strings.TrimSpace(string(c.Query("reason"))),
		Limit:  limit,
	})
	if err != nil {
		h.writeError(ctx, c, "badcases", err)
		return
	}
	c.JSON(consts.StatusOK, presenter.PresentBadcases(res))
}

func (h *HTTP) promoteBadcase(ctx context.Context, c *app.RequestContext) {
	var req presenter.PromoteBadcaseRequest
	if httpx.DecodeJSON(c.Request.Body(), maxEvalBodyBytes, &req) != nil {
		h.writeError(ctx, c, "promote_badcase", entity.ErrInvalidInput)
		return
	}
	principal, _ := httpauth.Principal(c)
	item, alreadyExists, err := h.service.PromoteBadcase(ctx, principal.UserID, req.ToUsecase())
	if err != nil {
		h.writeError(ctx, c, "promote_badcase", err)
		return
	}
	status := consts.StatusCreated
	if alreadyExists {
		status = consts.StatusOK
	}
	c.JSON(status, presenter.PresentPromoteResult(item, alreadyExists))
}

func (h *HTTP) listCases(ctx context.Context, c *app.RequestContext) {
	rawType := strings.ToLower(strings.TrimSpace(string(c.Query("caseType"))))
	caseType := entity.CaseType(rawType)
	if rawType != "" && !caseType.Valid() {
		h.writeError(ctx, c, "list_cases", entity.ErrInvalidInput)
		return
	}
	limit, err := entity.ParseLimit(string(c.Query("limit")), entity.DefaultCaseListLimit, entity.MaxCaseListLimit)
	if err != nil {
		h.writeError(ctx, c, "list_cases", err)
		return
	}
	items, err := h.service.ListCases(ctx, caseType, limit)
	if err != nil {
		h.writeError(ctx, c, "list_cases", err)
		return
	}
	c.JSON(consts.StatusOK, presenter.PresentCases(items))
}

func (h *HTTP) createCase(ctx context.Context, c *app.RequestContext) {
	var req presenter.CaseUpsertRequest
	if httpx.DecodeJSON(c.Request.Body(), maxEvalBodyBytes, &req) != nil {
		h.writeError(ctx, c, "create_case", entity.ErrInvalidInput)
		return
	}
	principal, _ := httpauth.Principal(c)
	item, err := h.service.CreateCase(ctx, principal.UserID, req.ToEntity())
	if err != nil {
		h.writeError(ctx, c, "create_case", err)
		return
	}
	c.JSON(consts.StatusCreated, presenter.PresentCase(item))
}

func (h *HTTP) updateCase(ctx context.Context, c *app.RequestContext) {
	id, err := presenter.ParsePositiveInt64(c.Param("caseId"))
	if err != nil {
		h.writeError(ctx, c, "update_case", err)
		return
	}
	var req presenter.CaseUpsertRequest
	if httpx.DecodeJSON(c.Request.Body(), maxEvalBodyBytes, &req) != nil {
		h.writeError(ctx, c, "update_case", entity.ErrInvalidInput)
		return
	}
	item, err := h.service.UpdateCase(ctx, id, req.ToEntity())
	if err != nil {
		h.writeError(ctx, c, "update_case", err)
		return
	}
	c.JSON(consts.StatusOK, presenter.PresentCase(item))
}

func (h *HTTP) deleteCase(ctx context.Context, c *app.RequestContext) {
	id, err := presenter.ParsePositiveInt64(c.Param("caseId"))
	if err != nil {
		h.writeError(ctx, c, "delete_case", err)
		return
	}
	if err := h.service.DeleteCase(ctx, id); err != nil {
		h.writeError(ctx, c, "delete_case", err)
		return
	}
	c.Status(consts.StatusNoContent)
}

func (h *HTTP) runOffline(ctx context.Context, c *app.RequestContext) {
	var req presenter.RunOfflineRequest
	if len(strings.TrimSpace(string(c.Request.Body()))) > 0 {
		if httpx.DecodeJSON(c.Request.Body(), maxEvalBodyBytes, &req) != nil {
			h.writeError(ctx, c, "run_offline", entity.ErrInvalidInput)
			return
		}
	}
	principal, _ := httpauth.Principal(c)
	run, err := h.service.RunOfflineSuite(ctx, principal.UserID, req.Label)
	if err != nil {
		h.writeError(ctx, c, "run_offline", err)
		return
	}
	c.JSON(consts.StatusOK, presenter.PresentRun(run))
}

func (h *HTTP) runLive(ctx context.Context, c *app.RequestContext) {
	var req presenter.RunLiveRequest
	if httpx.DecodeJSON(c.Request.Body(), maxEvalBodyBytes, &req) != nil {
		h.writeError(ctx, c, "run_live", entity.ErrInvalidInput)
		return
	}
	principal, _ := httpauth.Principal(c)
	run, err := h.service.RunLive(ctx, principal.UserID, req.ToUsecase())
	if err != nil {
		h.writeError(ctx, c, "run_live", err)
		return
	}
	c.JSON(consts.StatusOK, presenter.PresentRun(run))
}

func (h *HTTP) listRuns(ctx context.Context, c *app.RequestContext) {
	rawType := strings.ToLower(strings.TrimSpace(string(c.Query("runType"))))
	runType := entity.RunType(rawType)
	if rawType != "" && !runType.Valid() {
		h.writeError(ctx, c, "list_runs", entity.ErrInvalidInput)
		return
	}
	limit, err := entity.ParseLimit(string(c.Query("limit")), entity.DefaultRunListLimit, entity.MaxRunListLimit)
	if err != nil {
		h.writeError(ctx, c, "list_runs", err)
		return
	}
	items, err := h.service.ListRuns(ctx, runType, limit)
	if err != nil {
		h.writeError(ctx, c, "list_runs", err)
		return
	}
	c.JSON(consts.StatusOK, presenter.PresentRuns(items, h.service.LiveRunActive()))
}

func (h *HTTP) getRun(ctx context.Context, c *app.RequestContext) {
	id, err := presenter.ParsePositiveInt64(c.Param("runId"))
	if err != nil {
		h.writeError(ctx, c, "get_run", err)
		return
	}
	run, err := h.service.GetRun(ctx, id)
	if err != nil {
		h.writeError(ctx, c, "get_run", err)
		return
	}
	c.JSON(consts.StatusOK, presenter.PresentRun(run))
}

func (h *HTTP) compareRuns(ctx context.Context, c *app.RequestContext) {
	baseID, err := presenter.ParsePositiveInt64(string(c.Query("baseRunId")))
	if err != nil {
		h.writeError(ctx, c, "compare", err)
		return
	}
	targetID, err := presenter.ParsePositiveInt64(string(c.Query("targetRunId")))
	if err != nil {
		h.writeError(ctx, c, "compare", err)
		return
	}
	comp, err := h.service.CompareRuns(ctx, baseID, targetID)
	if err != nil {
		h.writeError(ctx, c, "compare", err)
		return
	}
	c.JSON(consts.StatusOK, presenter.PresentComparison(comp))
}

func (h *HTTP) writeError(ctx context.Context, c *app.RequestContext, operation string, err error) {
	if httpx.WriteDeadlineError(c, err) {
		slog.WarnContext(ctx, "admin eval request timed out",
			"event", "admin.eval",
			"operation", operation,
			"outcome", "deadline_exceeded",
		)
		return
	}
	if errors.Is(err, context.Canceled) {
		return
	}
	switch {
	case errors.Is(err, entity.ErrInvalidInput):
		httpx.WriteError(c, consts.StatusBadRequest, "invalid_request", "invalid admin eval request parameter", nil)
	case errors.Is(err, entity.ErrNotFound):
		httpx.WriteError(c, consts.StatusNotFound, "not_found", "eval resource not found", nil)
	case errors.Is(err, entity.ErrLiveRunBusy):
		httpx.WriteError(c, consts.StatusConflict, "live_eval_busy", "another live evaluation is currently running; please retry shortly", nil)
	case errors.Is(err, entity.ErrConflict):
		httpx.WriteError(c, consts.StatusConflict, "conflict", "eval resource already exists", nil)
	default:
		slog.WarnContext(ctx, "admin eval dependency failed",
			"event", "admin.eval",
			"operation", operation,
			"error_class", telemetry.ErrorClass(err),
		)
		httpx.WriteError(c, consts.StatusServiceUnavailable, "dependency_unavailable", "evaluation service is temporarily unavailable", nil)
	}
}
