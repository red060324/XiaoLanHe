package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	knowledgeentity "github.com/red060324/XiaoLanHe/internal/knowledge/entity"
	knowledgeuc "github.com/red060324/XiaoLanHe/internal/knowledge/usecase"
)

type stubTruthStore struct{}

func (stubTruthStore) CreateOrGetDocument(context.Context, knowledgeuc.TruthDocument, []knowledgeuc.TruthEpisode) (knowledgeuc.TruthDocument, bool, bool, error) {
	return knowledgeuc.TruthDocument{}, false, false, nil
}
func (stubTruthStore) GetDocumentByID(context.Context, string) (knowledgeuc.TruthDocument, error) {
	return knowledgeuc.TruthDocument{}, knowledgeentity.ErrNotFound
}
func (stubTruthStore) GetDocumentBySourceKey(context.Context, string) (knowledgeuc.TruthDocument, error) {
	return knowledgeuc.TruthDocument{}, knowledgeentity.ErrNotFound
}
func (stubTruthStore) ListDocuments(context.Context, knowledgeentity.ListInput) (knowledgeentity.DocumentList, error) {
	return knowledgeentity.DocumentList{}, nil
}
func (stubTruthStore) GetTrack(context.Context, string) (knowledgeentity.Track, error) {
	return knowledgeentity.Track{}, knowledgeentity.ErrNotFound
}
func (stubTruthStore) ListDocumentEpisodes(context.Context, string) ([]knowledgeuc.TruthEpisode, error) {
	return nil, nil
}
func (stubTruthStore) MarkDocumentProcessing(context.Context, string) error { return nil }
func (stubTruthStore) UpdateEpisodeResult(context.Context, int64, string, string, string) error {
	return nil
}
func (stubTruthStore) FinalizeDocumentStatus(context.Context, string, string, string) error {
	return nil
}
func (stubTruthStore) RecoverStaleProcessing(context.Context) (int64, error) { return 0, nil }
func (stubTruthStore) DeleteDocument(context.Context, string) error          { return nil }
func (stubTruthStore) SearchEpisodesByTokens(context.Context, string, []string, []string, int) ([]knowledgeuc.TruthEpisodeCandidate, error) {
	return nil, nil
}
func (stubTruthStore) ResolveEpisodeSources(context.Context, []string) (map[string]knowledgeuc.TruthEpisodeSource, error) {
	return nil, nil
}
func (stubTruthStore) ListActiveGroupIDs(context.Context) ([]string, error) { return nil, nil }
func (stubTruthStore) CountDocumentsByStatus(context.Context) (map[string]int, error) {
	return map[string]int{}, nil
}

func TestIngestSteamFlagsDefaultsAndPhase3Compatibility(t *testing.T) {
	defaults, err := parseFlags(nil)
	if err != nil {
		t.Fatalf("parseFlags defaults: %v", err)
	}
	if defaults.withKnowledge {
		t.Fatal("cmd/ingest-steam must default --with-knowledge to false to prevent Steam hardware spec re-pollution")
	}
	if !defaults.waitLightRAG || defaults.lightragWaitTime != 180*time.Second {
		t.Fatalf("unexpected default legacy wait flags: wait=%v timeout=%v", defaults.waitLightRAG, defaults.lightragWaitTime)
	}

	custom, err := parseFlags([]string{"--with-knowledge=true", "--wait-lightrag=false", "--lightrag-wait-timeout=45s"})
	if err != nil {
		t.Fatalf("parseFlags custom: %v", err)
	}
	if !custom.withKnowledge || custom.waitLightRAG || custom.lightragWaitTime != 45*time.Second {
		t.Fatalf("unexpected parsed flags: %+v", custom)
	}
}

func TestBuildKnowledgeServiceGraphitiOnly(t *testing.T) {
	t.Run("explicit lightrag fails fast with migration guidance", func(t *testing.T) {
		t.Setenv("XLH_KNOWLEDGE_PROVIDER", "lightrag")
		_, _, err := buildKnowledgeService(context.Background(), stubTruthStore{})
		if err == nil || !strings.Contains(err.Error(), "no longer supported") || !strings.Contains(err.Error(), "graphiti") {
			t.Fatalf("expected lightrag migration error, got %v", err)
		}
	})

	t.Run("unknown provider fails fast", func(t *testing.T) {
		t.Setenv("XLH_KNOWLEDGE_PROVIDER", "unknown")
		_, _, err := buildKnowledgeService(context.Background(), stubTruthStore{})
		if err == nil || !strings.Contains(err.Error(), "unsupported XLH_KNOWLEDGE_PROVIDER") {
			t.Fatalf("expected unsupported provider error, got %v", err)
		}
	})

	t.Run("empty provider defaults to graphiti and verifies health", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/health" {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"status":"ok","graphiti_version":"1.0.1","falkordb_rss_bytes":1024}`))
				return
			}
			http.NotFound(w, r)
		}))
		defer srv.Close()

		t.Setenv("XLH_KNOWLEDGE_PROVIDER", "")
		t.Setenv("XLH_GRAPHITI_BASE_URL", srv.URL)
		t.Setenv("XLH_GRAPHITI_API_KEY", strings.Repeat("g", 32))
		t.Setenv("XLH_GRAPHITI_ALLOW_INSECURE", "true")
		t.Setenv("XLH_GRAPHITI_INGEST_TIMEOUT", "90s")

		svc, shutdown, err := buildKnowledgeService(context.Background(), stubTruthStore{})
		if err != nil {
			t.Fatalf("buildKnowledgeService default graphiti: %v", err)
		}
		defer shutdown()
		if svc == nil {
			t.Fatal("expected non-nil knowledge service")
		}
	})
}
