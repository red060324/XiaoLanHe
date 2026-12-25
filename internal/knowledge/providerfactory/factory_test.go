package providerfactory

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/red060324/XiaoLanHe/internal/config"
	"github.com/red060324/XiaoLanHe/internal/knowledge/entity"
	knowledgeuc "github.com/red060324/XiaoLanHe/internal/knowledge/usecase"
)

type stubTruthStore struct{}

func (stubTruthStore) CreateOrGetDocument(context.Context, knowledgeuc.TruthDocument, []knowledgeuc.TruthEpisode) (knowledgeuc.TruthDocument, bool, bool, error) {
	return knowledgeuc.TruthDocument{}, false, false, nil
}
func (stubTruthStore) GetDocumentByID(context.Context, string) (knowledgeuc.TruthDocument, error) {
	return knowledgeuc.TruthDocument{}, entity.ErrNotFound
}
func (stubTruthStore) GetDocumentBySourceKey(context.Context, string) (knowledgeuc.TruthDocument, error) {
	return knowledgeuc.TruthDocument{}, entity.ErrNotFound
}
func (stubTruthStore) ListDocuments(context.Context, entity.ListInput) (entity.DocumentList, error) {
	return entity.DocumentList{}, nil
}
func (stubTruthStore) GetTrack(context.Context, string) (entity.Track, error) {
	return entity.Track{}, entity.ErrNotFound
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

func validLightRAGCfg() config.LightRAGConfig {
	return config.LightRAGConfig{
		BaseURL:          "http://127.0.0.1:9621",
		APIKey:           strings.Repeat("a", 32),
		Workspace:        "xiaolanhe_v1",
		WorkingDirectory: "/app/data/rag_storage",
		KVStorage:        "PGKVStorage",
		VectorStorage:    "PGVectorStorage",
		GraphStorage:     "PGGraphStorage",
		DocStatusStorage: "PGDocStatusStorage",
		FenceMode:        "none",
		AllowInsecure:    true,
		Timeout:          15 * time.Second,
		QueryTimeout:     6 * time.Second,
	}
}

func TestV11ProviderFactorySelectionAndFailFast(t *testing.T) {
	t.Run("empty defaults to lightrag", func(t *testing.T) {
		built, err := Build(config.AdvancedAIConfig{LightRAG: validLightRAGCfg()}, nil)
		if err != nil {
			t.Fatalf("Build default lightrag: %v", err)
		}
		if built.Name != "lightrag" || built.Provider == nil || built.QueryTimeout != 6*time.Second {
			t.Fatalf("unexpected built: %+v", built)
		}
	})

	t.Run("explicit lightrag succeeds", func(t *testing.T) {
		built, err := Build(config.AdvancedAIConfig{KnowledgeProvider: "lightrag", LightRAG: validLightRAGCfg()}, nil)
		if err != nil || built.Name != "lightrag" {
			t.Fatalf("Build lightrag: built=%+v err=%v", built, err)
		}
	})

	t.Run("explicit graphiti succeeds and wires QueryTimeout", func(t *testing.T) {
		built, err := Build(config.AdvancedAIConfig{
			KnowledgeProvider: "graphiti",
			Graphiti: config.GraphitiConfig{
				BaseURL:       "http://127.0.0.1:9622",
				APIKey:        strings.Repeat("b", 32),
				AllowInsecure: true,
				Timeout:       20 * time.Second,
				QueryTimeout:  9 * time.Second,
			},
		}, stubTruthStore{})
		if err != nil {
			t.Fatalf("Build graphiti: %v", err)
		}
		defer func() { _ = built.Shutdown(context.Background()) }()
		if built.Name != "graphiti" || built.QueryTimeout != 9*time.Second {
			t.Fatalf("unexpected graphiti built: %+v", built)
		}
	})

	t.Run("unknown provider fails fast", func(t *testing.T) {
		if _, err := Build(config.AdvancedAIConfig{KnowledgeProvider: "unknown"}, stubTruthStore{}); err == nil {
			t.Fatal("expected error for unknown provider")
		}
	})

	t.Run("graphiti missing base URL or short API key fails fast", func(t *testing.T) {
		if _, err := Build(config.AdvancedAIConfig{
			KnowledgeProvider: "graphiti",
			Graphiti: config.GraphitiConfig{
				BaseURL:       "",
				APIKey:        strings.Repeat("b", 32),
				AllowInsecure: true,
			},
		}, stubTruthStore{}); err == nil {
			t.Fatal("expected error for missing graphiti BaseURL")
		}
		if _, err := Build(config.AdvancedAIConfig{
			KnowledgeProvider: "graphiti",
			Graphiti: config.GraphitiConfig{
				BaseURL:       "http://127.0.0.1:9622",
				APIKey:        "short",
				AllowInsecure: true,
			},
		}, stubTruthStore{}); err == nil {
			t.Fatal("expected error for short graphiti APIKey")
		}
		if _, err := Build(config.AdvancedAIConfig{
			KnowledgeProvider: "graphiti",
			Graphiti: config.GraphitiConfig{
				BaseURL:       "http://127.0.0.1:9622",
				APIKey:        strings.Repeat("b", 32),
				AllowInsecure: true,
			},
		}, nil); err == nil {
			t.Fatal("expected error when truth store is nil")
		}
	})
}
