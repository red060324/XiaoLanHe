package usecase

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/red060324/XiaoLanHe/internal/community/entity"
	"github.com/red060324/XiaoLanHe/internal/platform/auth"
)

var (
	ErrInvalidInput       = errors.New("invalid community input")
	ErrUnauthenticated    = auth.ErrUnauthenticated
	ErrForbidden          = errors.New("community forbidden")
	ErrNotFound           = errors.New("community content not found")
	ErrChannelUnavailable = errors.New("community channel unavailable")
	ErrGameNotFound       = errors.New("community game not found")
)

type Cursor struct {
	CreatedAt time.Time
	ID        int64
}

type PostFilter struct {
	ChannelKey   string
	FeaturedOnly bool
	GameID       int64
	Cursor       Cursor
	Offset       int
	Limit        int
	ViewerID     int64
	Query        string
	Topic        string
	Sort         entity.SortMode
	Bookmarked   bool
}

type AdminPostFilter struct {
	Status        entity.Status
	ContentOrigin entity.ContentOrigin
	ChannelKey    string
	Query         string
	ExactID       int64
	Cursor        Cursor
	Offset        int
	Limit         int
}

type CommentFilter struct {
	PostID int64
	RootID int64
	Cursor Cursor
	Limit  int
}

// V2Store is an optional Store extension providing v2 community capabilities.
type V2Store interface {
	SetBookmark(ctx context.Context, postID, userID int64, active bool) (entity.BookmarkResult, error)
	SetPostFlags(ctx context.Context, postID int64, flags entity.PostFlags) (entity.Post, error)
	IncrementView(ctx context.Context, postID, viewerID int64) error
	CreateReply(ctx context.Context, postID, authorID, rootID, replyToCommentID, replyToUserID int64, content string) (entity.Comment, error)
	ListReplies(ctx context.Context, postID, rootID int64, cursor Cursor, limit int) ([]entity.Comment, error)
}

// AdminStore is an optional Store extension providing admin governance reads and curation edits.
type AdminStore interface {
	AdminListPosts(ctx context.Context, filter AdminPostFilter) ([]entity.Post, error)
	AdminUpdatePost(ctx context.Context, id int64, update entity.AdminPostUpdate) (entity.Post, error)
}

// ImportStore is an optional Store extension used by ingestion tools for non-deleted
// deduplication and structured attribution persistence.
type ImportStore interface {
	ListImportDedupKeys(ctx context.Context, gameID int64) (sourceRefs map[string]bool, titles map[string]bool, err error)
	CreateImportedPost(ctx context.Context, authorID int64, draft entity.PostDraft, meta entity.ImportPostMeta) (entity.Post, error)
}

type Store interface {
	Directory
	ListPosts(context.Context, PostFilter) ([]entity.Post, error)
	GetPost(context.Context, int64, int64, bool) (entity.Post, error)
	CreatePost(context.Context, int64, entity.PostDraft) (entity.Post, error)
	UpdatePost(context.Context, int64, int64, entity.PostDraft) (entity.Post, error)
	DeletePost(context.Context, int64) error
	ModeratePost(context.Context, int64, entity.Status) (entity.Post, error)
	ListComments(context.Context, CommentFilter) ([]entity.Comment, error)
	GetComment(context.Context, int64, bool) (entity.Comment, error)
	CreateComment(context.Context, int64, int64, string) (entity.Comment, error)
	UpdateComment(context.Context, int64, string) (entity.Comment, error)
	DeleteComment(context.Context, int64) error
	ModerateComment(context.Context, int64, entity.Status) (entity.Comment, error)
	SetReaction(context.Context, int64, int64, entity.ReactionType, bool) (entity.ReactionSummary, error)
}

type Catalog interface {
	GameExists(context.Context, int64) (bool, error)
}

type Service struct {
	store        Store
	catalog      Catalog
	cache        RecommendCache
	enqueuer     EmbeddingEnqueuer
	recommendCfg entity.RecommendConfig
}

func NewService(store Store, catalog Catalog) *Service {
	return &Service{
		store:        store,
		catalog:      catalog,
		recommendCfg: entity.DefaultRecommendConfig(),
	}
}

func (s *Service) WithRecommendCache(cache RecommendCache) *Service {
	s.cache = cache
	return s
}

func (s *Service) WithEmbeddingEnqueuer(enqueuer EmbeddingEnqueuer) *Service {
	s.enqueuer = enqueuer
	return s
}

func (s *Service) WithRecommendConfig(cfg entity.RecommendConfig) *Service {
	s.recommendCfg = cfg
	return s
}

type ListPostsInput struct {
	ChannelKey       string
	FeaturedOnly     bool
	GameID, ViewerID int64
	Cursor           string
	Query            string
	Topic            string
	Sort             string
	Bookmarked       bool
	Limit            int
}

type AdminListPostsInput struct {
	Status        string
	ContentOrigin string
	ChannelKey    string
	Query         string
	Cursor        string
	Limit         int
}

type PostPage struct {
	Items      []entity.Post
	NextCursor string
}

func (s *Service) ListPosts(ctx context.Context, in ListPostsInput) (PostPage, error) {
	if in.GameID > 0 {
		key := entity.GameKey(in.GameID)
		if in.ChannelKey != "" && in.ChannelKey != key {
			return PostPage{}, ErrInvalidInput
		}
		in.ChannelKey = key
	}
	if in.ChannelKey != "" {
		if _, _, err := entity.ParseChannel(in.ChannelKey); err != nil {
			return PostPage{}, ErrInvalidInput
		}
	}
	query := strings.TrimSpace(in.Query)
	topic := strings.TrimSpace(in.Topic)
	if topic != "" {
		normalizedTopic, topicErr := entity.NormalizeTopic(topic)
		if topicErr != nil {
			return PostPage{}, ErrInvalidInput
		}
		topic = normalizedTopic
	}
	sortMode, sortErr := entity.ParseSortMode(in.Sort)
	if sortErr != nil {
		return PostPage{}, ErrInvalidInput
	}
	if in.Bookmarked && in.ViewerID <= 0 {
		return PostPage{}, ErrUnauthenticated
	}
	if in.GameID < 0 || in.ViewerID < 0 || utf8.RuneCountInString(query) > 100 {
		return PostPage{}, ErrInvalidInput
	}
	limit := in.Limit
	if limit == 0 {
		limit = 20
	}
	if limit < 1 || limit > 50 {
		return PostPage{}, ErrInvalidInput
	}
	if sortMode == entity.SortRecommend && !in.Bookmarked {
		return s.recommendPosts(ctx, in, limit, topic, query)
	}
	return s.listStandardPosts(ctx, in, sortMode, limit, topic, query)
}

func (s *Service) listStandardPosts(ctx context.Context, in ListPostsInput, sortMode entity.SortMode, limit int, topic, query string) (PostPage, error) {
	filter := PostFilter{
		ChannelKey:   in.ChannelKey,
		FeaturedOnly: in.FeaturedOnly,
		GameID:       in.GameID,
		Limit:        limit + 1,
		ViewerID:     in.ViewerID,
		Query:        query,
		Topic:        topic,
		Sort:         sortMode,
		Bookmarked:   in.Bookmarked,
	}
	useOffset := sortMode == entity.SortHot || sortMode == entity.SortFeatured || in.Bookmarked || query != ""
	if useOffset {
		offset, err := decodeOffsetCursor(in.Cursor)
		if err != nil {
			return PostPage{}, ErrInvalidInput
		}
		filter.Offset = offset
	} else {
		cursor, _, err := pageInput(in.Cursor, limit)
		if err != nil {
			return PostPage{}, ErrInvalidInput
		}
		filter.Cursor = cursor
	}
	items, err := s.store.ListPosts(ctx, filter)
	if err != nil {
		return PostPage{}, err
	}
	result := PostPage{Items: items}
	if len(items) > limit {
		result.Items = items[:limit]
		if useOffset {
			result.NextCursor = encodeOffsetCursor(filter.Offset + limit)
		} else {
			last := result.Items[len(result.Items)-1]
			result.NextCursor = encodeCursor(last.CreatedAt, last.ID)
		}
	}
	return result, nil
}

func (s *Service) AdminListPosts(ctx context.Context, principal auth.Principal, in AdminListPostsInput) (PostPage, error) {
	if !principal.IsAdmin() {
		return PostPage{}, ErrForbidden
	}
	adminStore, ok := s.store.(AdminStore)
	if !ok {
		return PostPage{}, ErrInvalidInput
	}
	var status entity.Status
	rawStatus := strings.ToLower(strings.TrimSpace(in.Status))
	if rawStatus != "" && rawStatus != "all" {
		parsed, err := entity.ParseModerationStatus(rawStatus)
		if err != nil {
			return PostPage{}, ErrInvalidInput
		}
		status = parsed
	}
	var origin entity.ContentOrigin
	if strings.TrimSpace(in.ContentOrigin) != "" {
		parsed, err := entity.ParseContentOrigin(in.ContentOrigin)
		if err != nil {
			return PostPage{}, ErrInvalidInput
		}
		origin = parsed
	}
	channelKey := strings.TrimSpace(in.ChannelKey)
	if channelKey != "" {
		if _, _, err := entity.ParseChannel(channelKey); err != nil {
			return PostPage{}, ErrInvalidInput
		}
	}
	query := strings.TrimSpace(in.Query)
	if utf8.RuneCountInString(query) > 100 {
		return PostPage{}, ErrInvalidInput
	}
	limit := in.Limit
	if limit == 0 {
		limit = 20
	}
	if limit < 1 || limit > 50 {
		return PostPage{}, ErrInvalidInput
	}
	filter := AdminPostFilter{
		Status:        status,
		ContentOrigin: origin,
		ChannelKey:    channelKey,
		Query:         query,
		ExactID:       parseExactPostID(query),
		Limit:         limit + 1,
	}
	useOffset := query != ""
	if useOffset {
		offset, err := decodeOffsetCursor(in.Cursor)
		if err != nil {
			return PostPage{}, ErrInvalidInput
		}
		filter.Offset = offset
	} else {
		cursor, _, err := pageInput(in.Cursor, limit)
		if err != nil {
			return PostPage{}, ErrInvalidInput
		}
		filter.Cursor = cursor
	}
	items, err := adminStore.AdminListPosts(ctx, filter)
	if err != nil {
		return PostPage{}, err
	}
	result := PostPage{Items: items}
	if len(items) > limit {
		result.Items = items[:limit]
		if useOffset {
			result.NextCursor = encodeOffsetCursor(filter.Offset + limit)
		} else {
			last := result.Items[len(result.Items)-1]
			result.NextCursor = encodeCursor(last.CreatedAt, last.ID)
		}
	}
	return result, nil
}

func (s *Service) AdminGetPost(ctx context.Context, principal auth.Principal, id int64) (entity.Post, error) {
	if !principal.IsAdmin() {
		return entity.Post{}, ErrForbidden
	}
	if id <= 0 {
		return entity.Post{}, ErrNotFound
	}
	return s.store.GetPost(ctx, id, principal.UserID, true)
}

func (s *Service) AdminUpdatePost(ctx context.Context, principal auth.Principal, id int64, update entity.AdminPostUpdate) (entity.Post, error) {
	if !principal.IsAdmin() {
		return entity.Post{}, ErrForbidden
	}
	if id <= 0 {
		return entity.Post{}, ErrNotFound
	}
	adminStore, ok := s.store.(AdminStore)
	if !ok {
		return entity.Post{}, ErrInvalidInput
	}
	normalized, err := update.Normalize()
	if err != nil {
		return entity.Post{}, ErrInvalidInput
	}
	post, err := adminStore.AdminUpdatePost(ctx, id, normalized)
	if err != nil {
		return entity.Post{}, err
	}
	if post.Status == entity.StatusPublished && s.enqueuer != nil {
		s.enqueuer.Enqueue(post.ID)
	}
	return post, nil
}

func parseExactPostID(query string) int64 {
	trimmed := strings.TrimSpace(query)
	if trimmed == "" {
		return 0
	}
	trimmed = strings.TrimPrefix(trimmed, "#")
	trimmed = strings.TrimPrefix(trimmed, "＃")
	trimmed = strings.TrimSpace(trimmed)
	if trimmed == "" {
		return 0
	}
	for _, r := range trimmed {
		if r < '0' || r > '9' {
			return 0
		}
	}
	id, err := strconv.ParseInt(trimmed, 10, 64)
	if err != nil || id <= 0 {
		return 0
	}
	return id
}

func (s *Service) GetPost(ctx context.Context, id, viewerID int64) (entity.Post, error) {
	if id <= 0 || viewerID < 0 {
		return entity.Post{}, ErrInvalidInput
	}
	return s.store.GetPost(ctx, id, viewerID, false)
}

func (s *Service) CreatePost(ctx context.Context, principal auth.Principal, draft entity.PostDraft) (entity.Post, error) {
	if principal.UserID <= 0 {
		return entity.Post{}, ErrUnauthenticated
	}
	draft, err := draft.Normalize()
	if err != nil {
		return entity.Post{}, ErrInvalidInput
	}
	if err := s.validateGame(ctx, draft.GameID); err != nil {
		return entity.Post{}, err
	}
	post, err := s.store.CreatePost(ctx, principal.UserID, draft)
	if err != nil {
		return entity.Post{}, err
	}
	if s.enqueuer != nil {
		s.enqueuer.Enqueue(post.ID)
	}
	if s.cache != nil {
		s.cache.InvalidateUserProfile(ctx, principal.UserID)
	}
	return post, nil
}

func (s *Service) UpdatePost(ctx context.Context, principal auth.Principal, id int64, draft entity.PostDraft) (entity.Post, error) {
	if principal.UserID <= 0 {
		return entity.Post{}, ErrUnauthenticated
	}
	if id <= 0 {
		return entity.Post{}, ErrNotFound
	}
	current, err := s.store.GetPost(ctx, id, principal.UserID, true)
	if err != nil {
		return entity.Post{}, err
	}
	if current.Author.ID != principal.UserID {
		return entity.Post{}, ErrForbidden
	}
	draft, err = draft.Normalize()
	if err != nil {
		return entity.Post{}, ErrInvalidInput
	}
	if err := s.validateGame(ctx, draft.GameID); err != nil {
		return entity.Post{}, err
	}
	post, err := s.store.UpdatePost(ctx, id, principal.UserID, draft)
	if err != nil {
		return entity.Post{}, err
	}
	if s.enqueuer != nil {
		s.enqueuer.Enqueue(post.ID)
	}
	return post, nil
}

func (s *Service) DeletePost(ctx context.Context, principal auth.Principal, id int64) error {
	if principal.UserID <= 0 {
		return ErrUnauthenticated
	}
	current, err := s.store.GetPost(ctx, id, principal.UserID, true)
	if err != nil {
		return err
	}
	if current.Author.ID != principal.UserID {
		return ErrForbidden
	}
	return s.store.DeletePost(ctx, id)
}

func (s *Service) ModeratePost(ctx context.Context, principal auth.Principal, id int64, value string) (entity.Post, error) {
	if !principal.IsAdmin() {
		return entity.Post{}, ErrForbidden
	}
	status, err := entity.ParseModerationStatus(value)
	if err != nil {
		return entity.Post{}, ErrInvalidInput
	}
	if id <= 0 {
		return entity.Post{}, ErrNotFound
	}
	post, err := s.store.ModeratePost(ctx, id, status)
	if err != nil {
		return entity.Post{}, err
	}
	if post.Status == entity.StatusPublished && s.enqueuer != nil {
		s.enqueuer.Enqueue(post.ID)
	}
	return post, nil
}

type ListCommentsInput struct {
	PostID int64
	RootID int64
	Cursor string
	Limit  int
}

type CommentPage struct {
	Items      []entity.Comment
	NextCursor string
}

func (s *Service) ListComments(ctx context.Context, in ListCommentsInput) (CommentPage, error) {
	if in.PostID <= 0 || in.RootID < 0 {
		return CommentPage{}, ErrNotFound
	}
	cursor, limit, err := pageInput(in.Cursor, in.Limit)
	if err != nil {
		return CommentPage{}, ErrInvalidInput
	}
	var items []entity.Comment
	if in.RootID > 0 {
		v2, ok := s.store.(V2Store)
		if !ok {
			return CommentPage{Items: []entity.Comment{}}, nil
		}
		items, err = v2.ListReplies(ctx, in.PostID, in.RootID, cursor, limit+1)
	} else {
		items, err = s.store.ListComments(ctx, CommentFilter{PostID: in.PostID, Cursor: cursor, Limit: limit + 1})
	}
	if err != nil {
		return CommentPage{}, err
	}
	result := CommentPage{Items: items}
	if len(items) > limit {
		result.Items = items[:limit]
		last := result.Items[len(result.Items)-1]
		result.NextCursor = encodeCursor(last.CreatedAt, last.ID)
	}
	return result, nil
}

func (s *Service) CreateComment(ctx context.Context, principal auth.Principal, postID int64, content string) (entity.Comment, error) {
	return s.CreateCommentWithReply(ctx, principal, postID, content, 0, 0)
}

func (s *Service) CreateCommentWithReply(ctx context.Context, principal auth.Principal, postID int64, content string, rootID, replyToCommentID int64) (entity.Comment, error) {
	if principal.UserID <= 0 {
		return entity.Comment{}, ErrUnauthenticated
	}
	if postID <= 0 {
		return entity.Comment{}, ErrNotFound
	}
	if rootID < 0 || replyToCommentID < 0 {
		return entity.Comment{}, ErrInvalidInput
	}
	content, err := entity.NormalizeComment(content)
	if err != nil {
		return entity.Comment{}, ErrInvalidInput
	}
	if _, err := s.store.GetPost(ctx, postID, principal.UserID, false); err != nil {
		return entity.Comment{}, err
	}
	var resolvedRootID, resolvedReplyToID, resolvedReplyToUserID int64
	if replyToCommentID > 0 {
		target, err := s.store.GetComment(ctx, replyToCommentID, false)
		if err != nil {
			return entity.Comment{}, err
		}
		if target.PostID != postID {
			return entity.Comment{}, ErrInvalidInput
		}
		if target.RootID > 0 {
			resolvedRootID = target.RootID
		} else {
			resolvedRootID = target.ID
		}
		if rootID > 0 && rootID != resolvedRootID {
			return entity.Comment{}, ErrInvalidInput
		}
		resolvedReplyToID = target.ID
		resolvedReplyToUserID = target.Author.ID
	} else if rootID > 0 {
		root, err := s.store.GetComment(ctx, rootID, false)
		if err != nil {
			return entity.Comment{}, err
		}
		if root.PostID != postID || root.RootID != 0 {
			return entity.Comment{}, ErrInvalidInput
		}
		resolvedRootID = root.ID
		resolvedReplyToID = root.ID
		resolvedReplyToUserID = root.Author.ID
	}

	var comment entity.Comment
	if resolvedRootID > 0 {
		v2, ok := s.store.(V2Store)
		if !ok {
			return entity.Comment{}, ErrInvalidInput
		}
		comment, err = v2.CreateReply(ctx, postID, principal.UserID, resolvedRootID, resolvedReplyToID, resolvedReplyToUserID, content)
	} else {
		comment, err = s.store.CreateComment(ctx, postID, principal.UserID, content)
	}
	if err != nil {
		return entity.Comment{}, err
	}
	if s.cache != nil {
		s.cache.InvalidateUserProfile(ctx, principal.UserID)
	}
	return comment, nil
}

func (s *Service) UpdateComment(ctx context.Context, principal auth.Principal, id int64, content string) (entity.Comment, error) {
	if principal.UserID <= 0 {
		return entity.Comment{}, ErrUnauthenticated
	}
	current, err := s.store.GetComment(ctx, id, true)
	if err != nil {
		return entity.Comment{}, err
	}
	if current.Author.ID != principal.UserID {
		return entity.Comment{}, ErrForbidden
	}
	content, err = entity.NormalizeComment(content)
	if err != nil {
		return entity.Comment{}, ErrInvalidInput
	}
	return s.store.UpdateComment(ctx, id, content)
}

func (s *Service) DeleteComment(ctx context.Context, principal auth.Principal, id int64) error {
	if principal.UserID <= 0 {
		return ErrUnauthenticated
	}
	current, err := s.store.GetComment(ctx, id, true)
	if err != nil {
		return err
	}
	if current.Author.ID != principal.UserID {
		return ErrForbidden
	}
	return s.store.DeleteComment(ctx, id)
}

func (s *Service) ModerateComment(ctx context.Context, principal auth.Principal, id int64, value string) (entity.Comment, error) {
	if !principal.IsAdmin() {
		return entity.Comment{}, ErrForbidden
	}
	status, err := entity.ParseModerationStatus(value)
	if err != nil {
		return entity.Comment{}, ErrInvalidInput
	}
	if id <= 0 {
		return entity.Comment{}, ErrNotFound
	}
	return s.store.ModerateComment(ctx, id, status)
}

func (s *Service) SetReaction(ctx context.Context, principal auth.Principal, postID int64, value string, active bool) (entity.ReactionSummary, error) {
	if principal.UserID <= 0 {
		return entity.ReactionSummary{}, ErrUnauthenticated
	}
	reaction, err := entity.ParseReaction(value)
	if err != nil {
		return entity.ReactionSummary{}, ErrInvalidInput
	}
	if postID <= 0 {
		return entity.ReactionSummary{}, ErrNotFound
	}
	if _, err := s.store.GetPost(ctx, postID, principal.UserID, false); err != nil {
		return entity.ReactionSummary{}, err
	}
	summary, err := s.store.SetReaction(ctx, postID, principal.UserID, reaction, active)
	if err != nil {
		return entity.ReactionSummary{}, err
	}
	if s.cache != nil {
		s.cache.InvalidateUserProfile(ctx, principal.UserID)
	}
	return summary, nil
}

func (s *Service) SetBookmark(ctx context.Context, principal auth.Principal, postID int64, active bool) (entity.BookmarkResult, error) {
	if principal.UserID <= 0 {
		return entity.BookmarkResult{}, ErrUnauthenticated
	}
	if postID <= 0 {
		return entity.BookmarkResult{}, ErrNotFound
	}
	v2, ok := s.store.(V2Store)
	if !ok {
		return entity.BookmarkResult{}, ErrInvalidInput
	}
	res, err := v2.SetBookmark(ctx, postID, principal.UserID, active)
	if err != nil {
		return entity.BookmarkResult{}, err
	}
	if s.cache != nil {
		s.cache.InvalidateUserProfile(ctx, principal.UserID)
	}
	return res, nil
}

func (s *Service) SetPostFlags(ctx context.Context, principal auth.Principal, postID int64, flags entity.PostFlags) (entity.Post, error) {
	if !principal.IsAdmin() {
		return entity.Post{}, ErrForbidden
	}
	if postID <= 0 {
		return entity.Post{}, ErrNotFound
	}
	if flags.IsPinned == nil && flags.IsFeatured == nil {
		return entity.Post{}, ErrInvalidInput
	}
	v2, ok := s.store.(V2Store)
	if !ok {
		return entity.Post{}, ErrInvalidInput
	}
	return v2.SetPostFlags(ctx, postID, flags)
}

func (s *Service) RecordView(ctx context.Context, postID, viewerID int64, viewerKey string) error {
	if postID <= 0 {
		return ErrNotFound
	}
	v2, ok := s.store.(V2Store)
	if !ok {
		return nil
	}
	if viewerID > 0 && s.cache != nil {
		s.cache.MarkSeenPostIDs(ctx, viewerID, []int64{postID}, seenPostsCacheTTL)
	}
	if s.cache != nil && !s.cache.AcquireViewDedup(ctx, postID, viewerKey, viewDedupCacheTTL) {
		return nil
	}
	return v2.IncrementView(ctx, postID, viewerID)
}

func (s *Service) validateGame(ctx context.Context, gameID int64) error {
	if gameID == 0 {
		return nil
	}
	exists, err := s.catalog.GameExists(ctx, gameID)
	if err != nil {
		return err
	}
	if !exists {
		return ErrGameNotFound
	}
	return nil
}

func pageInput(value string, limit int) (Cursor, int, error) {
	if limit == 0 {
		limit = 20
	}
	if limit < 1 || limit > 50 {
		return Cursor{}, 0, ErrInvalidInput
	}
	if value == "" {
		return Cursor{}, limit, nil
	}
	decoded, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return Cursor{}, 0, ErrInvalidInput
	}
	parts := strings.Split(string(decoded), ":")
	if len(parts) != 2 {
		return Cursor{}, 0, ErrInvalidInput
	}
	micros, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || micros <= 0 {
		return Cursor{}, 0, ErrInvalidInput
	}
	id, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || id <= 0 {
		return Cursor{}, 0, ErrInvalidInput
	}
	return Cursor{CreatedAt: time.UnixMicro(micros).UTC(), ID: id}, limit, nil
}

func encodeCursor(createdAt time.Time, id int64) string {
	value := fmt.Sprintf("%d:%d", createdAt.UnixMicro(), id)
	return base64.RawURLEncoding.EncodeToString([]byte(value))
}
