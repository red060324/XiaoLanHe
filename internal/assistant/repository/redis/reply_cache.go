package redis

import (
	"context"
	"errors"
	"strings"
	"time"

	redisclient "github.com/redis/go-redis/v9"

	assistantuc "github.com/red060324/XiaoLanHe/internal/assistant/usecase"
)

const (
	defaultReplyKeyPrefix   = "xiaolanhe"
	defaultReplyCacheOpTime = 500 * time.Millisecond
)

// ReplyCache implements assistant/usecase.ReplyCache backed by Redis 7.4 with
// bounded 500ms operation timeouts, <= 32 KiB payload enforcement, and
// fail-open error reporting.
type ReplyCache struct {
	client  *redisclient.Client
	prefix  string
	timeout time.Duration
}

func NewReplyCache(client *redisclient.Client, keyPrefix string) *ReplyCache {
	if client == nil {
		return nil
	}
	prefix := strings.Trim(strings.TrimSpace(keyPrefix), ":")
	if prefix == "" {
		prefix = defaultReplyKeyPrefix
	}
	return &ReplyCache{
		client:  client,
		prefix:  prefix,
		timeout: defaultReplyCacheOpTime,
	}
}

func (c *ReplyCache) replyKey(digest string) string {
	return c.prefix + ":assistant:reply:v1:" + digest
}

func (c *ReplyCache) Get(ctx context.Context, key string) ([]byte, bool, error) {
	if c == nil || c.client == nil {
		return nil, false, nil
	}
	opCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	data, err := c.client.Get(opCtx, c.replyKey(key)).Bytes()
	if errors.Is(err, redisclient.Nil) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return data, true, nil
}

func (c *ReplyCache) Set(ctx context.Context, key string, value []byte, ttl time.Duration) error {
	if c == nil || c.client == nil || ttl <= 0 || len(value) == 0 || len(value) > assistantuc.MaxReplyCachePayloadBytes {
		return nil
	}
	opCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	return c.client.Set(opCtx, c.replyKey(key), value, ttl).Err()
}

var _ assistantuc.ReplyCache = (*ReplyCache)(nil)
