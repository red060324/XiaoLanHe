package config

import (
	"strings"
	"testing"
)

func TestLoadKnowledgeProviderConditionalValidation(t *testing.T) {
	t.Run("graphiti mode succeeds without LightRAG API key", func(t *testing.T) {
		t.Setenv("XLH_ENV", "local")
		t.Setenv("XLH_KNOWLEDGE_PROVIDER", "graphiti")
		t.Setenv("XLH_LIGHTRAG_API_KEY", "")
		t.Setenv("XLH_GRAPHITI_BASE_URL", "http://127.0.0.1:9622")
		t.Setenv("XLH_GRAPHITI_API_KEY", strings.Repeat("g", 32))
		t.Setenv("XLH_GRAPHITI_ALLOW_INSECURE", "true")
		t.Setenv("XLH_GRAPHITI_QUERY_TIMEOUT", "11s")

		cfg, err := loadAdvancedAI()
		if err != nil {
			t.Fatalf("loadAdvancedAI graphiti mode: %v", err)
		}
		if cfg.ActiveKnowledgeProvider() != "graphiti" {
			t.Fatalf("provider=%q want graphiti", cfg.ActiveKnowledgeProvider())
		}
		if cfg.ActiveKnowledgeQueryTimeout().Seconds() != 11 {
			t.Fatalf("query timeout=%v want 11s", cfg.ActiveKnowledgeQueryTimeout())
		}
	})

	t.Run("graphiti mode fails fast when API key missing or short", func(t *testing.T) {
		t.Setenv("XLH_ENV", "local")
		t.Setenv("XLH_KNOWLEDGE_PROVIDER", "graphiti")
		t.Setenv("XLH_GRAPHITI_BASE_URL", "http://127.0.0.1:9622")
		t.Setenv("XLH_GRAPHITI_API_KEY", "short")
		t.Setenv("XLH_GRAPHITI_ALLOW_INSECURE", "true")

		if _, err := loadAdvancedAI(); err == nil {
			t.Fatal("expected error for short XLH_GRAPHITI_API_KEY")
		}
	})

	t.Run("unknown provider fails fast", func(t *testing.T) {
		t.Setenv("XLH_ENV", "local")
		t.Setenv("XLH_KNOWLEDGE_PROVIDER", "unknown")
		if _, err := loadAdvancedAI(); err == nil {
			t.Fatal("expected error for invalid XLH_KNOWLEDGE_PROVIDER")
		}
	})
}
