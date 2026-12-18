package redis

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	redisclient "github.com/redis/go-redis/v9"

	community "github.com/red060324/XiaoLanHe/internal/community/usecase"
)

type Store struct {
	client *redisclient.Client
	prefix string
}

func NewStore(client *redisclient.Client, keyPrefix string) *Store {
	prefix := strings.TrimSpace(keyPrefix)
	if prefix == "" {
		prefix = "xlh"
	}
	return &Store{client: client, prefix: prefix}
}

func (s *Store) userProfileKey(userID int64) string {
	return fmt.Sprintf("%s:community:user_vec:%d", s.prefix, userID)
}

func (s *Store) seenKey(userID int64) string {
	return fmt.Sprintf("%s:community:seen:%d", s.prefix, userID)
}

func (s *Store) viewDedupKey(postID int64, viewerKey string) string {
	return fmt.Sprintf("%s:community:viewed:%d:%s", s.prefix, postID, viewerKey)
}

func (s *Store) GetUserProfile(ctx context.Context, userID int64) (community.UserProfile, bool) {
	if s == nil || s.client == nil || userID <= 0 {
		return community.UserProfile{}, false
	}
	raw, err := s.client.Get(ctx, s.userProfileKey(userID)).Bytes()
	if err != nil || len(raw) == 0 {
		return community.UserProfile{}, false
	}
	var profile community.UserProfile
	if json.Unmarshal(raw, &profile) != nil {
		return community.UserProfile{}, false
	}
	return profile, true
}

func (s *Store) SetUserProfile(ctx context.Context, userID int64, profile community.UserProfile, ttl time.Duration) {
	if s == nil || s.client == nil || userID <= 0 {
		return
	}
	raw, err := json.Marshal(profile)
	if err != nil {
		return
	}
	_ = s.client.Set(ctx, s.userProfileKey(userID), raw, ttl).Err()
}

func (s *Store) InvalidateUserProfile(ctx context.Context, userID int64) {
	if s == nil || s.client == nil || userID <= 0 {
		return
	}
	_ = s.client.Del(ctx, s.userProfileKey(userID)).Err()
}

func (s *Store) GetSeenPostIDs(ctx context.Context, userID int64) map[int64]bool {
	if s == nil || s.client == nil || userID <= 0 {
		return nil
	}
	members, err := s.client.SMembers(ctx, s.seenKey(userID)).Result()
	if err != nil || len(members) == 0 {
		return nil
	}
	seen := make(map[int64]bool, len(members))
	for _, m := range members {
		if id, parseErr := strconv.ParseInt(m, 10, 64); parseErr == nil && id > 0 {
			seen[id] = true
		}
	}
	return seen
}

func (s *Store) MarkSeenPostIDs(ctx context.Context, userID int64, postIDs []int64, ttl time.Duration) {
	if s == nil || s.client == nil || userID <= 0 || len(postIDs) == 0 {
		return
	}
	args := make([]any, 0, len(postIDs))
	for _, id := range postIDs {
		if id > 0 {
			args = append(args, strconv.FormatInt(id, 10))
		}
	}
	if len(args) == 0 {
		return
	}
	key := s.seenKey(userID)
	pipe := s.client.Pipeline()
	pipe.SAdd(ctx, key, args...)
	pipe.Expire(ctx, key, ttl)
	_, _ = pipe.Exec(ctx)
}

// AcquireViewDedup returns true if this viewer has not been counted for postID within ttl.
func (s *Store) AcquireViewDedup(ctx context.Context, postID int64, viewerKey string, ttl time.Duration) bool {
	if postID <= 0 || strings.TrimSpace(viewerKey) == "" {
		return false
	}
	if s == nil || s.client == nil {
		return true
	}
	ok, err := s.client.SetNX(ctx, s.viewDedupKey(postID, viewerKey), "1", ttl).Result()
	if err != nil {
		return false
	}
	return ok
}
