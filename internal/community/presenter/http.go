package presenter

import (
	"strconv"
	"time"

	"github.com/red060324/XiaoLanHe/internal/community/entity"
	community "github.com/red060324/XiaoLanHe/internal/community/usecase"
)

type PostRequest struct {
	GameID      *string  `json:"gameId"`
	ChannelKeys []string `json:"channelKeys"`
	Title       string   `json:"title"`
	Content     string   `json:"content"`
	Topics      []string `json:"topics,omitempty"`
}

func (r PostRequest) Draft() (entity.PostDraft, error) {
	var gameID int64
	var err error
	if r.GameID != nil {
		gameID, err = OptionalID(*r.GameID)
	}
	if err != nil {
		return entity.PostDraft{}, err
	}
	return entity.PostDraft{GameID: gameID, GameSpecified: r.GameID != nil, ChannelKeys: r.ChannelKeys, Title: r.Title, Content: r.Content, Topics: r.Topics}, nil
}

// AdminPostUpdateRequest strictly accepts only U6-approved governance fields.
// Paired with httpx.DecodeJSON (DisallowUnknownFields), requests attempting to
// supply content, channelKeys, isPinned, isFeatured, reviewNote, or sourceRef
// are deterministically rejected with HTTP 400.
type AdminPostUpdateRequest struct {
	Title             string   `json:"title"`
	Summary           string   `json:"summary"`
	Topics            []string `json:"topics"`
	ContentOrigin     string   `json:"contentOrigin"`
	SourceName        string   `json:"sourceName"`
	SourceURL         string   `json:"sourceUrl"`
	SourcePublishedAt *string  `json:"sourcePublishedAt"`
	Status            string   `json:"status"`
}

func (r AdminPostUpdateRequest) Update() entity.AdminPostUpdate {
	return entity.AdminPostUpdate{
		Title:   r.Title,
		Summary: r.Summary,
		Topics:  r.Topics,
		Attribution: entity.PostAttribution{
			ContentOrigin:     entity.ContentOrigin(r.ContentOrigin),
			SourceName:        r.SourceName,
			SourceURL:         r.SourceURL,
			SourcePublishedAt: r.SourcePublishedAt,
		},
		Status: entity.Status(r.Status),
	}
}

type CommentRequest struct {
	Content          string `json:"content"`
	RootID           string `json:"rootId,omitempty"`
	ReplyToCommentID string `json:"replyToCommentId,omitempty"`
}

type PostFlagsRequest struct {
	IsPinned   *bool `json:"isPinned,omitempty"`
	IsFeatured *bool `json:"isFeatured,omitempty"`
}

type BookmarkResponse struct {
	Bookmarked    bool  `json:"bookmarked"`
	BookmarkCount int64 `json:"bookmarkCount"`
}

type StatusRequest struct {
	Status string `json:"status"`
}

type AuthorResponse struct {
	ID          string `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
}

type GameResponse struct {
	ID   string `json:"id"`
	Slug string `json:"slug"`
	Name string `json:"name"`
}

type PostResponse struct {
	Channels          []entity.Channel `json:"channels"`
	ID                string           `json:"id"`
	Title             string           `json:"title"`
	Summary           string           `json:"summary,omitempty"`
	Content           string           `json:"content"`
	Topics            []string         `json:"topics"`
	ContentOrigin     string           `json:"contentOrigin"`
	SourceName        string           `json:"sourceName,omitempty"`
	SourceURL         string           `json:"sourceUrl,omitempty"`
	SourcePublishedAt string           `json:"sourcePublishedAt,omitempty"`
	Status            string           `json:"status"`
	Author            AuthorResponse   `json:"author"`
	Game              *GameResponse    `json:"game,omitempty"`
	ViewCount         int64            `json:"viewCount"`
	CommentCount      int64            `json:"commentCount"`
	BookmarkCount     int64            `json:"bookmarkCount"`
	ViewerBookmarked  bool             `json:"viewerBookmarked"`
	IsPinned          bool             `json:"isPinned"`
	IsFeatured        bool             `json:"isFeatured"`
	HotScore          float64          `json:"hotScore"`
	ReactionCounts    map[string]int64 `json:"reactionCounts"`
	ViewerReactions   []string         `json:"viewerReactions"`
	CreatedAt         string           `json:"createdAt"`
	UpdatedAt         string           `json:"updatedAt"`
}

type CommentResponse struct {
	ID               string            `json:"id"`
	PostID           string            `json:"postId"`
	RootID           string            `json:"rootId,omitempty"`
	ReplyToCommentID string            `json:"replyToCommentId,omitempty"`
	ReplyToUser      *AuthorResponse   `json:"replyToUser,omitempty"`
	Content          string            `json:"content"`
	Status           string            `json:"status"`
	Author           AuthorResponse    `json:"author"`
	ReplyCount       int64             `json:"replyCount,omitempty"`
	Replies          []CommentResponse `json:"replies,omitempty"`
	CreatedAt        string            `json:"createdAt"`
	UpdatedAt        string            `json:"updatedAt"`
}

type ReactionResponse struct {
	ReactionCounts  map[string]int64 `json:"reactionCounts"`
	ViewerReactions []string         `json:"viewerReactions"`
}

func PresentPost(post entity.Post) PostResponse {
	topics := make([]string, len(post.Topics))
	copy(topics, post.Topics)
	origin := post.ContentOrigin
	if origin == "" {
		origin = entity.OriginOriginal
	}
	sourcePubAt := ""
	if post.SourcePublishedAt != nil {
		sourcePubAt = *post.SourcePublishedAt
	}
	result := PostResponse{
		Channels:          append([]entity.Channel{}, post.Channels...),
		ID:                strconv.FormatInt(post.ID, 10),
		Title:             post.Title,
		Summary:           post.Summary,
		Content:           post.Content,
		Topics:            topics,
		ContentOrigin:     string(origin),
		SourceName:        post.SourceName,
		SourceURL:         post.SourceURL,
		SourcePublishedAt: sourcePubAt,
		Status:            string(post.Status),
		Author:            presentAuthor(post.Author),
		ViewCount:         post.ViewCount,
		CommentCount:      post.CommentCount,
		BookmarkCount:     post.BookmarkCount,
		ViewerBookmarked:  post.ViewerBookmarked,
		IsPinned:          post.IsPinned,
		IsFeatured:        post.IsFeatured,
		HotScore:          post.HotScore,
		CreatedAt:         formatTime(post.CreatedAt),
		UpdatedAt:         formatTime(post.UpdatedAt),
	}
	if post.Game != nil {
		result.Game = &GameResponse{ID: strconv.FormatInt(post.Game.ID, 10), Slug: post.Game.Slug, Name: post.Game.Name}
	}
	result.ReactionCounts, result.ViewerReactions = presentReactions(post.Reactions)
	return result
}

func PresentPosts(page community.PostPage) map[string]any {
	items := make([]PostResponse, len(page.Items))
	for i := range page.Items {
		items[i] = PresentPost(page.Items[i])
	}
	return map[string]any{"items": items, "nextCursor": page.NextCursor}
}

func PresentComment(comment entity.Comment) CommentResponse {
	res := CommentResponse{
		ID: strconv.FormatInt(comment.ID, 10), PostID: strconv.FormatInt(comment.PostID, 10),
		Content: comment.Content, Status: string(comment.Status), Author: presentAuthor(comment.Author),
		ReplyCount: comment.ReplyCount, CreatedAt: formatTime(comment.CreatedAt), UpdatedAt: formatTime(comment.UpdatedAt),
	}
	if comment.RootID > 0 {
		res.RootID = strconv.FormatInt(comment.RootID, 10)
	}
	if comment.ReplyToCommentID > 0 {
		res.ReplyToCommentID = strconv.FormatInt(comment.ReplyToCommentID, 10)
	}
	if comment.ReplyToUser != nil {
		replyUser := presentAuthor(*comment.ReplyToUser)
		res.ReplyToUser = &replyUser
	}
	if len(comment.Replies) > 0 {
		res.Replies = make([]CommentResponse, len(comment.Replies))
		for i := range comment.Replies {
			res.Replies[i] = PresentComment(comment.Replies[i])
		}
	}
	return res
}

func PresentBookmark(res entity.BookmarkResult) BookmarkResponse {
	return BookmarkResponse{Bookmarked: res.Bookmarked, BookmarkCount: res.BookmarkCount}
}

func PresentComments(page community.CommentPage) map[string]any {
	items := make([]CommentResponse, len(page.Items))
	for i := range page.Items {
		items[i] = PresentComment(page.Items[i])
	}
	return map[string]any{"items": items, "nextCursor": page.NextCursor}
}

func PresentReaction(summary entity.ReactionSummary) ReactionResponse {
	counts, viewer := presentReactions(summary)
	return ReactionResponse{ReactionCounts: counts, ViewerReactions: viewer}
}

func RequiredID(value string) (int64, error) {
	id, err := strconv.ParseInt(value, 10, 64)
	if err != nil || id <= 0 {
		return 0, community.ErrInvalidInput
	}
	return id, nil
}

func OptionalID(value string) (int64, error) {
	if value == "" {
		return 0, nil
	}
	return RequiredID(value)
}

func Limit(value string) (int, error) {
	if value == "" {
		return 0, nil
	}
	limit, err := strconv.Atoi(value)
	if err != nil {
		return 0, community.ErrInvalidInput
	}
	return limit, nil
}

func presentAuthor(author entity.Author) AuthorResponse {
	return AuthorResponse{ID: strconv.FormatInt(author.ID, 10), Username: author.Username, DisplayName: author.DisplayName}
}

func presentReactions(summary entity.ReactionSummary) (map[string]int64, []string) {
	counts := map[string]int64{
		string(entity.ReactionLike): summary.Counts[entity.ReactionLike], string(entity.ReactionHelpful): summary.Counts[entity.ReactionHelpful], string(entity.ReactionFunny): summary.Counts[entity.ReactionFunny],
	}
	viewer := make([]string, len(summary.ViewerReactions))
	for i := range summary.ViewerReactions {
		viewer[i] = string(summary.ViewerReactions[i])
	}
	return counts, viewer
}

func formatTime(value time.Time) string { return value.UTC().Format(time.RFC3339Nano) }
