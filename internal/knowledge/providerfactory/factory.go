package providerfactory

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/red060324/XiaoLanHe/internal/config"
	knowledgegraphiti "github.com/red060324/XiaoLanHe/internal/knowledge/repository/graphiti"
	knowledgeuc "github.com/red060324/XiaoLanHe/internal/knowledge/usecase"
)

// Built holds the active Graphiti knowledge Provider plus lifecycle hooks.
type Built struct {
	Name         string
	Provider     knowledgeuc.Provider
	Timeout      time.Duration
	QueryTimeout time.Duration
	RecoverStale func(context.Context) (int64, error)
	Shutdown     func(context.Context) error
}

// Build constructs the Graphiti + PostgreSQL TruthStore knowledge provider
// without leaking concrete adapter wiring across entry points.
func Build(cfg config.AdvancedAIConfig, truthStore knowledgeuc.TruthStore) (Built, error) {
	provider := strings.ToLower(strings.TrimSpace(cfg.KnowledgeProvider))
	if provider == "" {
		provider = "graphiti"
	}
	switch provider {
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

	case "lightrag":
		return Built{}, fmt.Errorf("XLH_KNOWLEDGE_PROVIDER=lightrag is no longer supported; migrate to graphiti")

	default:
		return Built{}, fmt.Errorf("unsupported XLH_KNOWLEDGE_PROVIDER %q (must be graphiti)", provider)
	}
}
