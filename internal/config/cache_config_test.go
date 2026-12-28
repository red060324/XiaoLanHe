package config

import (
	"path/filepath"
	"testing"
	"time"
)

func setMinimalValidConfigEnv(t *testing.T) {
	t.Helper()
	t.Setenv("XLH_ENV", "local")
	t.Setenv("XLH_DATABASE_URL", "postgres://xlh:secret@127.0.0.1:5432/xiaolanhe?sslmode=disable")
	t.Setenv("XLH_REDIS_URL", "redis://:secret@127.0.0.1:6379/0")
	t.Setenv("XLH_AI_API_KEY", "test-api-key")
	t.Setenv("XLH_GRAPHITI_API_KEY", "0123456789abcdef0123456789abcdef")
	t.Setenv("XLH_DIRECT_PROMPT_FILE", filepath.Join("..", "..", "prompts", "main-agent-direct.md"))
	t.Setenv("XLH_SYNTHESIS_PROMPT_FILE", filepath.Join("..", "..", "prompts", "synthesis.md"))
}

func TestCacheConfigDefaultsAndEffectiveCaps(t *testing.T) {
	setMinimalValidConfigEnv(t)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() err = %v", err)
	}
	if !cfg.Cache.AssistantReplyEnabled {
		t.Fatal("expected XLH_ASSISTANT_REPLY_CACHE_ENABLED default true")
	}
	if cfg.Cache.AssistantReplyTTL != 30*time.Minute {
		t.Fatalf("expected AssistantReplyTTL=30m, got %v", cfg.Cache.AssistantReplyTTL)
	}
	if cfg.Cache.EffectiveAssistantWebReplyTTL() != 10*time.Minute {
		t.Fatalf("expected EffectiveAssistantWebReplyTTL=10m, got %v", cfg.Cache.EffectiveAssistantWebReplyTTL())
	}
	if !cfg.Cache.KBSearchEnabled {
		t.Fatal("expected XLH_KB_SEARCH_CACHE_ENABLED default true")
	}
	if cfg.Cache.KBSearchTTL != time.Hour {
		t.Fatalf("expected KBSearchTTL=1h, got %v", cfg.Cache.KBSearchTTL)
	}
	if cfg.Cache.EffectiveKBEmptyTTL() != 5*time.Minute {
		t.Fatalf("expected EffectiveKBEmptyTTL=5m, got %v", cfg.Cache.EffectiveKBEmptyTTL())
	}
}

func TestCacheConfigShortTTLCapsNeverExtend(t *testing.T) {
	setMinimalValidConfigEnv(t)
	t.Setenv("XLH_ASSISTANT_REPLY_CACHE_TTL", "4m")
	t.Setenv("XLH_KB_SEARCH_CACHE_TTL", "2m")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() err = %v", err)
	}
	if cfg.Cache.EffectiveAssistantWebReplyTTL() != 4*time.Minute {
		t.Fatalf("short replyTTL must not extend web TTL cap: got %v", cfg.Cache.EffectiveAssistantWebReplyTTL())
	}
	if cfg.Cache.EffectiveKBEmptyTTL() != 2*time.Minute {
		t.Fatalf("short kbTTL must not extend empty TTL cap: got %v", cfg.Cache.EffectiveKBEmptyTTL())
	}
}

func TestCacheConfigBoundariesAndInvalidValues(t *testing.T) {
	validBounds := []struct {
		name     string
		replyTTL string
		kbTTL    string
		replyOn  string
		kbOn     string
	}{
		{"min_bound_1m", "1m", "1m", "false", "true"},
		{"max_bound_24h", "24h", "24h", "true", "false"},
	}
	for _, tc := range validBounds {
		t.Run(tc.name, func(t *testing.T) {
			setMinimalValidConfigEnv(t)
			t.Setenv("XLH_ASSISTANT_REPLY_CACHE_ENABLED", tc.replyOn)
			t.Setenv("XLH_ASSISTANT_REPLY_CACHE_TTL", tc.replyTTL)
			t.Setenv("XLH_KB_SEARCH_CACHE_ENABLED", tc.kbOn)
			t.Setenv("XLH_KB_SEARCH_CACHE_TTL", tc.kbTTL)
			if _, err := Load(); err != nil {
				t.Fatalf("expected valid bounds, got err=%v", err)
			}
		})
	}

	invalidCases := []struct {
		name string
		envK string
		envV string
	}{
		{"reply_enabled_invalid_bool", "XLH_ASSISTANT_REPLY_CACHE_ENABLED", "yes"},
		{"kb_enabled_invalid_bool", "XLH_KB_SEARCH_CACHE_ENABLED", "on"},
		{"reply_ttl_below_min_59s", "XLH_ASSISTANT_REPLY_CACHE_TTL", "59s"},
		{"reply_ttl_above_max_24h1s", "XLH_ASSISTANT_REPLY_CACHE_TTL", "24h1s"},
		{"kb_ttl_below_min_59s", "XLH_KB_SEARCH_CACHE_TTL", "59s"},
		{"kb_ttl_above_max_24h1s", "XLH_KB_SEARCH_CACHE_TTL", "24h1s"},
	}
	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			setMinimalValidConfigEnv(t)
			t.Setenv(tc.envK, tc.envV)
			if _, err := Load(); err == nil {
				t.Fatalf("expected error for %s=%q", tc.envK, tc.envV)
			}
		})
	}
}
