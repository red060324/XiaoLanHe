package main

import (
	"context"
	"strings"
	"testing"

	"github.com/red060324/XiaoLanHe/internal/knowledge/wiki"
)

func TestFilterSpecsByGamesAndReadBundleValidation(t *testing.T) {
	all := wiki.DefaultPageSpecs()
	filtered := filterSpecsByGames(all, "elden-ring, cyberpunk-2077")
	if len(filtered) != 8 {
		t.Fatalf("expected 8 specs for elden-ring (3) + cyberpunk-2077 (5), got %d", len(filtered))
	}
	for _, s := range filtered {
		if s.GameCode != "elden-ring" && s.GameCode != "cyberpunk-2077" {
			t.Fatalf("unexpected gameCode %q", s.GameCode)
		}
	}

	// Valid stdin JSON bundle
	b, err := readBundle("-", strings.NewReader(`{"version":"xlh-wiki-corpus-v1","documents":[{"gameCode":"elden-ring","title":"T","sourceType":"wiki_guide","contentText":"body"}]}`))
	if err != nil || len(b.Documents) != 1 {
		t.Fatalf("readBundle valid err=%v len=%d", err, len(b.Documents))
	}
	// Invalid JSON and empty documents must fail
	if _, err := readBundle("-", strings.NewReader(`{bad json`)); err == nil {
		t.Fatal("expected error on malformed bundle JSON")
	}
	if _, err := readBundle("-", strings.NewReader(`{"documents":[]}`)); err == nil {
		t.Fatal("expected error on empty bundle documents")
	}
}

func TestBuildKnowledgeProviderGraphitiOnly(t *testing.T) {
	t.Run("explicit lightrag fails fast with migration guidance", func(t *testing.T) {
		t.Setenv("XLH_KNOWLEDGE_PROVIDER", "lightrag")
		t.Setenv("XLH_DATABASE_URL", "")
		_, _, err := buildKnowledgeProvider(context.Background())
		if err == nil || !strings.Contains(err.Error(), "no longer supported") || !strings.Contains(err.Error(), "graphiti") {
			t.Fatalf("expected lightrag migration error, got %v", err)
		}
	})

	t.Run("unknown provider fails fast", func(t *testing.T) {
		t.Setenv("XLH_KNOWLEDGE_PROVIDER", "unknown")
		t.Setenv("XLH_DATABASE_URL", "")
		_, _, err := buildKnowledgeProvider(context.Background())
		if err == nil || !strings.Contains(err.Error(), "unsupported XLH_KNOWLEDGE_PROVIDER") {
			t.Fatalf("expected unsupported provider error, got %v", err)
		}
	})

	t.Run("empty provider defaults to graphiti and requires database URL", func(t *testing.T) {
		t.Setenv("XLH_KNOWLEDGE_PROVIDER", "")
		t.Setenv("XLH_DATABASE_URL", "")
		_, _, err := buildKnowledgeProvider(context.Background())
		if err == nil || !strings.Contains(err.Error(), "XLH_DATABASE_URL is required") {
			t.Fatalf("expected Graphiti database URL error when defaulting empty provider, got %v", err)
		}
	})
}
