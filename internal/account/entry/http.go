package entry

import (
	"context"
	"errors"
	"math"
	"strconv"
	"time"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/protocol"
	"github.com/cloudwego/hertz/pkg/protocol/consts"

	"github.com/red060324/XiaoLanHe/internal/account/entity"
	account "github.com/red060324/XiaoLanHe/internal/account/usecase"
	"github.com/red060324/XiaoLanHe/internal/platform/httpauth"
	"github.com/red060324/XiaoLanHe/internal/platform/httpx"
)

const maxAuthBody = 4096

type HTTP struct {
	service      *account.Service
	secureCookie bool
	publicOrigin string
}

type credentialsRequest struct {
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
	Password    string `json:"password"`
}

type profileRequest struct {
	DisplayName string `json:"displayName"`
	Bio         string `json:"bio"`
}

type changePasswordRequest struct {
	CurrentPassword string `json:"currentPassword"`
	NewPassword     string `json:"newPassword"`
}

type userResponse struct {
	ID          string `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
	Bio         string `json:"bio,omitempty"`
	Role        string `json:"role"`
}

type sessionResponse struct {
	ID         string `json:"id"`
	UserAgent  string `json:"userAgent"`
	ClientIP   string `json:"clientIp"`
	CreatedAt  string `json:"createdAt"`
	LastSeenAt string `json:"lastSeenAt"`
	ExpiresAt  string `json:"expiresAt"`
	IsCurrent  bool   `json:"isCurrent"`
}

func NewHTTP(service *account.Service, secureCookie bool, publicOrigin string) *HTTP {
	return &HTTP{service: service, secureCookie: secureCookie, publicOrigin: publicOrigin}
}

func (h *HTTP) Register(router *server.Hertz) {
	origin := httpauth.RequireOrigin(h.publicOrigin)
	requireAuth := httpauth.Require(h.service)

	router.GET("/api/auth/username-available", h.checkUsernameAvailable)
	router.POST("/api/auth/register", origin, h.register)
	router.POST("/api/auth/login", origin, h.login)
	router.POST("/api/auth/logout", origin, h.logout)
	router.GET("/api/me", requireAuth, h.me)

	router.PUT("/api/account/profile", origin, requireAuth, h.updateProfile)
	router.PUT("/api/account/password", origin, requireAuth, h.changePassword)
	router.GET("/api/account/sessions", requireAuth, h.listSessions)
	router.DELETE("/api/account/sessions/:id", origin, requireAuth, h.revokeSession)
	router.POST("/api/account/sessions/revoke-others", origin, requireAuth, h.revokeOtherSessions)
}

func (h *HTTP) checkUsernameAvailable(ctx context.Context, c *app.RequestContext) {
	available, reason, err := h.service.CheckUsernameAvailable(ctx, string(c.Query("username")), c.ClientIP())
	if err != nil {
		h.writeAccountError(c, err)
		return
	}
	c.JSON(consts.StatusOK, map[string]any{"available": available, "reason": reason})
}

func (h *HTTP) register(ctx context.Context, c *app.RequestContext) {
	var request credentialsRequest
	if err := httpx.DecodeJSON(c.Request.Body(), maxAuthBody, &request); err != nil {
		httpx.WriteError(c, consts.StatusBadRequest, "invalid_request", "request is invalid", nil)
		return
	}
	session, err := h.service.Register(ctx, account.RegisterInput{
		Username:    request.Username,
		DisplayName: request.DisplayName,
		Password:    request.Password,
		UserAgent:   string(c.UserAgent()),
		ClientIP:    c.ClientIP(),
	})
	if err != nil {
		h.writeAccountError(c, err)
		return
	}
	h.setSessionCookie(c, session.Token, session.ExpiresAt)
	c.JSON(consts.StatusCreated, map[string]any{"user": presentUser(session.User)})
}

func (h *HTTP) login(ctx context.Context, c *app.RequestContext) {
	var request credentialsRequest
	if err := httpx.DecodeJSON(c.Request.Body(), maxAuthBody, &request); err != nil {
		httpx.WriteError(c, consts.StatusBadRequest, "invalid_request", "request is invalid", nil)
		return
	}
	session, err := h.service.Login(ctx, account.LoginInput{
		Username:     request.Username,
		Password:     request.Password,
		CurrentToken: string(c.Cookie(httpauth.CookieName)),
		UserAgent:    string(c.UserAgent()),
		ClientIP:     c.ClientIP(),
	})
	if err != nil {
		h.writeAccountError(c, err)
		return
	}
	h.setSessionCookie(c, session.Token, session.ExpiresAt)
	c.JSON(consts.StatusOK, map[string]any{"user": presentUser(session.User)})
}

func (h *HTTP) logout(ctx context.Context, c *app.RequestContext) {
	if err := h.service.Logout(ctx, string(c.Cookie(httpauth.CookieName))); err != nil {
		if httpx.WriteDeadlineError(c, err) {
			return
		}
		httpx.WriteError(c, consts.StatusServiceUnavailable, "dependency_unavailable", "logout is unavailable", nil)
		return
	}
	c.SetCookie(httpauth.CookieName, "", -1, "/", "", protocol.CookieSameSiteLaxMode, h.secureCookie, true)
	c.Status(consts.StatusNoContent)
}

func (h *HTTP) me(ctx context.Context, c *app.RequestContext) {
	principal, _ := httpauth.Principal(c)
	user, err := h.service.GetProfile(ctx, principal)
	if err != nil {
		h.writeAccountError(c, err)
		return
	}
	c.JSON(consts.StatusOK, map[string]any{"user": presentUser(user)})
}

func (h *HTTP) updateProfile(ctx context.Context, c *app.RequestContext) {
	var request profileRequest
	if err := httpx.DecodeJSON(c.Request.Body(), maxAuthBody, &request); err != nil {
		httpx.WriteError(c, consts.StatusBadRequest, "invalid_request", "request is invalid", nil)
		return
	}
	principal, _ := httpauth.Principal(c)
	user, err := h.service.UpdateProfile(ctx, principal, request.DisplayName, request.Bio)
	if err != nil {
		h.writeAccountError(c, err)
		return
	}
	c.JSON(consts.StatusOK, map[string]any{"user": presentUser(user)})
}

func (h *HTTP) changePassword(ctx context.Context, c *app.RequestContext) {
	var request changePasswordRequest
	if err := httpx.DecodeJSON(c.Request.Body(), maxAuthBody, &request); err != nil {
		httpx.WriteError(c, consts.StatusBadRequest, "invalid_request", "request is invalid", nil)
		return
	}
	principal, _ := httpauth.Principal(c)
	if err := h.service.ChangePassword(ctx, principal, request.CurrentPassword, request.NewPassword, string(c.Cookie(httpauth.CookieName))); err != nil {
		h.writeAccountError(c, err)
		return
	}
	c.Status(consts.StatusNoContent)
}

func (h *HTTP) listSessions(ctx context.Context, c *app.RequestContext) {
	principal, _ := httpauth.Principal(c)
	records, err := h.service.ListSessions(ctx, principal, string(c.Cookie(httpauth.CookieName)))
	if err != nil {
		h.writeAccountError(c, err)
		return
	}
	items := make([]sessionResponse, len(records))
	for i, r := range records {
		items[i] = sessionResponse{
			ID:         strconv.FormatInt(r.ID, 10),
			UserAgent:  r.UserAgent,
			ClientIP:   r.ClientIP,
			CreatedAt:  r.CreatedAt.UTC().Format(time.RFC3339),
			LastSeenAt: r.LastSeenAt.UTC().Format(time.RFC3339),
			ExpiresAt:  r.ExpiresAt.UTC().Format(time.RFC3339),
			IsCurrent:  r.IsCurrent,
		}
	}
	c.JSON(consts.StatusOK, map[string]any{"items": items})
}

func (h *HTTP) revokeSession(ctx context.Context, c *app.RequestContext) {
	sessionID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || sessionID <= 0 {
		httpx.WriteError(c, consts.StatusBadRequest, "invalid_request", "invalid session id", nil)
		return
	}
	principal, _ := httpauth.Principal(c)
	if err := h.service.RevokeSessionByID(ctx, principal, sessionID); err != nil {
		h.writeAccountError(c, err)
		return
	}
	c.Status(consts.StatusNoContent)
}

func (h *HTTP) revokeOtherSessions(ctx context.Context, c *app.RequestContext) {
	principal, _ := httpauth.Principal(c)
	if err := h.service.RevokeOtherSessions(ctx, principal, string(c.Cookie(httpauth.CookieName))); err != nil {
		h.writeAccountError(c, err)
		return
	}
	c.Status(consts.StatusNoContent)
}

func (h *HTTP) setSessionCookie(c *app.RequestContext, token string, expiresAt time.Time) {
	maxAge := int(math.Ceil(time.Until(expiresAt).Seconds()))
	c.SetCookie(httpauth.CookieName, token, maxAge, "/", "", protocol.CookieSameSiteLaxMode, h.secureCookie, true)
}

func (h *HTTP) writeAccountError(c *app.RequestContext, err error) {
	if httpx.WriteDeadlineError(c, err) {
		return
	}
	var rlErr account.RateLimitError
	if errors.As(err, &rlErr) {
		sec := int(math.Ceil(rlErr.RetryAfter.Seconds()))
		if sec < 1 {
			sec = 60
		}
		c.Header("Retry-After", strconv.Itoa(sec))
		httpx.WriteError(c, consts.StatusTooManyRequests, "rate_limited", "too many requests, please retry later", nil)
		return
	}
	switch {
	case errors.Is(err, account.ErrInvalidInput):
		httpx.WriteError(c, consts.StatusBadRequest, "invalid_request", "request is invalid", nil)
	case errors.Is(err, account.ErrConflict):
		httpx.WriteError(c, consts.StatusConflict, "conflict", "username is unavailable", nil)
	case errors.Is(err, account.ErrInvalidCredentials):
		httpx.WriteError(c, consts.StatusUnauthorized, "invalid_credentials", "username or password is invalid", nil)
	case errors.Is(err, account.ErrUnauthenticated):
		httpx.WriteError(c, consts.StatusUnauthorized, "unauthenticated", "authentication required", nil)
	case errors.Is(err, account.ErrNotFound):
		httpx.WriteError(c, consts.StatusNotFound, "not_found", "resource not found", nil)
	default:
		httpx.WriteError(c, consts.StatusInternalServerError, "internal_error", "request failed", nil)
	}
}

func presentUser(user entity.User) userResponse {
	return userResponse{
		ID:          strconv.FormatInt(user.ID, 10),
		Username:    user.Username,
		DisplayName: user.DisplayName,
		Bio:         user.Bio,
		Role:        string(user.Role),
	}
}
