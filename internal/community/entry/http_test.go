package entry

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/ut"

	"github.com/red060324/XiaoLanHe/internal/community/entity"
	community "github.com/red060324/XiaoLanHe/internal/community/usecase"
	"github.com/red060324/XiaoLanHe/internal/platform/auth"
	"github.com/red060324/XiaoLanHe/internal/platform/httpauth"
)

func TestHTTP(t *testing.T) {
	store := &httpStore{post: entity.Post{
		ID: 9, Author: entity.Author{ID: 7, Username: "player", DisplayName: "Player"},
		Title: "Boss Guide", Content: "Use frost damage.", Status: entity.StatusPublished,
		Reactions: entity.ReactionSummary{Counts: map[entity.ReactionType]int64{}},
		CreatedAt: time.Unix(1, 0), UpdatedAt: time.Unix(1, 0),
	}}
	router := server.Default()
	NewHTTP(community.NewService(store, httpCatalog{}), httpAuthenticator{}, "https://play.example").Register(router)

	feed := ut.PerformRequest(router.Engine, "GET", "/api/community/posts", nil)
	if feed.Code != 200 || !strings.Contains(feed.Body.String(), `"title":"Boss Guide"`) {
		t.Fatalf("feed status=%d body=%s", feed.Code, feed.Body.String())
	}
	invalid := ut.PerformRequest(router.Engine, "GET", "/api/community/posts/not-an-id", nil)
	if invalid.Code != 400 || !strings.Contains(invalid.Body.String(), `"code":"invalid_request"`) {
		t.Fatalf("invalid status=%d body=%s", invalid.Code, invalid.Body.String())
	}

	body := &ut.Body{Body: bytes.NewBufferString(`{"title":"New Guide","content":"Route"}`), Len: -1}
	anonymous := ut.PerformRequest(router.Engine, "POST", "/api/community/posts", body)
	if anonymous.Code != 401 {
		t.Fatalf("anonymous status=%d body=%s", anonymous.Code, anonymous.Body.String())
	}
	body = &ut.Body{Body: bytes.NewBufferString(`{"title":"New Guide","content":"Route"}`), Len: -1}
	created := ut.PerformRequest(router.Engine, "POST", "/api/community/posts", body,
		ut.Header{Key: "Cookie", Value: httpauth.CookieName + "=user"},
		ut.Header{Key: "Origin", Value: "https://play.example"})
	if created.Code != 201 || !store.created {
		t.Fatalf("created status=%d body=%s created=%v", created.Code, created.Body.String(), store.created)
	}

	t.Run("accepts surrogate escaped emoji boundaries", func(t *testing.T) {
		escapedEmoji := `\uD83D\uDE00`
		payload := `{"title":"` + strings.Repeat(escapedEmoji, 160) + `","content":"` + strings.Repeat(escapedEmoji, 10000) + `"}`
		store.created = false
		body := &ut.Body{Body: bytes.NewBufferString(payload), Len: -1}
		response := ut.PerformRequest(router.Engine, "POST", "/api/community/posts", body,
			ut.Header{Key: "Cookie", Value: httpauth.CookieName + "=user"},
			ut.Header{Key: "Origin", Value: "https://play.example"})
		if response.Code != 201 || !store.created {
			t.Fatalf("status=%d created=%v", response.Code, store.created)
		}
		if got := utf8.RuneCountInString(store.createdDraft.Title); got != 160 {
			t.Fatalf("title runes=%d", got)
		}
		if got := utf8.RuneCountInString(store.createdDraft.Content); got != 10000 {
			t.Fatalf("content runes=%d", got)
		}
	})

	t.Run("rejects content over rune limit", func(t *testing.T) {
		escapedEmoji := `\uD83D\uDE00`
		payload := `{"title":"` + escapedEmoji + `","content":"` + strings.Repeat(escapedEmoji, 10001) + `"}`
		store.created = false
		body := &ut.Body{Body: bytes.NewBufferString(payload), Len: -1}
		response := ut.PerformRequest(router.Engine, "POST", "/api/community/posts", body,
			ut.Header{Key: "Cookie", Value: httpauth.CookieName + "=user"},
			ut.Header{Key: "Origin", Value: "https://play.example"})
		if response.Code != 400 || store.created {
			t.Fatalf("status=%d created=%v", response.Code, store.created)
		}
	})

	body = &ut.Body{Body: bytes.NewBufferString(`{"title":"Changed","content":"Route"}`), Len: -1}
	forbidden := ut.PerformRequest(router.Engine, "PUT", "/api/community/posts/9", body,
		ut.Header{Key: "Cookie", Value: httpauth.CookieName + "=other"},
		ut.Header{Key: "Origin", Value: "https://play.example"})
	if forbidden.Code != 403 {
		t.Fatalf("forbidden status=%d body=%s", forbidden.Code, forbidden.Body.String())
	}
}

type httpStore struct {
	community.Directory
	post         entity.Post
	created      bool
	createdDraft entity.PostDraft
}

func (s *httpStore) ListPosts(context.Context, community.PostFilter) ([]entity.Post, error) {
	return []entity.Post{s.post}, nil
}
func (s *httpStore) GetPost(_ context.Context, id, _ int64, _ bool) (entity.Post, error) {
	if id != s.post.ID {
		return entity.Post{}, community.ErrNotFound
	}
	return s.post, nil
}
func (s *httpStore) CreatePost(_ context.Context, authorID int64, draft entity.PostDraft) (entity.Post, error) {
	s.created = true
	s.createdDraft = draft
	result := s.post
	result.Author.ID, result.Title, result.Content = authorID, draft.Title, draft.Content
	return result, nil
}
func (s *httpStore) UpdatePost(context.Context, int64, int64, entity.PostDraft) (entity.Post, error) {
	return s.post, nil
}
func (s *httpStore) DeletePost(context.Context, int64) error { return nil }
func (s *httpStore) ModeratePost(context.Context, int64, entity.Status) (entity.Post, error) {
	return s.post, nil
}
func (s *httpStore) ListComments(context.Context, community.CommentFilter) ([]entity.Comment, error) {
	return nil, nil
}
func (s *httpStore) GetComment(context.Context, int64, bool) (entity.Comment, error) {
	return entity.Comment{}, community.ErrNotFound
}
func (s *httpStore) CreateComment(context.Context, int64, int64, string) (entity.Comment, error) {
	return entity.Comment{}, nil
}
func (s *httpStore) UpdateComment(context.Context, int64, string) (entity.Comment, error) {
	return entity.Comment{}, nil
}
func (s *httpStore) DeleteComment(context.Context, int64) error { return nil }
func (s *httpStore) ModerateComment(context.Context, int64, entity.Status) (entity.Comment, error) {
	return entity.Comment{}, nil
}
func (s *httpStore) SetReaction(context.Context, int64, int64, entity.ReactionType, bool) (entity.ReactionSummary, error) {
	return entity.ReactionSummary{Counts: map[entity.ReactionType]int64{}}, nil
}

type httpCatalog struct{}

func (httpCatalog) GameExists(context.Context, int64) (bool, error) { return true, nil }

type httpAuthenticator struct{}

func (httpAuthenticator) Authenticate(_ context.Context, token string) (auth.Principal, error) {
	switch token {
	case "user":
		return auth.Principal{UserID: 7, Role: auth.RoleUser}, nil
	case "other":
		return auth.Principal{UserID: 8, Role: auth.RoleUser}, nil
	case "admin":
		return auth.Principal{UserID: 1, Role: auth.RoleAdmin}, nil
	default:
		return auth.Principal{}, auth.ErrUnauthenticated
	}
}

func TestCommunityV3AuthorizationAndInput(t *testing.T) {
	store := &httpStore{post: entity.Post{ID: 9, Author: entity.Author{ID: 7}}}
	router := server.Default()
	NewHTTP(community.NewService(store, httpCatalog{}), httpAuthenticator{}, "https://play.example").Register(router)
	for _, tt := range []struct {
		method, path, who, origin, payload string
		status                             int
	}{
		{"GET", "/api/community/channels?view=following", "", "", "", 401},
		{"GET", "/api/community/channels?view=manage", "user", "", "", 403},
		{"GET", "/api/community/channels?limit=51", "", "", "", 400},
		{"GET", "/api/community/topics?channelKey=bad", "", "", "", 400},
		{"GET", "/api/community/posts?gameId=1&channelKey=game:2", "", "", "", 400},
		{"PUT", "/api/community/channels/game:1/follow", "", "https://play.example", "", 401},
		{"PUT", "/api/community/channels/game:1/follow", "user", "https://other.example", "", 403},
		{"POST", "/api/admin/community/channels", "user", "https://play.example", `{"name":"测试"}`, 403},
		{"POST", "/api/admin/community/channels", "admin", "https://play.example", `{"name":"测试","iconUrl":"javascript:alert(1)"}`, 400},
		{"PUT", "/api/admin/community/topic-presets", "admin", "https://play.example", `{"topics":["foo","#Foo"]}`, 400},
		{"PUT", "/api/community/posts/9", "other", "https://play.example", `{"title":"t","content":"c","channelKeys":[]}`, 403},
		{"POST", "/api/community/posts", "user", "https://play.example", `{"title":"t","content":"c","channelKeys":["game:1","game:1"]}`, 400},
		{"POST", "/api/community/posts", "user", "https://play.example", `{"title":"t","content":"test #test","channelKeys":[],"topics":["Test"]}`, 201},
	} {
		headers := []ut.Header{}
		if tt.who != "" {
			headers = append(headers, ut.Header{Key: "Cookie", Value: httpauth.CookieName + "=" + tt.who})
		}
		if tt.origin != "" {
			headers = append(headers, ut.Header{Key: "Origin", Value: tt.origin})
		}
		response := ut.PerformRequest(router.Engine, tt.method, tt.path, &ut.Body{Body: bytes.NewBufferString(tt.payload), Len: -1}, headers...)
		if response.Code != tt.status {
			t.Errorf("%s %s got %d want %d", tt.method, tt.path, response.Code, tt.status)
		}
	}
	if store.createdDraft.Content != "test #test" || len(store.createdDraft.Topics) != 1 || store.createdDraft.Topics[0] != "Test" {
		t.Fatal(store.createdDraft)
	}
}

func TestPostNotFoundCodes(t *testing.T) {
	for err, code := range map[error]string{
		community.ErrChannelUnavailable: "channel_unavailable",
		community.ErrNotFound:           "not_found",
		community.ErrGameNotFound:       "game_not_found",
	} {
		c := app.NewContext(0)
		new(HTTP).writeError(context.Background(), c, "write", 0, err)
		if c.Response.StatusCode() != 404 || !strings.Contains(string(c.Response.Body()), `"code":"`+code+`"`) {
			t.Errorf("%v: %s", err, c.Response.Body())
		}
	}
}

type adminHTTPStore struct {
	*httpStore
	adminPosts  []entity.Post
	updateCalls int
	updateErr   error
	repliesErr  error
	lastFilter  community.AdminPostFilter
	lastUpdate  entity.AdminPostUpdate
}

func (s *adminHTTPStore) Channels(context.Context, community.ChannelFilter) ([]entity.Channel, error) {
	return []entity.Channel{}, nil
}
func (s *adminHTTPStore) Topics(context.Context, string, string, int) ([]entity.Topic, error) {
	return []entity.Topic{}, nil
}
func (s *adminHTTPStore) Follow(context.Context, int64, string, bool) error { return nil }
func (s *adminHTTPStore) SaveChannel(_ context.Context, _ int64, c entity.Channel) (entity.Channel, error) {
	return c, nil
}
func (s *adminHTTPStore) SetPresets(context.Context, []string) error { return nil }
func (s *adminHTTPStore) SetBookmark(context.Context, int64, int64, bool) (entity.BookmarkResult, error) {
	return entity.BookmarkResult{}, nil
}
func (s *adminHTTPStore) SetPostFlags(context.Context, int64, entity.PostFlags) (entity.Post, error) {
	return s.post, nil
}
func (s *adminHTTPStore) IncrementView(context.Context, int64, int64) error { return nil }
func (s *adminHTTPStore) CreateReply(context.Context, int64, int64, int64, int64, int64, string) (entity.Comment, error) {
	return entity.Comment{}, nil
}
func (s *adminHTTPStore) ListReplies(context.Context, int64, int64, community.Cursor, int) ([]entity.Comment, error) {
	return nil, s.repliesErr
}
func (s *adminHTTPStore) AdminListPosts(_ context.Context, filter community.AdminPostFilter) ([]entity.Post, error) {
	s.lastFilter = filter
	return s.adminPosts, nil
}
func (s *adminHTTPStore) AdminUpdatePost(_ context.Context, id int64, update entity.AdminPostUpdate) (entity.Post, error) {
	s.updateCalls++
	s.lastUpdate = update
	if s.updateErr != nil {
		return entity.Post{}, s.updateErr
	}
	if id != s.post.ID {
		return entity.Post{}, community.ErrNotFound
	}
	updated := s.post
	updated.Title = update.Title
	updated.Summary = update.Summary
	updated.Topics = update.Topics
	updated.ContentOrigin = update.Attribution.ContentOrigin
	updated.SourceName = update.Attribution.SourceName
	updated.SourceURL = update.Attribution.SourceURL
	updated.SourcePublishedAt = update.Attribution.SourcePublishedAt
	updated.Status = update.Status
	s.post = updated
	return updated, nil
}

func TestAdminCommunityGovernanceHTTP(t *testing.T) {
	created := time.Date(2026, 12, 20, 8, 0, 0, 0, time.UTC)
	store := &adminHTTPStore{
		httpStore: &httpStore{
			post: entity.Post{
				ID:            9,
				Author:        entity.Author{ID: 7, Username: "demo_player_k", DisplayName: "老K游戏笔记"},
				Title:         "旧标题",
				Content:       "不可在后台改写的完整正文",
				Status:        entity.StatusHidden,
				ContentOrigin: entity.OriginOriginal,
				IsPinned:      true,
				IsFeatured:    true,
				Reactions:     entity.ReactionSummary{Counts: map[entity.ReactionType]int64{}},
				CreatedAt:     created,
				UpdatedAt:     created,
			},
		},
		repliesErr: community.ErrNotFound,
	}
	store.adminPosts = []entity.Post{store.post}

	router := server.Default()
	NewHTTP(community.NewService(store, httpCatalog{}), httpAuthenticator{}, "https://play.example").Register(router)

	perform := func(method, path, who, origin, payload string) *ut.ResponseRecorder {
		headers := []ut.Header{}
		if who != "" {
			headers = append(headers, ut.Header{Key: "Cookie", Value: httpauth.CookieName + "=" + who})
		}
		if origin != "" {
			headers = append(headers, ut.Header{Key: "Origin", Value: origin})
		}
		var body *ut.Body
		if payload != "" {
			body = &ut.Body{Body: bytes.NewBufferString(payload), Len: -1}
		}
		return ut.PerformRequest(router.Engine, method, path, body, headers...)
	}

	assertNoStore := func(t *testing.T, resp *ut.ResponseRecorder, wantCode int, label string) {
		t.Helper()
		if resp.Code != wantCode {
			t.Fatalf("%s: got status %d want %d body=%s", label, resp.Code, wantCode, resp.Body.String())
		}
		if cc := resp.Header().Get("Cache-Control"); cc != "no-store" {
			t.Fatalf("%s: expected Cache-Control: no-store, got %q", label, cc)
		}
	}

	// Auth, Origin, and Cache-Control: no-store across all admin routes and channels?view=manage.
	assertNoStore(t, perform("GET", "/api/admin/community/posts", "", "", ""), 401, "guest admin list")
	assertNoStore(t, perform("GET", "/api/admin/community/posts", "user", "", ""), 403, "user admin list")
	assertNoStore(t, perform("GET", "/api/admin/community/posts/9", "", "", ""), 401, "guest admin get")
	assertNoStore(t, perform("GET", "/api/admin/community/posts/9", "user", "", ""), 403, "user admin get")
	assertNoStore(t, perform("PUT", "/api/admin/community/posts/9", "", "https://play.example", `{}`), 401, "guest admin update")
	assertNoStore(t, perform("PUT", "/api/admin/community/posts/9", "user", "https://play.example", `{}`), 403, "user admin update")
	assertNoStore(t, perform("PUT", "/api/admin/community/posts/9", "admin", "https://evil.example", `{}`), 403, "cross-origin admin update")
	assertNoStore(t, perform("POST", "/api/admin/community/channels", "user", "https://play.example", `{"name":"测试"}`), 403, "user save channel")
	assertNoStore(t, perform("PUT", "/api/admin/community/posts/9/flags", "user", "https://play.example", `{"isPinned":true}`), 403, "user post flags")
	assertNoStore(t, perform("PUT", "/api/admin/community/comments/1/status", "user", "https://play.example", `{"status":"hidden"}`), 403, "user comment status")
	assertNoStore(t, perform("GET", "/api/community/channels?view=manage", "", "", ""), 403, "guest manage channels")
	assertNoStore(t, perform("GET", "/api/community/channels?view=manage", "user", "", ""), 403, "user manage channels")
	assertNoStore(t, perform("GET", "/api/community/channels?view=manage", "admin", "", ""), 200, "admin manage channels")

	// Admin list & get succeed with no-store and never serialize sourceRef or reviewNote.
	listResp := perform("GET", "/api/admin/community/posts?status=hidden&q=%239", "admin", "", "")
	assertNoStore(t, listResp, 200, "admin list")
	if store.lastFilter.ExactID != 9 || store.lastFilter.Status != entity.StatusHidden {
		t.Fatalf("unexpected filter: %+v", store.lastFilter)
	}
	if strings.Contains(listResp.Body.String(), "sourceRef") || strings.Contains(listResp.Body.String(), "reviewNote") {
		t.Fatalf("response leaked internal fields: %s", listResp.Body.String())
	}
	getResp := perform("GET", "/api/admin/community/posts/9", "admin", "", "")
	assertNoStore(t, getResp, 200, "admin get")
	if !strings.Contains(getResp.Body.String(), "不可在后台改写的完整正文") {
		t.Fatalf("admin get missing full read-only body: %s", getResp.Body.String())
	}

	// Reject disallowed unknown fields and invalid values with zero store writes.
	badPayloads := []string{
		`{"title":"新标题","summary":"","topics":[],"contentOrigin":"original","sourceName":"","sourceUrl":"","status":"published","content":"hack"}`,
		`{"title":"新标题","summary":"","topics":[],"contentOrigin":"original","sourceName":"","sourceUrl":"","status":"published","channelKeys":["game:1"]}`,
		`{"title":"新标题","summary":"","topics":[],"contentOrigin":"original","sourceName":"","sourceUrl":"","status":"published","isPinned":false}`,
		`{"title":"新标题","summary":"","topics":[],"contentOrigin":"original","sourceName":"","sourceUrl":"","status":"published","isFeatured":false}`,
		`{"title":"新标题","summary":"","topics":[],"contentOrigin":"original","sourceName":"","sourceUrl":"","status":"published","reviewNote":"note"}`,
		`{"title":"新标题","summary":"","topics":[],"contentOrigin":"original","sourceName":"","sourceUrl":"","status":"published","sourceRef":"ref"}`,
		`{"title":"新标题","summary":"","topics":[],"contentOrigin":"repost","sourceName":"Steam","sourceUrl":"http://steamcommunity.com/app/1","status":"published"}`,
		`{"title":"新标题","summary":"","topics":[],"contentOrigin":"repost","sourceName":"Steam","sourceUrl":"javascript:alert(1)","status":"published"}`,
		`{"title":"新标题","summary":"","topics":[],"contentOrigin":"original","sourceName":"Steam","sourceUrl":"","status":"published"}`,
		`{"title":"新标题","summary":"","topics":[],"contentOrigin":"repost","sourceName":"Steam","sourceUrl":"","sourcePublishedAt":"2024-99-99","status":"published"}`,
		`{"title":"新标题","summary":"` + strings.Repeat("摘", 301) + `","topics":[],"contentOrigin":"original","sourceName":"","sourceUrl":"","status":"published"}`,
	}
	for i, payload := range badPayloads {
		resp := perform("PUT", "/api/admin/community/posts/9", "admin", "https://play.example", payload)
		assertNoStore(t, resp, 400, "bad payload")
		if store.updateCalls != 0 {
			t.Fatalf("bad payload #%d mutated store", i)
		}
	}

	// Valid repost omitting optional sourceUrl and sourcePublishedAt succeeds and preserves untouched fields.
	okPayload := `{"title":"精选拟题","summary":"清晰摘要","topics":["游戏评测"],"contentOrigin":"repost","sourceName":"Steam 玩家原评","sourceUrl":"","status":"published"}`
	okResp := perform("PUT", "/api/admin/community/posts/9", "admin", "https://play.example", okPayload)
	assertNoStore(t, okResp, 200, "valid admin update")
	if store.post.Author.ID != 7 || !store.post.CreatedAt.Equal(created) || store.post.Content != "不可在后台改写的完整正文" || !store.post.IsPinned || !store.post.IsFeatured {
		t.Fatalf("untouched fields mutated: %+v", store.post)
	}
	if strings.Contains(okResp.Body.String(), "sourceRef") || strings.Contains(okResp.Body.String(), "reviewNote") {
		t.Fatalf("update response leaked internal fields: %s", okResp.Body.String())
	}

	// Missing / deleted post returns 404; deadline exceeded returns 504.
	assertNoStore(t, perform("PUT", "/api/admin/community/posts/999", "admin", "https://play.example", okPayload), 404, "missing post")
	store.updateErr = context.DeadlineExceeded
	assertNoStore(t, perform("PUT", "/api/admin/community/posts/9", "admin", "https://play.example", okPayload), 504, "deadline exceeded")

	// ListReplies on hidden post or hidden root returns HTTP 404.
	repliesResp := perform("GET", "/api/community/posts/9/comments?rootId=10", "", "", "")
	if repliesResp.Code != 404 {
		t.Fatalf("expected 404 for hidden post L2 replies, got %d body=%s", repliesResp.Code, repliesResp.Body.String())
	}
}
