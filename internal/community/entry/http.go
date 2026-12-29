package entry

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/protocol/consts"

	"github.com/red060324/XiaoLanHe/internal/community/entity"
	communitypresenter "github.com/red060324/XiaoLanHe/internal/community/presenter"
	community "github.com/red060324/XiaoLanHe/internal/community/usecase"
	"github.com/red060324/XiaoLanHe/internal/platform/auth"
	"github.com/red060324/XiaoLanHe/internal/platform/httpauth"
	"github.com/red060324/XiaoLanHe/internal/platform/httpx"
)

const (
	maxCommunityBody     = 32 << 10
	maxCommunityPostBody = 128 << 10
)

type HTTP struct {
	service *community.Service
	auth    httpauth.Authenticator
	origin  string
}

func NewHTTP(service *community.Service, authenticator httpauth.Authenticator, publicOrigin string) *HTTP {
	return &HTTP{service: service, auth: authenticator, origin: publicOrigin}
}

func noStoreMiddleware() app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		c.Header("Cache-Control", "no-store")
		c.Next(ctx)
	}
}

func (h *HTTP) Register(router *server.Hertz) {
	public := router.Group("/api/community", httpauth.Optional(h.auth))
	public.GET("/channels", h.channels)
	public.GET("/topics", h.topics)
	public.GET("/posts", h.listPosts)
	public.GET("/posts/:id", h.getPost)
	public.POST("/posts/:id/view", h.recordView)
	public.GET("/posts/:id/comments", h.listComments)

	write := router.Group("/api/community", httpauth.RequireOrigin(h.origin), httpauth.Require(h.auth))
	write.PUT("/channels/:key/follow", h.follow)
	write.DELETE("/channels/:key/follow", h.follow)
	write.POST("/posts", h.createPost)
	write.PUT("/posts/:id", h.updatePost)
	write.DELETE("/posts/:id", h.deletePost)
	write.POST("/posts/:id/comments", h.createComment)
	write.PUT("/comments/:id", h.updateComment)
	write.DELETE("/comments/:id", h.deleteComment)
	write.PUT("/posts/:id/reactions/:type", h.addReaction)
	write.DELETE("/posts/:id/reactions/:type", h.removeReaction)
	write.PUT("/posts/:id/bookmark", h.addBookmark)
	write.DELETE("/posts/:id/bookmark", h.removeBookmark)

	adminRead := router.Group("/api/admin/community", noStoreMiddleware(), httpauth.RequireRole(h.auth, auth.RoleAdmin))
	adminRead.GET("/posts", h.adminListPosts)
	adminRead.GET("/posts/:id", h.adminGetPost)

	adminWrite := router.Group("/api/admin/community", noStoreMiddleware(), httpauth.RequireOrigin(h.origin), httpauth.RequireRole(h.auth, auth.RoleAdmin))
	adminWrite.POST("/channels", h.saveChannel)
	adminWrite.PUT("/channels/:id", h.saveChannel)
	adminWrite.PUT("/topic-presets", h.setPresets)
	adminWrite.PUT("/posts/:id", h.adminUpdatePost)
	adminWrite.PUT("/posts/:id/status", h.moderatePost)
	adminWrite.PUT("/posts/:id/flags", h.setPostFlags)
	adminWrite.PUT("/comments/:id/status", h.moderateComment)
}

func (h *HTTP) listPosts(ctx context.Context, c *app.RequestContext) {
	gameID, err := communitypresenter.OptionalID(string(c.Query("gameId")))
	if err != nil {
		h.writeError(ctx, c, "list_posts", 0, err)
		return
	}
	limit, err := communitypresenter.Limit(string(c.Query("limit")))
	if err != nil {
		h.writeError(ctx, c, "list_posts", 0, err)
		return
	}
	principal, _ := httpauth.Principal(c)
	bookmarked := strings.EqualFold(strings.TrimSpace(string(c.Query("bookmarked"))), "true")
	page, err := h.service.ListPosts(ctx, community.ListPostsInput{
		GameID:       gameID,
		ChannelKey:   c.Query("channelKey"),
		FeaturedOnly: c.Query("featuredOnly") == "true",
		ViewerID:     principal.UserID,
		Cursor:       string(c.Query("cursor")),
		Query:        string(c.Query("q")),
		Topic:        string(c.Query("topic")),
		Sort:         string(c.Query("sort")),
		Bookmarked:   bookmarked,
		Limit:        limit,
	})
	if err != nil {
		h.writeError(ctx, c, "list_posts", 0, err)
		return
	}
	c.JSON(consts.StatusOK, communitypresenter.PresentPosts(page))
}

func (h *HTTP) adminListPosts(ctx context.Context, c *app.RequestContext) {
	limit, err := communitypresenter.Limit(string(c.Query("limit")))
	if err != nil {
		h.writeError(ctx, c, "admin_list_posts", 0, err)
		return
	}
	principal, _ := httpauth.Principal(c)
	page, err := h.service.AdminListPosts(ctx, principal, community.AdminListPostsInput{
		Status:        string(c.Query("status")),
		ContentOrigin: string(c.Query("origin")),
		ChannelKey:    string(c.Query("channelKey")),
		Query:         string(c.Query("q")),
		Cursor:        string(c.Query("cursor")),
		Limit:         limit,
	})
	if err != nil {
		h.writeError(ctx, c, "admin_list_posts", 0, err)
		return
	}
	c.JSON(consts.StatusOK, communitypresenter.PresentPosts(page))
}

func (h *HTTP) adminGetPost(ctx context.Context, c *app.RequestContext) {
	id, err := communitypresenter.RequiredID(c.Param("id"))
	if err != nil {
		h.writeError(ctx, c, "admin_get_post", 0, err)
		return
	}
	principal, _ := httpauth.Principal(c)
	post, err := h.service.AdminGetPost(ctx, principal, id)
	if err != nil {
		h.writeError(ctx, c, "admin_get_post", id, err)
		return
	}
	c.JSON(consts.StatusOK, map[string]any{"post": communitypresenter.PresentPost(post)})
}

func (h *HTTP) adminUpdatePost(ctx context.Context, c *app.RequestContext) {
	id, err := communitypresenter.RequiredID(c.Param("id"))
	if err != nil {
		h.writeError(ctx, c, "admin_update_post", 0, err)
		return
	}
	var request communitypresenter.AdminPostUpdateRequest
	if err := httpx.DecodeJSON(c.Request.Body(), maxCommunityBody, &request); err != nil {
		h.writeError(ctx, c, "admin_update_post", id, community.ErrInvalidInput)
		return
	}
	principal, _ := httpauth.Principal(c)
	post, err := h.service.AdminUpdatePost(ctx, principal, id, request.Update())
	if err != nil {
		h.writeError(ctx, c, "admin_update_post", id, err)
		return
	}
	c.JSON(consts.StatusOK, map[string]any{"post": communitypresenter.PresentPost(post)})
}

func (h *HTTP) getPost(ctx context.Context, c *app.RequestContext) {
	id, err := communitypresenter.RequiredID(c.Param("id"))
	if err != nil {
		h.writeError(ctx, c, "get_post", 0, err)
		return
	}
	principal, _ := httpauth.Principal(c)
	post, err := h.service.GetPost(ctx, id, principal.UserID)
	if err != nil {
		h.writeError(ctx, c, "get_post", id, err)
		return
	}
	c.JSON(consts.StatusOK, map[string]any{"post": communitypresenter.PresentPost(post)})
}

func (h *HTTP) createPost(ctx context.Context, c *app.RequestContext) {
	request, ok := postRequest(c)
	if !ok {
		h.writeError(ctx, c, "create_post", 0, community.ErrInvalidInput)
		return
	}
	principal, _ := httpauth.Principal(c)
	post, err := h.service.CreatePost(ctx, principal, request)
	if err != nil {
		h.writeError(ctx, c, "create_post", 0, err)
		return
	}
	c.JSON(consts.StatusCreated, map[string]any{"post": communitypresenter.PresentPost(post)})
}

func (h *HTTP) updatePost(ctx context.Context, c *app.RequestContext) {
	id, err := communitypresenter.RequiredID(c.Param("id"))
	if err != nil {
		h.writeError(ctx, c, "update_post", 0, err)
		return
	}
	request, ok := postRequest(c)
	if !ok {
		h.writeError(ctx, c, "update_post", id, community.ErrInvalidInput)
		return
	}
	principal, _ := httpauth.Principal(c)
	post, err := h.service.UpdatePost(ctx, principal, id, request)
	if err != nil {
		h.writeError(ctx, c, "update_post", id, err)
		return
	}
	c.JSON(consts.StatusOK, map[string]any{"post": communitypresenter.PresentPost(post)})
}

func (h *HTTP) deletePost(ctx context.Context, c *app.RequestContext) {
	id, err := communitypresenter.RequiredID(c.Param("id"))
	if err != nil {
		h.writeError(ctx, c, "delete_post", 0, err)
		return
	}
	principal, _ := httpauth.Principal(c)
	if err := h.service.DeletePost(ctx, principal, id); err != nil {
		h.writeError(ctx, c, "delete_post", id, err)
		return
	}
	c.Status(consts.StatusNoContent)
}

func (h *HTTP) listComments(ctx context.Context, c *app.RequestContext) {
	postID, err := communitypresenter.RequiredID(c.Param("id"))
	if err != nil {
		h.writeError(ctx, c, "list_comments", 0, err)
		return
	}
	rootID, err := communitypresenter.OptionalID(string(c.Query("rootId")))
	if err != nil {
		h.writeError(ctx, c, "list_comments", postID, err)
		return
	}
	limit, err := communitypresenter.Limit(string(c.Query("limit")))
	if err != nil {
		h.writeError(ctx, c, "list_comments", postID, err)
		return
	}
	page, err := h.service.ListComments(ctx, community.ListCommentsInput{PostID: postID, RootID: rootID, Cursor: string(c.Query("cursor")), Limit: limit})
	if err != nil {
		h.writeError(ctx, c, "list_comments", postID, err)
		return
	}
	c.JSON(consts.StatusOK, communitypresenter.PresentComments(page))
}

func (h *HTTP) createComment(ctx context.Context, c *app.RequestContext) {
	postID, err := communitypresenter.RequiredID(c.Param("id"))
	if err != nil {
		h.writeError(ctx, c, "create_comment", 0, err)
		return
	}
	var request communitypresenter.CommentRequest
	if err := httpx.DecodeJSON(c.Request.Body(), maxCommunityBody, &request); err != nil {
		h.writeError(ctx, c, "create_comment", postID, community.ErrInvalidInput)
		return
	}
	rootID, err := communitypresenter.OptionalID(request.RootID)
	if err != nil {
		h.writeError(ctx, c, "create_comment", postID, err)
		return
	}
	replyToID, err := communitypresenter.OptionalID(request.ReplyToCommentID)
	if err != nil {
		h.writeError(ctx, c, "create_comment", postID, err)
		return
	}
	principal, _ := httpauth.Principal(c)
	comment, err := h.service.CreateCommentWithReply(ctx, principal, postID, request.Content, rootID, replyToID)
	if err != nil {
		h.writeError(ctx, c, "create_comment", postID, err)
		return
	}
	c.JSON(consts.StatusCreated, map[string]any{"comment": communitypresenter.PresentComment(comment)})
}

func (h *HTTP) updateComment(ctx context.Context, c *app.RequestContext) {
	id, err := communitypresenter.RequiredID(c.Param("id"))
	if err != nil {
		h.writeError(ctx, c, "update_comment", 0, err)
		return
	}
	var request communitypresenter.CommentRequest
	if err := httpx.DecodeJSON(c.Request.Body(), maxCommunityBody, &request); err != nil {
		h.writeError(ctx, c, "update_comment", id, community.ErrInvalidInput)
		return
	}
	principal, _ := httpauth.Principal(c)
	comment, err := h.service.UpdateComment(ctx, principal, id, request.Content)
	if err != nil {
		h.writeError(ctx, c, "update_comment", id, err)
		return
	}
	c.JSON(consts.StatusOK, map[string]any{"comment": communitypresenter.PresentComment(comment)})
}

func (h *HTTP) deleteComment(ctx context.Context, c *app.RequestContext) {
	id, err := communitypresenter.RequiredID(c.Param("id"))
	if err != nil {
		h.writeError(ctx, c, "delete_comment", 0, err)
		return
	}
	principal, _ := httpauth.Principal(c)
	if err := h.service.DeleteComment(ctx, principal, id); err != nil {
		h.writeError(ctx, c, "delete_comment", id, err)
		return
	}
	c.Status(consts.StatusNoContent)
}

func (h *HTTP) addReaction(ctx context.Context, c *app.RequestContext) {
	h.setReaction(ctx, c, true)
}

func (h *HTTP) removeReaction(ctx context.Context, c *app.RequestContext) {
	h.setReaction(ctx, c, false)
}

func (h *HTTP) recordView(ctx context.Context, c *app.RequestContext) {
	postID, err := communitypresenter.RequiredID(c.Param("id"))
	if err != nil {
		h.writeError(ctx, c, "record_view", 0, err)
		return
	}
	principal, _ := httpauth.Principal(c)
	viewerKey := "ip:" + strings.TrimSpace(c.ClientIP())
	if principal.UserID > 0 {
		viewerKey = fmt.Sprintf("u:%d", principal.UserID)
	}
	if err := h.service.RecordView(ctx, postID, principal.UserID, viewerKey); err != nil {
		h.writeError(ctx, c, "record_view", postID, err)
		return
	}
	c.Status(consts.StatusNoContent)
}

func (h *HTTP) addBookmark(ctx context.Context, c *app.RequestContext) {
	h.setBookmark(ctx, c, true)
}

func (h *HTTP) removeBookmark(ctx context.Context, c *app.RequestContext) {
	h.setBookmark(ctx, c, false)
}

func (h *HTTP) setBookmark(ctx context.Context, c *app.RequestContext, active bool) {
	postID, err := communitypresenter.RequiredID(c.Param("id"))
	if err != nil {
		h.writeError(ctx, c, "set_bookmark", 0, err)
		return
	}
	principal, _ := httpauth.Principal(c)
	res, err := h.service.SetBookmark(ctx, principal, postID, active)
	if err != nil {
		h.writeError(ctx, c, "set_bookmark", postID, err)
		return
	}
	c.JSON(consts.StatusOK, communitypresenter.PresentBookmark(res))
}

func (h *HTTP) setPostFlags(ctx context.Context, c *app.RequestContext) {
	postID, err := communitypresenter.RequiredID(c.Param("id"))
	if err != nil {
		h.writeError(ctx, c, "set_post_flags", 0, err)
		return
	}
	var request communitypresenter.PostFlagsRequest
	if err := httpx.DecodeJSON(c.Request.Body(), maxCommunityBody, &request); err != nil {
		h.writeError(ctx, c, "set_post_flags", postID, community.ErrInvalidInput)
		return
	}
	principal, _ := httpauth.Principal(c)
	post, err := h.service.SetPostFlags(ctx, principal, postID, entity.PostFlags{
		IsPinned:   request.IsPinned,
		IsFeatured: request.IsFeatured,
	})
	if err != nil {
		h.writeError(ctx, c, "set_post_flags", postID, err)
		return
	}
	c.JSON(consts.StatusOK, map[string]any{"post": communitypresenter.PresentPost(post)})
}

func (h *HTTP) setReaction(ctx context.Context, c *app.RequestContext, active bool) {
	postID, err := communitypresenter.RequiredID(c.Param("id"))
	if err != nil {
		h.writeError(ctx, c, "set_reaction", 0, err)
		return
	}
	principal, _ := httpauth.Principal(c)
	summary, err := h.service.SetReaction(ctx, principal, postID, c.Param("type"), active)
	if err != nil {
		h.writeError(ctx, c, "set_reaction", postID, err)
		return
	}
	c.JSON(consts.StatusOK, communitypresenter.PresentReaction(summary))
}

func (h *HTTP) moderatePost(ctx context.Context, c *app.RequestContext) {
	id, err := communitypresenter.RequiredID(c.Param("id"))
	if err != nil {
		h.writeError(ctx, c, "moderate_post", 0, err)
		return
	}
	var request communitypresenter.StatusRequest
	if err := httpx.DecodeJSON(c.Request.Body(), maxCommunityBody, &request); err != nil {
		h.writeError(ctx, c, "moderate_post", id, community.ErrInvalidInput)
		return
	}
	principal, _ := httpauth.Principal(c)
	post, err := h.service.ModeratePost(ctx, principal, id, request.Status)
	if err != nil {
		h.writeError(ctx, c, "moderate_post", id, err)
		return
	}
	c.JSON(consts.StatusOK, map[string]any{"post": communitypresenter.PresentPost(post)})
}

func (h *HTTP) moderateComment(ctx context.Context, c *app.RequestContext) {
	id, err := communitypresenter.RequiredID(c.Param("id"))
	if err != nil {
		h.writeError(ctx, c, "moderate_comment", 0, err)
		return
	}
	var request communitypresenter.StatusRequest
	if err := httpx.DecodeJSON(c.Request.Body(), maxCommunityBody, &request); err != nil {
		h.writeError(ctx, c, "moderate_comment", id, community.ErrInvalidInput)
		return
	}
	principal, _ := httpauth.Principal(c)
	comment, err := h.service.ModerateComment(ctx, principal, id, request.Status)
	if err != nil {
		h.writeError(ctx, c, "moderate_comment", id, err)
		return
	}
	c.JSON(consts.StatusOK, map[string]any{"comment": communitypresenter.PresentComment(comment)})
}

func postRequest(c *app.RequestContext) (entity.PostDraft, bool) {
	var request communitypresenter.PostRequest
	if err := httpx.DecodeJSON(c.Request.Body(), maxCommunityPostBody, &request); err != nil {
		return entity.PostDraft{}, false
	}
	draft, err := request.Draft()
	return draft, err == nil
}

func (h *HTTP) writeError(ctx context.Context, c *app.RequestContext, operation string, resourceID int64, err error) {
	if httpx.WriteDeadlineError(c, err) {
		return
	}
	switch {
	case errors.Is(err, community.ErrConflict):
		httpx.WriteError(c, 409, "conflict", "channel conflict, refresh before editing", nil)
	case errors.Is(err, community.ErrInvalidInput):
		httpx.WriteError(c, consts.StatusBadRequest, "invalid_request", "request is invalid", nil)
	case errors.Is(err, community.ErrUnauthenticated):
		httpx.WriteError(c, consts.StatusUnauthorized, "unauthenticated", "authentication required", nil)
	case errors.Is(err, community.ErrForbidden):
		httpx.WriteError(c, consts.StatusForbidden, "forbidden", "permission denied", nil)
	case errors.Is(err, community.ErrChannelUnavailable):
		httpx.WriteError(c, consts.StatusNotFound, "channel_unavailable", "channel unavailable", nil)
	case errors.Is(err, community.ErrGameNotFound):
		httpx.WriteError(c, consts.StatusNotFound, "game_not_found", "game not found", nil)
	case errors.Is(err, community.ErrNotFound):
		httpx.WriteError(c, consts.StatusNotFound, "not_found", "community content not found", nil)
	default:
		slog.ErrorContext(ctx, "community dependency failed", "operation", operation, "resource_id", resourceID, "error", err)
		httpx.WriteError(c, consts.StatusServiceUnavailable, "dependency_unavailable", "community is unavailable", nil)
	}
}

func (h *HTTP) channels(ctx context.Context, c *app.RequestContext) {
	view := c.Query("view")
	if strings.EqualFold(strings.TrimSpace(view), "manage") {
		c.Header("Cache-Control", "no-store")
	}
	p, _ := httpauth.Principal(c)
	limit, err := communitypresenter.Limit(c.Query("limit"))
	if err != nil {
		h.writeError(ctx, c, "channels", 0, err)
		return
	}
	page, err := h.service.Channels(ctx, p, view, c.Query("query"), c.Query("cursor"), limit)
	if err != nil {
		h.writeError(ctx, c, "channels", 0, err)
		return
	}
	c.JSON(200, page)
}
func (h *HTTP) topics(ctx context.Context, c *app.RequestContext) {
	limit, err := communitypresenter.Limit(c.Query("limit"))
	if err != nil {
		h.writeError(ctx, c, "topics", 0, err)
		return
	}
	items, err := h.service.Topics(ctx, c.Query("channelKey"), c.Query("query"), limit)
	if err != nil {
		h.writeError(ctx, c, "topics", 0, err)
		return
	}
	c.JSON(200, map[string]any{"items": items})
}
func (h *HTTP) follow(ctx context.Context, c *app.RequestContext) {
	p, _ := httpauth.Principal(c)
	err := h.service.Follow(ctx, p, c.Param("key"), string(c.Method()) == "PUT")
	if err != nil {
		h.writeError(ctx, c, "follow", 0, err)
		return
	}
	c.Status(204)
}
func (h *HTTP) saveChannel(ctx context.Context, c *app.RequestContext) {
	p, _ := httpauth.Principal(c)
	var input struct {
		Name    string `json:"name"`
		IconURL string `json:"iconUrl"`
		Enabled *bool  `json:"enabled"`
	}
	id, err := communitypresenter.OptionalID(c.Param("id"))
	if err != nil || httpx.DecodeJSON(c.Request.Body(), maxCommunityBody, &input) != nil {
		h.writeError(ctx, c, "channel", 0, community.ErrInvalidInput)
		return
	}
	result, err := h.service.SaveChannel(ctx, p, id, entity.Channel{Name: input.Name, IconURL: input.IconURL, Enabled: input.Enabled == nil || *input.Enabled})
	if err != nil {
		h.writeError(ctx, c, "channel", id, err)
		return
	}
	c.JSON(200, result)
}
func (h *HTTP) setPresets(ctx context.Context, c *app.RequestContext) {
	p, _ := httpauth.Principal(c)
	var input struct {
		Topics []string `json:"topics"`
	}
	if httpx.DecodeJSON(c.Request.Body(), maxCommunityBody, &input) != nil {
		h.writeError(ctx, c, "presets", 0, community.ErrInvalidInput)
		return
	}
	if err := h.service.SetPresets(ctx, p, input.Topics); err != nil {
		h.writeError(ctx, c, "presets", 0, err)
		return
	}
	c.Status(204)
}
