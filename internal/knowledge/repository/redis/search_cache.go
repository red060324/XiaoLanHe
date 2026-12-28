package redis

import (
	"context"
	"errors"
	"strings"
	"time"

	redisclient "github.com/redis/go-redis/v9"
)

const (
	defaultKeyPrefix           = "xiaolanhe"
	defaultCacheOpTimeout      = 500 * time.Millisecond
	MaxSearchCachePayloadBytes = 32 * 1024
)

// SearchCache implements graphiti.SearchCache backed by the shared Redis 7.4
// instance with bounded per-operation timeouts and fail-open error reporting.
type SearchCache struct {
	client  *redisclient.Client
	prefix  string
	timeout time.Duration
}

func NewSearchCache(client *redisclient.Client, keyPrefix string) *SearchCache {
	if client == nil {
		return nil
	}
	prefix := strings.Trim(strings.TrimSpace(keyPrefix), ":")
	if prefix == "" {
		prefix = defaultKeyPrefix
	}
	return &SearchCache{
		client:  client,
		prefix:  prefix,
		timeout: defaultCacheOpTimeout,
	}
}

func (c *SearchCache) searchKey(digest string) string {
	return c.prefix + ":kb:search:v1:" + digest
}

func (c *SearchCache) generationKey() string {
	return c.prefix + ":kb:gen"
}

func (c *SearchCache) Get(ctx context.Context, key string) ([]byte, bool, error) {
	if c == nil || c.client == nil {
		return nil, false, nil
	}
	opCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	data, err := c.client.Get(opCtx, c.searchKey(key)).Bytes()
	if errors.Is(err, redisclient.Nil) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return data, true, nil
}

func (c *SearchCache) Set(ctx context.Context, key string, value []byte, ttl time.Duration) error {
	if c == nil || c.client == nil || ttl <= 0 || len(value) == 0 || len(value) > MaxSearchCachePayloadBytes {
		return nil
	}
	opCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	return c.client.Set(opCtx, c.searchKey(key), value, ttl).Err()
}

func (c *SearchCache) GetGeneration(ctx context.Context) (string, error) {
	if c == nil || c.client == nil {
		return "0", nil
	}
	opCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	val, err := c.client.Get(opCtx, c.generationKey()).Result()
	if errors.Is(err, redisclient.Nil) {
		return "0", nil
	}
	if err != nil {
		return "", err
	}
	trimmed := strings.TrimSpace(val)
	if trimmed == "" {
		return "0", nil
	}
	return trimmed, nil
}

func (c *SearchCache) BumpGeneration(ctx context.Context) error {
	if c == nil || c.client == nil {
		return nil
	}
	opCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	return c.client.Incr(opCtx, c.generationKey()).Err()
}
