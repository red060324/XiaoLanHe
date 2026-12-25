package providerfactory

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/red060324/XiaoLanHe/internal/config"
	knowledgegraphiti "github.com/red060324/XiaoLanHe/internal/knowledge/repository/graphiti"
	knowledgelightrag "github.com/red060324/XiaoLanHe/internal/knowledge/repository/lightrag"
	knowledgeuc "github.com/red060324/XiaoLanHe/internal/knowledge/usecase"
)

// Built holds the active knowledge Provider plus lifecycle hooks for the
// selected XLH_KNOWLEDGE_PROVIDER implementation (lightrag or graphiti).
type Built struct {
	Name         string
	Provider     knowledgeuc.Provider
	Timeout      time.Duration
	QueryTimeout time.Duration
	RecoverStale func(context.Context) (int64, error)
	Shutdown     func(context.Context) error
}

// Build constructs the configured knowledge provider without leaking concrete
// LightRAG or Graphiti adapter selection across entry points.
func Build(cfg config.AdvancedAIConfig, truthStore knowledgeuc.TruthStore) (Built, error) {
	provider := strings.ToLower(strings.TrimSpace(cfg.KnowledgeProvider))
	if provider == "" {
		provider = "lightrag"
	}
	switch provider {
	case "lightrag":
		lrClient, err := knowledgelightrag.NewClient(knowledgelightrag.Config{
			BaseURL:             cfg.LightRAG.BaseURL,
			APIKey:              cfg.LightRAG.APIKey,
			Workspace:           cfg.LightRAG.Workspace,
			WorkingDirectory:    cfg.LightRAG.WorkingDirectory,
			CoreVersion:         cfg.LightRAG.CoreVersion,
			APIVersion:          cfg.LightRAG.APIVersion,
			KVStorage:           cfg.LightRAG.KVStorage,
			VectorStorage:       cfg.LightRAG.VectorStorage,
			GraphStorage:        cfg.LightRAG.GraphStorage,
			DocStatusStorage:    cfg.LightRAG.DocStatusStorage,
			ExpectedWorkers:     cfg.LightRAG.ExpectedWorkers,
			FenceMode:           cfg.LightRAG.FenceMode,
			FencePath:           cfg.LightRAG.FencePath,
			FenceGeneration:     cfg.LightRAG.FenceGeneration,
			FenceContractSHA256: cfg.LightRAG.FenceContractSHA256,
			AllowInsecure:       cfg.LightRAG.AllowInsecure,
			Timeout:             cfg.LightRAG.Timeout,
		})
		if err != nil {
			return Built{}, fmt.Errorf("configure lightrag provider: %w", err)
		}
		return Built{
			Name:         "lightrag",
			Provider:     lrClient,
			Timeout:      cfg.LightRAG.Timeout,
			QueryTimeout: cfg.LightRAG.QueryTimeout,
			RecoverStale: func(context.Context) (int64, error) { return 0, nil },
			Shutdown:     func(context.Context) error { return nil },
		}, nil

	case "graphiti":
		grClient, err := knowledgegraphiti.NewClient(knowledgegraphiti.Config{
			BaseURL:       cfg.Graphiti.BaseURL,
			APIKey:        cfg.Graphiti.APIKey,
			AllowInsecure: cfg.Graphiti.AllowInsecure,
			Timeout:       cfg.Graphiti.Timeout,
			QueryTimeout:  cfg.Graphiti.QueryTimeout,
			IngestTimeout: cfg.Graphiti.IngestTimeout,
		}, truthStore)
		if err != nil {
			return Built{}, fmt.Errorf("configure graphiti provider: %w", err)
		}
		return Built{
			Name:         "graphiti",
			Provider:     grClient,
			Timeout:      cfg.Graphiti.Timeout,
			QueryTimeout: cfg.Graphiti.QueryTimeout,
			RecoverStale: grClient.RecoverStaleProcessing,
			Shutdown:     grClient.Shutdown,
		}, nil

	default:
		return Built{}, fmt.Errorf("unsupported XLH_KNOWLEDGE_PROVIDER %q (must be lightrag or graphiti)", provider)
	}
}
