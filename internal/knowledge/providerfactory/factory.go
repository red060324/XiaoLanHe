package providerfactory

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/red060324/XiaoLanHe/internal/config"
	knowledgegraphiti "github.com/red060324/XiaoLanHe/internal/knowledge/repository/graphiti"
	knowledgeuc "github.com/red060324/XiaoLanHe/internal/knowledge/usecase"
	platformmetrics "github.com/red060324/XiaoLanHe/internal/platform/metrics"
)

// BuildOptions carries optional runtime dependencies (such as Redis search cache
// and an explicit metrics registry) while keeping default Build() cache-free for
// offline CLIs and eval-live.
type BuildOptions struct {
	SearchCache        knowledgegraphiti.SearchCache
	SearchCacheEnabled bool
	SearchCacheTTL     time.Duration
	Metrics            *platformmetrics.Registry
}

// Built holds the active Graphiti knowledge Provider plus lifecycle hooks.
type Built struct {
	Name         string
	Provider     knowledgeuc.Provider
	Timeout      time.Duration
	QueryTimeout time.Duration
	RecoverStale func(context.Context) (int64, error)
	Shutdown     func(context.Context) error
	KBVersion    func(context.Context) (string, error)
}

// Build constructs the Graphiti + PostgreSQL TruthStore knowledge provider
// without attaching any Redis search cache (safe default for CLIs and eval-live).
func Build(cfg config.AdvancedAIConfig, truthStore knowledgeuc.TruthStore) (Built, error) {
	return BuildWithOptions(cfg, truthStore, BuildOptions{})
}

// BuildWithOptions constructs the Graphiti + PostgreSQL TruthStore knowledge
// provider with optional Redis search cache and metrics wiring.
func BuildWithOptions(cfg config.AdvancedAIConfig, truthStore knowledgeuc.TruthStore, opts BuildOptions) (Built, error) {
	provider := strings.ToLower(strings.TrimSpace(cfg.KnowledgeProvider))
	if provider == "" {
		provider = "graphiti"
	}
	switch provider {
	case "graphiti":
		grClient, err := knowledgegraphiti.NewClient(knowledgegraphiti.Config{
			BaseURL:            cfg.Graphiti.BaseURL,
			APIKey:             cfg.Graphiti.APIKey,
			AllowInsecure:      cfg.Graphiti.AllowInsecure,
			Timeout:            cfg.Graphiti.Timeout,
			QueryTimeout:       cfg.Graphiti.QueryTimeout,
			IngestTimeout:      cfg.Graphiti.IngestTimeout,
			Metrics:            opts.Metrics,
			SearchCache:        opts.SearchCache,
			SearchCacheEnabled: opts.SearchCacheEnabled,
			SearchCacheTTL:     opts.SearchCacheTTL,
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
			KBVersion:    grClient.CurrentKBVersion,
		}, nil

	case "lightrag":
		return Built{}, fmt.Errorf("XLH_KNOWLEDGE_PROVIDER=lightrag is no longer supported; migrate to graphiti")

	default:
		return Built{}, fmt.Errorf("unsupported XLH_KNOWLEDGE_PROVIDER %q (must be graphiti)", provider)
	}
}
