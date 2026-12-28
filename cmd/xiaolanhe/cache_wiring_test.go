package main

import (
	"testing"
	"time"

	redisclient "github.com/redis/go-redis/v9"

	"github.com/red060324/XiaoLanHe/internal/config"
)

func TestBuildKnowledgeCacheOptionsSwitchMatrix(t *testing.T) {
	dummyRedis := redisclient.NewClient(&redisclient.Options{Addr: "127.0.0.1:0"})
	defer dummyRedis.Close()

	cases := []struct {
		name           string
		cfg            config.CacheConfig
		wantCacheWired bool
		wantKBEnabled  bool
	}{
		{
			name:           "both_enabled",
			cfg:            config.CacheConfig{AssistantReplyEnabled: true, KBSearchEnabled: true, KBSearchTTL: time.Hour},
			wantCacheWired: true,
			wantKBEnabled:  true,
		},
		{
			name:           "reply_enabled_kb_disabled_keeps_kb_gen_adapter",
			cfg:            config.CacheConfig{AssistantReplyEnabled: true, KBSearchEnabled: false, KBSearchTTL: time.Hour},
			wantCacheWired: true,
			wantKBEnabled:  false,
		},
		{
			name:           "reply_disabled_kb_enabled",
			cfg:            config.CacheConfig{AssistantReplyEnabled: false, KBSearchEnabled: true, KBSearchTTL: 30 * time.Minute},
			wantCacheWired: true,
			wantKBEnabled:  true,
		},
		{
			name:           "both_disabled_zero_redis_wiring",
			cfg:            config.CacheConfig{AssistantReplyEnabled: false, KBSearchEnabled: false, KBSearchTTL: time.Hour},
			wantCacheWired: false,
			wantKBEnabled:  false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := buildKnowledgeCacheOptions(tc.cfg, dummyRedis, "xlh")
			if (opts.SearchCache != nil) != tc.wantCacheWired {
				t.Fatalf("SearchCache wired=%v want %v", opts.SearchCache != nil, tc.wantCacheWired)
			}
			if opts.SearchCacheEnabled != tc.wantKBEnabled {
				t.Fatalf("SearchCacheEnabled=%v want %v", opts.SearchCacheEnabled, tc.wantKBEnabled)
			}
		})
	}

	// Nil Redis client always disables cache wiring fail-open.
	optsNil := buildKnowledgeCacheOptions(config.CacheConfig{AssistantReplyEnabled: true, KBSearchEnabled: true}, nil, "xlh")
	if optsNil.SearchCache != nil || optsNil.SearchCacheEnabled {
		t.Fatalf("expected nil Redis client to yield cache-free BuildOptions, got %+v", optsNil)
	}
}
