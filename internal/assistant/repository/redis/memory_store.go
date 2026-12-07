package redis

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	goredis "github.com/redis/go-redis/v9"

	"github.com/red060324/XiaoLanHe/internal/assistant/entity"
	assistant "github.com/red060324/XiaoLanHe/internal/assistant/usecase"
)

const (
	defaultWorkingStateTTL = 24 * time.Hour
	defaultProfileCacheTTL = 1 * time.Hour
)

var releaseLeaseScript = goredis.NewScript(`
if redis.call("GET", KEYS[1]) == ARGV[1] then
	return redis.call("DEL", KEYS[1])
end
return 0
`)

type Store struct {
	client    goredis.Cmdable
	keyPrefix string
}

func NewStore(client goredis.Cmdable, keyPrefix string) (*Store, error) {
	if client == nil {
		return nil, errors.New("redis client is required")
	}
	prefix := strings.TrimSpace(keyPrefix)
	if prefix == "" {
		prefix = "xlh"
	}
	return &Store{client: client, keyPrefix: prefix}, nil
}

func (s *Store) workingStateKey(sessionKey string) string {
	return fmt.Sprintf("%s:asst:sess:%s:state", s.keyPrefix, strings.TrimSpace(sessionKey))
}

func (s *Store) profileKey(userID int64) string {
	return fmt.Sprintf("%s:asst:prof:%d", s.keyPrefix, userID)
}

func (s *Store) memoryLeaseKey(sessionDBID int64) string {
	return fmt.Sprintf("%s:asst:lock:mem:%d", s.keyPrefix, sessionDBID)
}

func (s *Store) LoadWorkingState(ctx context.Context, sessionKey string) (entity.WorkingState, error) {
	if strings.TrimSpace(sessionKey) == "" {
		return entity.WorkingState{}, nil
	}
	raw, err := s.client.Get(ctx, s.workingStateKey(sessionKey)).Bytes()
	if errors.Is(err, goredis.Nil) {
		return entity.WorkingState{}, nil
	}
	if err != nil {
		return entity.WorkingState{}, fmt.Errorf("load working state: %w", err)
	}
	var state entity.WorkingState
	if err := json.Unmarshal(raw, &state); err != nil {
		return entity.WorkingState{}, fmt.Errorf("decode working state: %w", err)
	}
	return state, nil
}

func (s *Store) SaveWorkingState(ctx context.Context, sessionKey string, state entity.WorkingState) error {
	if strings.TrimSpace(sessionKey) == "" {
		return nil
	}
	if state.SchemaVersion == 0 {
		state.SchemaVersion = 1
	}
	if state.UpdatedAt.IsZero() {
		state.UpdatedAt = time.Now().UTC()
	}
	encoded, err := json.Marshal(state)
	if err != nil {
		return fmt.Errorf("encode working state: %w", err)
	}
	return s.client.Set(ctx, s.workingStateKey(sessionKey), encoded, defaultWorkingStateTTL).Err()
}

func (s *Store) AcquireMemoryLease(ctx context.Context, sessionDBID int64, ttl time.Duration) (string, bool, error) {
	if sessionDBID <= 0 {
		return "", false, nil
	}
	if ttl <= 0 {
		ttl = 30 * time.Second
	}
	token, err := randomToken()
	if err != nil {
		return "", false, err
	}
	ok, err := s.client.SetNX(ctx, s.memoryLeaseKey(sessionDBID), token, ttl).Result()
	if err != nil {
		return "", false, err
	}
	if !ok {
		return "", false, nil
	}
	return token, true, nil
}

func (s *Store) ReleaseMemoryLease(ctx context.Context, sessionDBID int64, token string) error {
	if sessionDBID <= 0 || token == "" {
		return nil
	}
	return releaseLeaseScript.Run(ctx, s.client, []string{s.memoryLeaseKey(sessionDBID)}, token).Err()
}

// CachedProfileStore adds Redis read-through caching and write-invalidation
// around the durable MySQL ProfileStore.
type CachedProfileStore struct {
	cache *Store
	base  assistant.ProfileStore
}

func NewCachedProfileStore(cache *Store, base assistant.ProfileStore) *CachedProfileStore {
	return &CachedProfileStore{cache: cache, base: base}
}

type cachedProfileEntry struct {
	Found   bool           `json:"found"`
	Profile entity.Profile `json:"profile"`
}

func (c *CachedProfileStore) LoadAssistantProfile(ctx context.Context, userID int64) (entity.Profile, bool, error) {
	if c.cache != nil && userID > 0 {
		if raw, err := c.cache.client.Get(ctx, c.cache.profileKey(userID)).Bytes(); err == nil {
			var entry cachedProfileEntry
			if unmarshalErr := json.Unmarshal(raw, &entry); unmarshalErr == nil {
				return entry.Profile, entry.Found, nil
			}
		}
	}
	profile, found, err := c.base.LoadAssistantProfile(ctx, userID)
	if err != nil {
		return entity.Profile{}, false, err
	}
	if c.cache != nil && userID > 0 {
		if encoded, marshalErr := json.Marshal(cachedProfileEntry{Found: found, Profile: profile}); marshalErr == nil {
			_ = c.cache.client.Set(ctx, c.cache.profileKey(userID), encoded, defaultProfileCacheTTL).Err()
		}
	}
	return profile, found, nil
}

func (c *CachedProfileStore) ReplaceAssistantProfile(ctx context.Context, userID int64, profile entity.Profile) (entity.Profile, error) {
	stored, err := c.base.ReplaceAssistantProfile(ctx, userID, profile)
	if err != nil {
		return entity.Profile{}, err
	}
	c.invalidate(ctx, userID)
	return stored, nil
}

func (c *CachedProfileStore) ClearAssistantProfile(ctx context.Context, userID int64) error {
	if err := c.base.ClearAssistantProfile(ctx, userID); err != nil {
		return err
	}
	c.invalidate(ctx, userID)
	return nil
}

func (c *CachedProfileStore) ClearInferredPreferences(ctx context.Context, userID int64) error {
	type inferredClearer interface {
		ClearInferredPreferences(context.Context, int64) error
	}
	clearer, ok := c.base.(inferredClearer)
	if !ok {
		return errors.New("profile store does not support clearing inferred preferences")
	}
	if err := clearer.ClearInferredPreferences(ctx, userID); err != nil {
		return err
	}
	c.invalidate(ctx, userID)
	return nil
}

func (c *CachedProfileStore) SaveInferredPreferences(ctx context.Context, userID int64, inferred entity.InferredPreferences) (bool, error) {
	type inferredSaver interface {
		SaveInferredPreferences(context.Context, int64, entity.InferredPreferences) (bool, error)
	}
	saver, ok := c.base.(inferredSaver)
	if !ok {
		return false, errors.New("profile store does not support saving inferred preferences")
	}
	saved, err := saver.SaveInferredPreferences(ctx, userID, inferred)
	if err != nil {
		return false, err
	}
	if saved {
		c.invalidate(ctx, userID)
	}
	return saved, nil
}

func (c *CachedProfileStore) invalidate(ctx context.Context, userID int64) {
	if c.cache != nil && userID > 0 {
		_ = c.cache.client.Del(ctx, c.cache.profileKey(userID)).Err()
	}
}

func randomToken() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

var _ assistant.WorkingStateStore = (*Store)(nil)
var _ assistant.ProfileStore = (*CachedProfileStore)(nil)
