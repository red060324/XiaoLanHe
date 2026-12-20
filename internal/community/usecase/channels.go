package usecase

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/red060324/XiaoLanHe/internal/community/entity"
	"github.com/red060324/XiaoLanHe/internal/platform/auth"
)

var ErrConflict = errors.New("community conflict")

type Directory interface {
	Channels(context.Context, ChannelFilter) ([]entity.Channel, error)
	Topics(context.Context, string, string, int) ([]entity.Topic, error)
	Follow(context.Context, int64, string, bool) error
	SaveChannel(context.Context, int64, entity.Channel) (entity.Channel, error)
	SetPresets(context.Context, []string) error
}

type ChannelFilter struct {
	ViewerID      int64
	View, Query   string
	Offset, Limit int
}

type ChannelPage struct {
	Items      []entity.Channel `json:"items"`
	NextCursor string           `json:"nextCursor,omitempty"`
}

func (s *Service) Channels(ctx context.Context, p auth.Principal, view, q, cursor string, limit int) (ChannelPage, error) {
	if view == "" {
		view = "all"
	}
	switch view {
	case "following":
		if p.UserID <= 0 {
			return ChannelPage{}, ErrUnauthenticated
		}
	case "manage":
		if !p.IsAdmin() {
			return ChannelPage{}, ErrForbidden
		}
	case "all", "hot":
	default:
		return ChannelPage{}, ErrInvalidInput
	}
	offset, err := decodeOffsetCursor(cursor)
	if limit == 0 {
		limit = 10
	}
	q = strings.TrimSpace(q)
	if err != nil || offset > 2147483647 || limit < 1 || limit > 50 || utf8.RuneCountInString(q) > 100 {
		return ChannelPage{}, ErrInvalidInput
	}
	if q != "" && view != "manage" {
		view = "all"
	}
	items, err := s.store.Channels(ctx, ChannelFilter{p.UserID, view, q, offset, limit + 1})
	if err != nil {
		return ChannelPage{}, err
	}
	result := ChannelPage{Items: items}
	if len(items) > limit {
		result.Items = items[:limit]
		result.NextCursor = encodeOffsetCursor(offset + limit)
	}
	return result, nil
}

func (s *Service) Topics(ctx context.Context, key, q string, limit int) ([]entity.Topic, error) {
	if key != "" {
		if _, _, err := entity.ParseChannel(key); err != nil {
			return nil, ErrInvalidInput
		}
	}
	if limit == 0 {
		limit = 20
	}
	if limit < 1 || limit > 50 || utf8.RuneCountInString(q) > 100 {
		return nil, ErrInvalidInput
	}
	return s.store.Topics(ctx, key, strings.Trim(strings.TrimSpace(q), "#＃ "), limit)
}

func (s *Service) Follow(ctx context.Context, p auth.Principal, key string, on bool) error {
	if p.UserID <= 0 {
		return ErrUnauthenticated
	}
	if _, _, err := entity.ParseChannel(key); err != nil {
		return ErrInvalidInput
	}
	if err := s.store.Follow(ctx, p.UserID, key, on); err != nil {
		return err
	}
	if s.cache != nil {
		s.cache.InvalidateUserProfile(ctx, p.UserID)
	}
	return nil
}

func (s *Service) SaveChannel(ctx context.Context, p auth.Principal, id int64, c entity.Channel) (entity.Channel, error) {
	if !p.IsAdmin() {
		return entity.Channel{}, ErrForbidden
	}
	c.Name = strings.TrimSpace(c.Name)
	c.IconURL = strings.TrimSpace(c.IconURL)
	if id < 0 || c.Name == "" || utf8.RuneCountInString(c.Name) > 40 || strings.IndexFunc(c.Name, unicode.IsControl) >= 0 || !validIcon(c.IconURL) {
		return entity.Channel{}, ErrInvalidInput
	}
	return s.store.SaveChannel(ctx, id, c)
}

func (s *Service) SetPresets(ctx context.Context, p auth.Principal, names []string) error {
	if !p.IsAdmin() {
		return ErrForbidden
	}
	if names == nil || len(names) > 50 {
		return ErrInvalidInput
	}
	seen := map[string]bool{}
	for i, name := range names {
		normalized, err := entity.NormalizeTopic(name)
		key := strings.ToLower(normalized)
		if err != nil || seen[key] {
			return ErrInvalidInput
		}
		seen[key] = true
		names[i] = normalized
	}
	return s.store.SetPresets(ctx, names)
}

func validIcon(raw string) bool {
	if raw == "" {
		return true
	}
	u, err := url.Parse(raw)
	if len(raw) > 2048 || err != nil || u.User != nil || strings.Contains(raw, "\\") {
		return false
	}
	if strings.HasPrefix(raw, "/assets/") {
		return !strings.Contains(u.Path, "..") && !strings.Contains(u.Path, "\\")
	}
	return u.Scheme == "https" && u.Hostname() != ""
}
