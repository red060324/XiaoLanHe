package entity

import (
	"errors"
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

type Post struct {
	Channels         []Channel
	ID               int64
	Author           Author
	Game             *Game
	Title            string
	Content          string
	Topics           []string
	Status           Status
	ViewCount        int64
	CommentCount     int64
	BookmarkCount    int64
	ViewerBookmarked bool
	IsPinned         bool
	IsFeatured       bool
	HotScore         float64
	Reactions        ReactionSummary
	CreatedAt        time.Time
	UpdatedAt        time.Time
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

const (
	MaxPostTopics  = 5
	MaxTopicLength = 24
)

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
	if len(d.Topics) > 0 {
		seen := make(map[string]bool, len(d.Topics))
		normalized := make([]string, 0, len(d.Topics))
		for _, raw := range d.Topics {
			topic, err := NormalizeTopic(raw)
			if err != nil {
				return PostDraft{}, ErrInvalid
			}
			key := strings.ToLower(topic)
			if seen[key] {
				continue
			}
			seen[key] = true
			normalized = append(normalized, topic)
			if len(normalized) > MaxPostTopics {
				return PostDraft{}, ErrInvalid
			}
		}
		d.Topics = normalized
	} else {
		d.Topics = nil
	}
	return d, nil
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
