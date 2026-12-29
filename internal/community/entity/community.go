package entity

import (
	"errors"
	"net/url"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

var ErrInvalid = errors.New("invalid community content")

type Status string

const (
	StatusPublished Status = "published"
	StatusHidden    Status = "hidden"
	StatusDeleted   Status = "deleted"
)

type ContentOrigin string

const (
	OriginOriginal       ContentOrigin = "original"
	OriginRepost         ContentOrigin = "repost"
	OriginOfficialNotice ContentOrigin = "official_notice"
)

type ReactionType string

const (
	ReactionLike    ReactionType = "like"
	ReactionHelpful ReactionType = "helpful"
	ReactionFunny   ReactionType = "funny"
)

type Author struct {
	ID          int64
	Username    string
	DisplayName string
}

type Game struct {
	ID   int64
	Slug string
	Name string
}

type ReactionSummary struct {
	Counts          map[ReactionType]int64
	ViewerReactions []ReactionType
}

type PostAttribution struct {
	ContentOrigin     ContentOrigin
	SourceName        string
	SourceURL         string
	SourcePublishedAt *string
}

type Post struct {
	Channels          []Channel
	ID                int64
	Author            Author
	Game              *Game
	Title             string
	Summary           string
	Content           string
	Topics            []string
	ContentOrigin     ContentOrigin
	SourceName        string
	SourceURL         string
	SourcePublishedAt *string
	Status            Status
	ViewCount         int64
	CommentCount      int64
	BookmarkCount     int64
	ViewerBookmarked  bool
	IsPinned          bool
	IsFeatured        bool
	HotScore          float64
	Reactions         ReactionSummary
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

type PostFlags struct {
	IsPinned   *bool
	IsFeatured *bool
}

type BookmarkResult struct {
	Bookmarked    bool
	BookmarkCount int64
}

type PostDraft struct {
	ChannelKeys   []string
	GameSpecified bool
	GameID        int64
	Title         string
	Content       string
	Topics        []string
}

// AdminPostUpdate strictly limits admin curation edits to U6-approved fields.
// AuthorID, CreatedAt, Content, Channels, IsPinned, IsFeatured, and SourceRef
// are intentionally excluded and preserved untouched in storage.
type AdminPostUpdate struct {
	Title       string
	Summary     string
	Topics      []string
	Attribution PostAttribution
	Status      Status
}

// ImportPostMeta carries structured governance metadata for ingestion CLI imports.
type ImportPostMeta struct {
	Status      Status
	Summary     string
	Attribution PostAttribution
	SourceRef   string
}

const (
	MaxPostTopics       = 5
	MaxTopicLength      = 24
	MaxSummaryLength    = 300
	MaxSourceNameLength = 80
	MaxSourceURLLength  = 2048
	MaxSourceRefLength  = 160
)

func ParseContentOrigin(value string) (ContentOrigin, error) {
	trimmed := ContentOrigin(strings.ToLower(strings.TrimSpace(value)))
	if trimmed == "" {
		return OriginOriginal, nil
	}
	switch trimmed {
	case OriginOriginal, OriginRepost, OriginOfficialNotice:
		return trimmed, nil
	default:
		return "", ErrInvalid
	}
}

func NormalizeSummary(raw string) (string, error) {
	var b strings.Builder
	for _, r := range raw {
		if r == '\r' || r == '\n' || r == '\t' {
			b.WriteRune(' ')
			continue
		}
		if unicode.IsControl(r) {
			return "", ErrInvalid
		}
		b.WriteRune(r)
	}
	cleaned := strings.TrimSpace(b.String())
	if utf8.RuneCountInString(cleaned) > MaxSummaryLength {
		return "", ErrInvalid
	}
	return cleaned, nil
}

func NormalizeSourceRef(raw string) (string, error) {
	cleaned := strings.TrimSpace(raw)
	if len(cleaned) > MaxSourceRefLength || utf8.RuneCountInString(cleaned) > MaxSourceRefLength {
		return "", ErrInvalid
	}
	for _, r := range cleaned {
		if unicode.IsControl(r) {
			return "", ErrInvalid
		}
	}
	return cleaned, nil
}

func normalizeHTTPSURL(raw string) (string, error) {
	cleaned := strings.TrimSpace(raw)
	if cleaned == "" {
		return "", nil
	}
	if len(cleaned) > MaxSourceURLLength || strings.Contains(cleaned, "\\") {
		return "", ErrInvalid
	}
	for _, r := range cleaned {
		if unicode.IsControl(r) || unicode.IsSpace(r) {
			return "", ErrInvalid
		}
	}
	parsed, err := url.Parse(cleaned)
	if err != nil || !strings.EqualFold(parsed.Scheme, "https") || parsed.Hostname() == "" || parsed.User != nil {
		return "", ErrInvalid
	}
	if !strings.HasPrefix(strings.ToLower(cleaned), "https://") {
		return "", ErrInvalid
	}
	return cleaned, nil
}

func normalizeOptionalDate(raw *string) (*string, error) {
	if raw == nil {
		return nil, nil
	}
	cleaned := strings.TrimSpace(*raw)
	if cleaned == "" {
		return nil, nil
	}
	parsed, err := time.Parse(time.DateOnly, cleaned)
	if err != nil || parsed.Format(time.DateOnly) != cleaned {
		return nil, ErrInvalid
	}
	return &cleaned, nil
}

func (a PostAttribution) Normalize() (PostAttribution, error) {
	origin, err := ParseContentOrigin(string(a.ContentOrigin))
	if err != nil {
		return PostAttribution{}, ErrInvalid
	}
	sourceName := strings.TrimSpace(a.SourceName)
	for _, r := range sourceName {
		if unicode.IsControl(r) {
			return PostAttribution{}, ErrInvalid
		}
	}
	sourceURL := strings.TrimSpace(a.SourceURL)
	pubDate, err := normalizeOptionalDate(a.SourcePublishedAt)
	if err != nil {
		return PostAttribution{}, ErrInvalid
	}

	if origin == OriginOriginal {
		if sourceName != "" || sourceURL != "" || pubDate != nil {
			return PostAttribution{}, ErrInvalid
		}
		return PostAttribution{ContentOrigin: OriginOriginal}, nil
	}

	nameRunes := utf8.RuneCountInString(sourceName)
	if nameRunes < 1 || nameRunes > MaxSourceNameLength {
		return PostAttribution{}, ErrInvalid
	}
	safeURL, err := normalizeHTTPSURL(sourceURL)
	if err != nil {
		return PostAttribution{}, ErrInvalid
	}
	return PostAttribution{
		ContentOrigin:     origin,
		SourceName:        sourceName,
		SourceURL:         safeURL,
		SourcePublishedAt: pubDate,
	}, nil
}

func normalizeTopics(rawTopics []string) ([]string, error) {
	if len(rawTopics) == 0 {
		return nil, nil
	}
	seen := make(map[string]bool, len(rawTopics))
	normalized := make([]string, 0, len(rawTopics))
	for _, raw := range rawTopics {
		topic, err := NormalizeTopic(raw)
		if err != nil {
			return nil, ErrInvalid
		}
		key := strings.ToLower(topic)
		if seen[key] {
			continue
		}
		seen[key] = true
		normalized = append(normalized, topic)
		if len(normalized) > MaxPostTopics {
			return nil, ErrInvalid
		}
	}
	return normalized, nil
}

func NormalizeTopic(raw string) (string, error) {
	cleaned := strings.TrimSpace(raw)
	cleaned = strings.TrimFunc(cleaned, func(r rune) bool { return unicode.IsSpace(r) || r == '#' || r == '＃' })
	cleaned = strings.TrimSpace(cleaned)
	if cleaned == "" {
		return "", ErrInvalid
	}
	if utf8.RuneCountInString(cleaned) > MaxTopicLength {
		return "", ErrInvalid
	}
	for _, r := range cleaned {
		if unicode.IsControl(r) {
			return "", ErrInvalid
		}
	}
	return cleaned, nil
}

func (d PostDraft) Normalize() (PostDraft, error) {
	if d.ChannelKeys != nil {
		game, err := FirstGame(d.ChannelKeys)
		if err != nil || (d.GameSpecified || d.GameID != 0) && game != d.GameID {
			return PostDraft{}, ErrInvalid
		}
		d.GameID = game
	}
	d.Title = strings.TrimSpace(d.Title)
	d.Content = strings.TrimSpace(d.Content)
	if d.GameID < 0 || utf8.RuneCountInString(d.Title) < 1 || utf8.RuneCountInString(d.Title) > 160 || utf8.RuneCountInString(d.Content) < 1 || utf8.RuneCountInString(d.Content) > 10000 {
		return PostDraft{}, ErrInvalid
	}
	topics, err := normalizeTopics(d.Topics)
	if err != nil {
		return PostDraft{}, ErrInvalid
	}
	d.Topics = topics
	return d, nil
}

func (u AdminPostUpdate) Normalize() (AdminPostUpdate, error) {
	title := strings.TrimSpace(u.Title)
	if utf8.RuneCountInString(title) < 1 || utf8.RuneCountInString(title) > 160 {
		return AdminPostUpdate{}, ErrInvalid
	}
	summary, err := NormalizeSummary(u.Summary)
	if err != nil {
		return AdminPostUpdate{}, ErrInvalid
	}
	topics, err := normalizeTopics(u.Topics)
	if err != nil {
		return AdminPostUpdate{}, ErrInvalid
	}
	attr, err := u.Attribution.Normalize()
	if err != nil {
		return AdminPostUpdate{}, ErrInvalid
	}
	status, err := ParseModerationStatus(string(u.Status))
	if err != nil {
		return AdminPostUpdate{}, ErrInvalid
	}
	return AdminPostUpdate{
		Title:       title,
		Summary:     summary,
		Topics:      topics,
		Attribution: attr,
		Status:      status,
	}, nil
}

func (m ImportPostMeta) Normalize() (ImportPostMeta, error) {
	rawStatus := strings.TrimSpace(string(m.Status))
	if rawStatus == "" {
		rawStatus = string(StatusHidden)
	}
	status, err := ParseModerationStatus(rawStatus)
	if err != nil {
		return ImportPostMeta{}, ErrInvalid
	}
	summary, err := NormalizeSummary(m.Summary)
	if err != nil {
		return ImportPostMeta{}, ErrInvalid
	}
	attr, err := m.Attribution.Normalize()
	if err != nil {
		return ImportPostMeta{}, ErrInvalid
	}
	ref, err := NormalizeSourceRef(m.SourceRef)
	if err != nil {
		return ImportPostMeta{}, ErrInvalid
	}
	return ImportPostMeta{
		Status:      status,
		Summary:     summary,
		Attribution: attr,
		SourceRef:   ref,
	}, nil
}

type Comment struct {
	ID               int64
	PostID           int64
	RootID           int64
	ReplyToCommentID int64
	ReplyToUser      *Author
	Author           Author
	Content          string
	Status           Status
	ReplyCount       int64
	Replies          []Comment
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

func NormalizeComment(content string) (string, error) {
	content = strings.TrimSpace(content)
	if utf8.RuneCountInString(content) < 1 || utf8.RuneCountInString(content) > 3000 {
		return "", ErrInvalid
	}
	return content, nil
}

func ParseReaction(value string) (ReactionType, error) {
	reaction := ReactionType(strings.ToLower(strings.TrimSpace(value)))
	switch reaction {
	case ReactionLike, ReactionHelpful, ReactionFunny:
		return reaction, nil
	default:
		return "", ErrInvalid
	}
}

func ParseModerationStatus(value string) (Status, error) {
	status := Status(strings.ToLower(strings.TrimSpace(value)))
	if status != StatusPublished && status != StatusHidden {
		return "", ErrInvalid
	}
	return status, nil
}
