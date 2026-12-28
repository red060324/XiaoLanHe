package redis

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	redisclient "github.com/redis/go-redis/v9"
)

func TestSearchCacheIntegration(t *testing.T) {
	redisURL := strings.TrimSpace(os.Getenv("XLH_TEST_REDIS_URL"))
	if redisURL == "" {
		t.Skip("XLH_TEST_REDIS_URL not set")
	}
	opts, err := redisclient.ParseURL(redisURL)
	if err != nil {
		t.Fatalf("ParseURL: %v", err)
	}
	cli := redisclient.NewClient(opts)
	defer cli.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := cli.Ping(ctx).Err(); err != nil {
		t.Fatalf("redis ping: %v", err)
	}

	prefix := "xlh_test_kb_" + time.Now().Format("150405.000000")
	cache := NewSearchCache(cli, prefix)
	t.Cleanup(func() {
		_ = cli.Del(context.Background(), prefix+":kb:gen", prefix+":kb:search:v1:digest1").Err()
	})

	// 1. Cold-start redis.Nil -> "0".
	gen, err := cache.GetGeneration(ctx)
	if err != nil || gen != "0" {
		t.Fatalf("expected cold-start generation \"0\", got %q err=%v", gen, err)
	}

	// 2. Monotonic generation bump 1 -> 2.
	if err := cache.BumpGeneration(ctx); err != nil {
		t.Fatalf("BumpGeneration #1: %v", err)
	}
	if gen, err = cache.GetGeneration(ctx); err != nil || gen != "1" {
		t.Fatalf("expected generation \"1\", got %q err=%v", gen, err)
	}
	if err := cache.BumpGeneration(ctx); err != nil {
		t.Fatalf("BumpGeneration #2: %v", err)
	}
	if gen, err = cache.GetGeneration(ctx); err != nil || gen != "2" {
		t.Fatalf("expected generation \"2\", got %q err=%v", gen, err)
	}

	// 3. Set + Get + TTL + exact key prefix verification.
	payload := []byte(`{"v":1,"items":[{"EvidenceID":"gr-1","Text":"boss"}]}`)
	if err := cache.Set(ctx, "digest1", payload, 10*time.Minute); err != nil {
		t.Fatalf("Set: %v", err)
	}
	got, hit, err := cache.Get(ctx, "digest1")
	if err != nil || !hit || string(got) != string(payload) {
		t.Fatalf("Get mismatch: hit=%v err=%v got=%q", hit, err, string(got))
	}
	ttl, err := cli.TTL(ctx, prefix+":kb:search:v1:digest1").Result()
	if err != nil || ttl <= 9*time.Minute || ttl > 10*time.Minute {
		t.Fatalf("unexpected Redis TTL for %s: %v (err=%v)", prefix+":kb:search:v1:digest1", ttl, err)
	}

	// 4. Oversized > 32 KiB must be ignored (not written).
	oversized := make([]byte, MaxSearchCachePayloadBytes+1)
	if err := cache.Set(ctx, "oversized", oversized, 5*time.Minute); err != nil {
		t.Fatalf("oversized Set err=%v", err)
	}
	if _, hit, err := cache.Get(ctx, "oversized"); err != nil || hit {
		t.Fatalf("oversized payload must not be stored: hit=%v err=%v", hit, err)
	}
}
