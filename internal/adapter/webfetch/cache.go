package webfetch

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	redisclient "github.com/redis/go-redis/v9"
)

const defaultCacheOpTimeout = 500 * time.Millisecond

// PageCache stores normalized raw fetched pages keyed by public URL.
// It must only cache raw fetched PageContent, never question-specific LLM extractions.
type PageCache interface {
	Get(ctx context.Context, normalizedURL string) (PageContent, bool, error)
	Set(ctx context.Context, normalizedURL string, page PageContent) error
}

type RedisPageCache struct {
	client *redisclient.Client
	prefix string
	ttl    time.Duration
}

func NewRedisPageCache(client *redisclient.Client, keyPrefix string, ttl time.Duration) *RedisPageCache {
	if client == nil || ttl <= 0 {
		return nil
	}
	p := strings.TrimRight(strings.TrimSpace(keyPrefix), ":")
	if p == "" {
		p = "xlh"
	}
	return &RedisPageCache{
		client: client,
		prefix: p,
		ttl:    ttl,
	}
}

func (r *RedisPageCache) key(normalizedURL string) string {
	sum := sha256.Sum256([]byte(normalizedURL))
	return r.prefix + ":webfetch:page:" + hex.EncodeToString(sum[:])
}

func (r *RedisPageCache) Get(ctx context.Context, normalizedURL string) (PageContent, bool, error) {
	if r == nil || r.client == nil || r.ttl <= 0 {
		return PageContent{}, false, nil
	}
	opCtx, cancel := context.WithTimeout(ctx, defaultCacheOpTimeout)
	defer cancel()

	raw, err := r.client.Get(opCtx, r.key(normalizedURL)).Bytes()
	if err != nil {
		if errors.Is(err, redisclient.Nil) {
			return PageContent{}, false, nil
		}
		return PageContent{}, false, err
	}
	var page PageContent
	if err := json.Unmarshal(raw, &page); err != nil {
		return PageContent{}, false, err
	}
	if strings.TrimSpace(page.Markdown) == "" {
		return PageContent{}, false, nil
	}
	return page, true, nil
}

func (r *RedisPageCache) Set(ctx context.Context, normalizedURL string, page PageContent) error {
	if r == nil || r.client == nil || r.ttl <= 0 || strings.TrimSpace(page.Markdown) == "" {
		return nil
	}
	encoded, err := json.Marshal(page)
	if err != nil {
		return err
	}
	opCtx, cancel := context.WithTimeout(ctx, defaultCacheOpTimeout)
	defer cancel()
	return r.client.Set(opCtx, r.key(normalizedURL), encoded, r.ttl).Err()
}
