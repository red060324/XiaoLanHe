package main

import (
	"context"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/cloudwego/eino-ext/components/model/openai"
	redisclient "github.com/redis/go-redis/v9"

	accountentry "github.com/red060324/XiaoLanHe/internal/account/entry"
	"github.com/red060324/XiaoLanHe/internal/account/repository/password"
	accountredis "github.com/red060324/XiaoLanHe/internal/account/repository/redis"
	account "github.com/red060324/XiaoLanHe/internal/account/usecase"
	einoadapter "github.com/red060324/XiaoLanHe/internal/adapter/eino"
	"github.com/red060324/XiaoLanHe/internal/adapter/steamprice"
	"github.com/red060324/XiaoLanHe/internal/adapter/webfetch"
	"github.com/red060324/XiaoLanHe/internal/adapter/websearch"
	adminevalentry "github.com/red060324/XiaoLanHe/internal/admineval/entry"
	adminevalruntime "github.com/red060324/XiaoLanHe/internal/admineval/repository/runtime"
	admineval "github.com/red060324/XiaoLanHe/internal/admineval/usecase"
	adminobsentry "github.com/red060324/XiaoLanHe/internal/adminobs/entry"
	adminobsruntime "github.com/red060324/XiaoLanHe/internal/adminobs/repository/runtime"
	adminobs "github.com/red060324/XiaoLanHe/internal/adminobs/usecase"
	adminopsentry "github.com/red060324/XiaoLanHe/internal/adminops/entry"
	adminops "github.com/red060324/XiaoLanHe/internal/adminops/usecase"
	quotahttp "github.com/red060324/XiaoLanHe/internal/aiquota/entry"
	quota "github.com/red060324/XiaoLanHe/internal/aiquota/usecase"
	assistantagent "github.com/red060324/XiaoLanHe/internal/assistant/agent/eino"
	assistantentity "github.com/red060324/XiaoLanHe/internal/assistant/entity"
	assistantentry "github.com/red060324/XiaoLanHe/internal/assistant/entry"
	assistantlightrag "github.com/red060324/XiaoLanHe/internal/assistant/repository/lightrag"
	assistantredis "github.com/red060324/XiaoLanHe/internal/assistant/repository/redis"
	assistantskill "github.com/red060324/XiaoLanHe/internal/assistant/skill"
	assistantuc "github.com/red060324/XiaoLanHe/internal/assistant/usecase"
	catalogentry "github.com/red060324/XiaoLanHe/internal/catalog/entry"
	catalog "github.com/red060324/XiaoLanHe/internal/catalog/usecase"
	communityentry "github.com/red060324/XiaoLanHe/internal/community/entry"
	communityembed "github.com/red060324/XiaoLanHe/internal/community/repository/embedding"
	communityredis "github.com/red060324/XiaoLanHe/internal/community/repository/redis"
	community "github.com/red060324/XiaoLanHe/internal/community/usecase"
	"github.com/red060324/XiaoLanHe/internal/config"
	"github.com/red060324/XiaoLanHe/internal/entry"
	flashentry "github.com/red060324/XiaoLanHe/internal/flashsale/entry"
	flashorder "github.com/red060324/XiaoLanHe/internal/flashsale/repository/order"
	flashredis "github.com/red060324/XiaoLanHe/internal/flashsale/repository/redis"
	flashmq "github.com/red060324/XiaoLanHe/internal/flashsale/repository/rocketmq"
	flashsale "github.com/red060324/XiaoLanHe/internal/flashsale/usecase"
	knowledgeentry "github.com/red060324/XiaoLanHe/internal/knowledge/entry"
	knowledgefactory "github.com/red060324/XiaoLanHe/internal/knowledge/providerfactory"
	knowledgeredis "github.com/red060324/XiaoLanHe/internal/knowledge/repository/redis"
	knowledgewebfetch "github.com/red060324/XiaoLanHe/internal/knowledge/repository/webfetch"
	knowledgeuc "github.com/red060324/XiaoLanHe/internal/knowledge/usecase"
	orderentry "github.com/red060324/XiaoLanHe/internal/order/entry"
	order "github.com/red060324/XiaoLanHe/internal/order/usecase"
	"github.com/red060324/XiaoLanHe/internal/platform/aiusage"
	platformmetrics "github.com/red060324/XiaoLanHe/internal/platform/metrics"
	"github.com/red060324/XiaoLanHe/internal/platform/telemetry"
	promotionentry "github.com/red060324/XiaoLanHe/internal/promotion/entry"
	promotion "github.com/red060324/XiaoLanHe/internal/promotion/usecase"
	"github.com/red060324/XiaoLanHe/internal/storage"
	"github.com/red060324/XiaoLanHe/internal/usecase"
)

func observationBuffers() (*telemetry.LogRingBuffer, *telemetry.TraceRingBuffer) {
	logRing := telemetry.NewLogRingBuffer(telemetry.DefaultLogRingCapacity)
	// Reserve 64 KiB of the existing 4 MiB observation budget for fixed
	// AI usage and admission state. Keep the existing entry count cap.
	logRing.SetMaxBytes(telemetry.DefaultLogRingMaxBytes - (64 << 10))
	traceRing := telemetry.NewTraceRingBuffer(telemetry.DefaultTraceRingCapacity)
	return logRing, traceRing
}

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("load configuration", "error", err)
		os.Exit(1)
	}
	logRing, traceRing := observationBuffers()
	shutdownTelemetry, telErr := telemetry.Setup(context.Background(), telemetry.Config{
		Enabled:        cfg.Observability.Enabled,
		OTLPEndpoint:   cfg.Observability.OTLPEndpoint,
		ServiceName:    cfg.Observability.ServiceName,
		SampleRatio:    cfg.Observability.SampleRatio,
		LocalTraceRing: traceRing,
	})
	otelExportActive := cfg.Observability.Enabled
	if telErr != nil {
		otelExportActive = false
		if localShutdown, localErr := telemetry.Setup(context.Background(), telemetry.Config{
			Enabled:        false,
			ServiceName:    cfg.Observability.ServiceName,
			LocalTraceRing: traceRing,
		}); localErr == nil {
			shutdownTelemetry = localShutdown
			defer func() {
				shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer shutdownCancel()
				_ = shutdownTelemetry(shutdownCtx)
			}()
		}
		slog.SetDefault(slog.New(telemetry.NewObservabilitySlogHandler(slog.NewTextHandler(os.Stderr, nil), logRing, false, cfg.Observability.ServiceName)))
		slog.Warn("initialize telemetry degraded; continuing with local trace ring only", "error", telErr)
	} else {
		slog.SetDefault(slog.New(telemetry.NewObservabilitySlogHandler(slog.NewTextHandler(os.Stderr, nil), logRing, cfg.Observability.Enabled, cfg.Observability.ServiceName)))
		defer func() {
			shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer shutdownCancel()
			_ = shutdownTelemetry(shutdownCtx)
		}()
	}

	var stores *storage.Bundle
	err = runStartupPhase(databaseStartupTimeout, func(ctx context.Context) error {
		var openErr error
		stores, openErr = storage.Open(ctx, cfg.DatabaseURL, cfg.Database)
		return openErr
	})
	if err != nil {
		slog.Error("connect database", "outcome", "dependency_unavailable", "error", err)
		os.Exit(1)
	}
	defer stores.Close()
	if err := runStartupPhase(migrationStartupTimeout(cfg.Database.MigrationLockTimeout), func(ctx context.Context) error {
		return stores.Migrate(ctx)
	}); err != nil {
		slog.Error("initialize database", "outcome", "migration_failed", "error", err)
		os.Exit(1)
	}
	platformmetrics.Default().BindPostgresPool(func() platformmetrics.PostgresPoolObservation {
		st := stores.PoolStats()
		return platformmetrics.PostgresPoolObservation{
			MaxConnections:           st.MaxConnections,
			TotalConnections:         st.TotalConnections,
			AcquiredConnections:      st.AcquiredConnections,
			IdleConnections:          st.IdleConnections,
			EmptyAcquireCount:        st.EmptyAcquireCount,
			EmptyAcquireWaitDuration: st.EmptyAcquireWaitDuration,
			CanceledAcquireCount:     st.CanceledAcquireCount,
		}
	})
	if applied, countErr := stores.AppliedMigrations(context.Background()); countErr == nil {
		platformmetrics.Default().SetPostgresMigrations(applied)
	}

	redisOptions, err := redisclient.ParseURL(cfg.Redis.URL)
	if err != nil {
		slog.Error("parse Redis configuration", "outcome", "invalid_configuration")
		os.Exit(1)
	}
	redisConnection := redisclient.NewClient(redisOptions)
	defer redisConnection.Close()
	redisPing := func(checkCtx context.Context) error {
		return redisConnection.Ping(checkCtx).Err()
	}
	if err := runStartupPhase(dependencyStartupTimeout, redisPing); err != nil {
		slog.Error("ping Redis", "outcome", "dependency_unavailable")
		os.Exit(1)
	}

	answerTemperature := float32(cfg.AITemperature)
	structuredTemperature := float32(cfg.AIStructuredTemperature)
	structuredModelName := cfg.AIFastModel
	if structuredModelName == "" {
		structuredModelName = cfg.AIModel
	}
	var providerAnswerModel *openai.ChatModel
	var providerStructuredModel *openai.ChatModel
	err = runStartupPhase(componentConstructionTimeout, func(ctx context.Context) error {
		var modelErr error
		providerAnswerModel, modelErr = openai.NewChatModel(ctx, &openai.ChatModelConfig{
			APIKey:      cfg.AIAPIKey,
			BaseURL:     cfg.AIBaseURL,
			Model:       cfg.AIModel,
			Timeout:     cfg.AITimeout,
			Temperature: &answerTemperature,
			ExtraFields: map[string]any{"enable_thinking": false},
		})
		if modelErr != nil {
			return modelErr
		}
		providerStructuredModel, modelErr = openai.NewChatModel(ctx, &openai.ChatModelConfig{
			APIKey:      cfg.AIAPIKey,
			BaseURL:     cfg.AIBaseURL,
			Model:       structuredModelName,
			Timeout:     cfg.AITimeout,
			Temperature: &structuredTemperature,
			ExtraFields: map[string]any{"enable_thinking": false},
		})
		return modelErr
	})
	if err != nil {
		slog.Error("create chat model", "error", err)
		os.Exit(1)
	}
	platformmetrics.Default().ConfigureAIPricing(cfg.AIBaseURL, cfg.AIModel, structuredModelName)
	answerChatModel := einoadapter.ObserveModelRole(providerAnswerModel, platformmetrics.Default(), aiusage.Answer)
	structuredChatModel := einoadapter.ObserveModelRole(providerStructuredModel, platformmetrics.Default(), aiusage.Structured)

	assistantRedis, redisStoreErr := assistantredis.NewStore(redisConnection, cfg.Redis.KeyPrefix)
	if redisStoreErr != nil {
		slog.Error("initialize assistant Redis store", "error", redisStoreErr)
		os.Exit(1)
	}
	assistantProfileStore := assistantredis.NewCachedProfileStore(assistantRedis, stores.Profile)
	builtKnowledge, clientErr := knowledgefactory.BuildWithOptions(
		cfg.AdvancedAI,
		stores.KnowledgeTruth,
		buildKnowledgeCacheOptions(cfg.Cache, redisConnection, cfg.Redis.KeyPrefix),
	)
	if clientErr != nil {
		slog.Error("configure knowledge provider", "provider", cfg.AdvancedAI.ActiveKnowledgeProvider(), "outcome", "invalid_configuration")
		os.Exit(1)
	}
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = builtKnowledge.Shutdown(shutdownCtx)
	}()
	if recoverCtx, recoverCancel := context.WithTimeout(context.Background(), 5*time.Second); true {
		if recovered, recoverErr := builtKnowledge.RecoverStale(recoverCtx); recoverErr != nil {
			slog.Warn("recover stale knowledge ingestion failed", "provider", builtKnowledge.Name, "error_class", telemetry.ErrorClass(recoverErr))
		} else if recovered > 0 {
			slog.Info("recovered stale knowledge ingestion documents", "provider", builtKnowledge.Name, "count", recovered)
		}
		recoverCancel()
	}
	knowledgeService := knowledgeuc.NewService(builtKnowledge.Provider)
	if readyErr := runStartupPhase(builtKnowledge.Timeout, knowledgeService.Ready); readyErr != nil {
		slog.Error("verify knowledge provider", "provider", builtKnowledge.Name, "outcome", "dependency_unavailable")
		os.Exit(1)
	}
	researchKnowledge := assistantlightrag.NewSearchAdapter(knowledgeService)
	searxClient := websearch.NewSearXNGWithLimit(cfg.SearchEnabled, cfg.SearchEndpoint, cfg.SearchTimeout, cfg.SearchMaxResults)
	tavilySearchClient := websearch.NewTavilySearch(websearch.TavilyConfig{
		Enabled:     cfg.SearchEnabled,
		BaseURL:     cfg.TavilySearch.BaseURL,
		APIKey:      cfg.TavilySearch.APIKey,
		SearchDepth: cfg.TavilySearch.SearchDepth,
		Timeout:     max(cfg.SearchTimeout, cfg.DeepSearch.WebTimeout),
		MaxResults:  cfg.SearchMaxResults,
	})
	var searchClient usecase.WebSearchClient
	switch cfg.SearchProvider {
	case "searxng":
		searchClient = websearch.NewFallbackSearch(cfg.SearchEnabled, "searxng", searxClient, nil)
	case "tavily":
		searchClient = websearch.NewFallbackSearch(cfg.SearchEnabled, "tavily", tavilySearchClient, nil)
	default:
		if cfg.TavilySearch.APIKey != "" {
			searchClient = websearch.NewFallbackSearch(cfg.SearchEnabled, "auto", tavilySearchClient, searxClient)
		} else {
			searchClient = websearch.NewFallbackSearch(cfg.SearchEnabled, "auto", searxClient, nil)
		}
	}
	search := usecase.NewWebSearch(searchClient)

	pageCache := webfetch.NewRedisPageCache(redisConnection, cfg.Redis.KeyPrefix, cfg.WebFetch.CacheTTL)
	naiveFetcher := webfetch.NewNaiveFetcher(webfetch.NaiveConfig{
		Timeout:       cfg.WebFetch.NaiveTimeout,
		MinValidChars: cfg.WebFetch.MinValidChars,
	})
	fastNaiveFetcher := webfetch.NewNaiveFetcher(webfetch.NaiveConfig{
		Timeout:       min(cfg.WebFetch.NaiveTimeout, 2200*time.Millisecond),
		MinValidChars: cfg.WebFetch.MinValidChars,
	})
	var tavilyFetcher webfetch.Fetcher
	if cfg.TavilySearch.APIKey != "" {
		tavilyFetcher = webfetch.NewTavilyFetcher(webfetch.TavilyFetchConfig{
			BaseURL:       cfg.TavilySearch.BaseURL,
			APIKey:        cfg.TavilySearch.APIKey,
			Timeout:       cfg.WebFetch.TavilyTimeout,
			MinValidChars: max(80, cfg.WebFetch.MinValidChars/2),
		})
	}
	chainFetcher, fastNaiveChain, tavilyFallbackChain := buildAssistantWebFetchers(
		cfg.WebFetch,
		pageCache,
		naiveFetcher,
		fastNaiveFetcher,
		tavilyFetcher,
	)

	accountService := account.NewService(stores.Account, password.HybridHasher{}, 7*24*time.Hour).
		WithAuthLimiter(accountredis.NewAuthLimiter(redisConnection, cfg.Redis.KeyPrefix))
	catalogService := catalog.NewService(stores.Catalog)
	communityCache := communityredis.NewStore(redisConnection, cfg.Redis.KeyPrefix)
	communityService := community.NewService(stores.Community, catalogService).WithRecommendCache(communityCache)
	if embedStore, ok := stores.Community.(communityembed.PostEmbeddingStore); ok {
		embedBase := strings.TrimSpace(os.Getenv("XLH_EMBEDDING_BASE_URL"))
		if embedBase == "" {
			embedBase = cfg.AIBaseURL
		}
		embedKey := strings.TrimSpace(os.Getenv("XLH_EMBEDDING_API_KEY"))
		if embedKey == "" {
			embedKey = cfg.AIAPIKey
		}
		embedModel := strings.TrimSpace(os.Getenv("XLH_EMBEDDING_MODEL"))
		if embedClient := communityembed.NewClient(communityembed.Config{
			BaseURL: embedBase,
			APIKey:  embedKey,
			Model:   embedModel,
		}); embedClient != nil {
			embedWorker := communityembed.NewAsyncWorker(embedClient, embedStore, 128)
			defer embedWorker.Stop()
			communityService.WithEmbeddingEnqueuer(embedWorker)
		}
	}
	nodes := einoadapter.NewModelNodes(answerChatModel, cfg.AIModel, cfg.DirectPrompt, cfg.SynthesisPrompt)
	registry, registryErr := assistantskill.Load(assistantentity.BudgetLimit{
		ModelCalls: cfg.AdvancedAI.MaxModelCalls, ToolCalls: cfg.AdvancedAI.MaxToolCalls,
		Delegations: cfg.AdvancedAI.MaxDelegations, TimeoutMilliseconds: cfg.AdvancedAI.OverallTimeout.Milliseconds(),
	})
	if registryErr != nil {
		slog.Error("load assistant skills", "outcome", "invalid_configuration")
		os.Exit(1)
	}
	webAdapter := assistantagent.NewWebAdapter(search)
	parallelRetriever := assistantuc.NewParallelRetriever(
		catalogService,
		researchKnowledge,
		assistantagent.NewForumAdapter(communityService),
		webAdapter,
		assistantuc.ParallelRetrievalConfig{
			LightRAGTimeout: builtKnowledge.QueryTimeout,
			WebTimeout:      cfg.SearchTimeout,
			WebEnabled:      cfg.SearchEnabled,
		},
	)
	deepSearchNodes := assistantagent.NewDeepSearchNodes(structuredChatModel)
	deepSearchCfg := assistantuc.DeepSearchConfig{
		OverallTimeout:     cfg.DeepSearch.Timeout,
		SearchTimeout:      cfg.DeepSearch.WebTimeout,
		SearchMaxResults:   cfg.DeepSearch.MaxResults,
		MaxRounds:          cfg.DeepSearch.MaxRounds,
		PerRoundFetch:      cfg.DeepSearch.PerRoundFetch,
		MaxFetchedPages:    cfg.DeepSearch.MaxFetchedPages,
		MaxModelCalls:      cfg.DeepSearch.MaxModelCalls,
		MaxToolCalls:       cfg.DeepSearch.MaxToolCalls,
		PassthroughChars:   cfg.WebFetch.PassthroughChars,
		ExtractTargetChars: cfg.WebFetch.ExtractTargetChars,
		ExtractTimeout:     cfg.WebFetch.TavilyTimeout,
		WebEnabled:         cfg.SearchEnabled,
	}
	webPageFetchAdapter := assistantagent.NewWebPageFetchAdapter(chainFetcher)
	knowledgeService.WithURLFetcher(knowledgewebfetch.NewFetcher(chainFetcher))
	deepSearchFallback := assistantuc.NewDeepSearchExecutor(
		deepSearchNodes,
		deepSearchNodes,
		parallelRetriever,
		webAdapter,
		webPageFetchAdapter,
		deepSearchCfg,
	)
	steamPriceClient := steamprice.NewClient(
		steamprice.Config{
			Timeout:   cfg.SteamPrice.Timeout,
			SearchTTL: cfg.SteamPrice.SearchTTL,
			PriceTTL:  cfg.SteamPrice.PriceTTL,
			Regions:   cfg.SteamPrice.Regions,
		},
		steamprice.NewRedisCache(redisConnection, cfg.Redis.KeyPrefix),
	)
	deepSearchRunner := assistantagent.NewReActDeepSearchAgent(
		structuredChatModel,
		deepSearchNodes,
		parallelRetriever,
		webAdapter,
		webPageFetchAdapter,
		deepSearchFallback,
		deepSearchCfg,
	).WithLivePriceSearcher(steamPriceClient)
	unifiedAssistant, assistantErr := assistantuc.NewUnifiedAssistant(
		assistantagent.NewTriageNode(structuredChatModel),
		parallelRetriever,
		catalogService,
		nodes,
		registry,
		assistantProfileStore,
		assistantuc.UnifiedConfig{
			Limit: assistantentity.BudgetLimit{
				ModelCalls: cfg.AdvancedAI.MaxModelCalls, ToolCalls: cfg.AdvancedAI.MaxToolCalls,
				Delegations: cfg.AdvancedAI.MaxDelegations, TimeoutMilliseconds: cfg.AdvancedAI.OverallTimeout.Milliseconds(),
			},
			WebEnabled: cfg.SearchEnabled,
		},
	)
	if assistantErr != nil {
		slog.Error("create unified assistant", "outcome", "invalid_configuration")
		os.Exit(1)
	}
	unifiedAssistant.WithWorkingState(assistantRedis).
		WithCorrectiveReplan(assistantagent.NewCorrectiveReplanNode(structuredChatModel)).
		WithDeepSearch(deepSearchRunner).
		WithFastWebFetcher(assistantagent.NewWebPageFetchAdapter(fastNaiveChain)).
		WithLivePriceSearcher(steamPriceClient)
	if tavilyFallbackChain != nil {
		unifiedAssistant.WithFallbackWebFetcher(assistantagent.NewWebPageFetchAdapter(tavilyFallbackChain))
	}
	if cfg.Cache.AssistantReplyEnabled {
		unifiedAssistant.WithReplyCache(
			assistantredis.NewReplyCache(redisConnection, cfg.Redis.KeyPrefix),
			assistantuc.ReplyCacheConfig{
				Enabled:      true,
				TTL:          cfg.Cache.AssistantReplyTTL,
				WebTTL:       cfg.Cache.EffectiveAssistantWebReplyTTL(),
				Model:        cfg.AIModel,
				FastModel:    structuredModelName,
				PromptDigest: assistantuc.PromptFingerprint(cfg.DirectPrompt, cfg.SynthesisPrompt),
				WebEnabled:   cfg.SearchEnabled,
				KBVersion:    builtKnowledge.KBVersion,
			},
		)
	}
	chatService := usecase.NewChat(stores.Conversation, unifiedAssistant).
		WithTitleGenerator(assistantagent.NewTitleNode(structuredChatModel))
	memory, memoryErr := assistantuc.NewMemoryService(
		stores.Memory,
		assistantagent.NewSummaryNode(structuredChatModel),
		assistantuc.MemoryConfig{
			Threshold: cfg.AdvancedAI.SummaryThreshold, SummaryCap: cfg.AdvancedAI.SummaryCap, RecentWindow: cfg.AdvancedAI.RecentWindow,
			PromptVersion: cfg.AdvancedAI.SummaryPromptVersion, Timeout: cfg.AdvancedAI.SummaryTimeout,
		},
	)
	if memoryErr != nil {
		slog.Error("configure conversation memory", "outcome", "invalid_configuration")
		os.Exit(1)
	}
	prefExtractorNode := assistantagent.NewPreferenceExtractorNode(structuredChatModel)
	preferenceExtractor := assistantuc.NewPreferenceExtractor(
		stores.MemoryExtractor,
		assistantProfileStore,
		prefExtractorNode,
		assistantuc.PreferenceExtractorConfig{Timeout: cfg.AdvancedAI.SummaryTimeout},
	)
	asyncMemory := assistantuc.NewAsyncMemoryQueue(memory, assistantRedis, assistantuc.AsyncMemoryConfig{}).
		WithPostHook(preferenceExtractor.PostHook())
	defer func() {
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer shutdownCancel()
		_ = asyncMemory.Shutdown(shutdownCtx)
	}()
	chatService.WithMemory(asyncMemory)
	quotaService := quota.New(stores.AIQuota, cfg.AIQuota.Secret)
	var quotaGate *quotahttp.Gate
	if cfg.AIQuota.Enabled {
		quotaGate = quotahttp.New(quotaService, cfg.AIQuota.TrustedProxies, platformmetrics.Default())
	}
	server := entry.NewHTTPWithQuota(cfg.Address, chatService, search, accountService, quotaGate)
	server.RegisterMetrics(cfg.MetricsToken, platformmetrics.Default())
	accountentry.NewHTTP(accountService, cfg.CookieSecure, cfg.PublicOrigin).Register(server.Router())
	adminopsentry.NewHTTP(adminops.NewService(stores.AdminOps), accountService).Register(server.Router())
	assistantentry.NewProfileHTTP(assistantuc.NewProfileService(assistantProfileStore), accountService, cfg.PublicOrigin).Register(server.Router())
	knowledgeentry.NewHTTP(knowledgeService, accountService, cfg.PublicOrigin).WithQuota(quotaGate).Register(server.Router())
	catalogentry.NewHTTP(catalogService, accountService, cfg.PublicOrigin).Register(server.Router())
	communityentry.NewHTTP(communityService, accountService, cfg.PublicOrigin).Register(server.Router())
	promotionService := promotion.NewService(stores.Promotion)
	promotionentry.NewHTTP(promotionService, accountService, cfg.PublicOrigin).Register(server.Router())
	orderService := order.NewService(stores.Order, catalogService, promotionService)
	orderentry.NewHTTP(orderService, accountService, cfg.PublicOrigin).Register(server.Router())
	var namedProbes []adminobs.NamedProbe
	if cfg.FlashSale.Enabled {
		redisStore, err := flashredis.NewStore(redisConnection, cfg.Redis.KeyPrefix, cfg.FlashSale.RedisRecoveryGrace)
		if err != nil {
			slog.Error("initialize flash sale Redis", "error", err)
			os.Exit(1)
		}
		if err := runStartupPhase(dependencyStartupTimeout, redisStore.LoadScripts); err != nil {
			slog.Error("load flash sale Redis scripts", "outcome", "dependency_unavailable")
			os.Exit(1)
		}
		flashStore := stores.FlashSale
		mqConfig := flashmq.Config{
			NameServers: cfg.FlashSale.RocketMQNameServers, AccessKey: cfg.FlashSale.RocketMQAccessKey, SecretKey: cfg.FlashSale.RocketMQSecretKey,
			Topic: cfg.FlashSale.RocketMQTopic, ProducerGroup: cfg.FlashSale.RocketMQProducer, ConsumerGroup: cfg.FlashSale.RocketMQConsumer,
			SendTimeout: cfg.FlashSale.RocketMQSendTimeout, ConsumeTimeout: cfg.FlashSale.RocketMQConsumeTimeout,
			ConsumerConcurrency: cfg.FlashSale.ConsumerConcurrency, RetryLimit: int32(cfg.FlashSale.RetryLimit),
		}
		rocketReadiness, err := flashmq.NewReadinessProbe(mqConfig)
		if err != nil {
			slog.Error("configure RocketMQ readiness", "outcome", "invalid_configuration")
			os.Exit(1)
		}
		producer, err := flashmq.NewProducer(mqConfig, redisStore, redisStore)
		if err != nil {
			slog.Error("configure flash sale producer", "outcome", "invalid_configuration")
			os.Exit(1)
		}
		if err := startRocketMQClient(dependencyStartupTimeout, rocketReadiness.Ready, producer.Start, rocketMQStartDeadline("producer")); err != nil {
			slog.Error("start flash sale producer", "outcome", "dependency_unavailable")
			os.Exit(1)
		}
		defer producer.Shutdown()
		flashService := flashsale.NewService(flashStore, catalogService, producer, flashorder.NewService(orderService)).WithActivityCache(redisStore)
		consumer, err := flashmq.NewConsumer(mqConfig, flashService, redisStore)
		if err != nil {
			slog.Error("configure flash sale consumer", "outcome", "invalid_configuration")
			os.Exit(1)
		}
		if err := startRocketMQClient(dependencyStartupTimeout, rocketReadiness.Ready, consumer.Start, rocketMQStartDeadline("consumer")); err != nil {
			slog.Error("start flash sale consumer", "outcome", "dependency_unavailable")
			os.Exit(1)
		}
		defer consumer.Shutdown()
		flashentry.NewHTTP(flashService, accountService, cfg.PublicOrigin).Register(server.Router())
		background := flashentry.StartBackground(context.Background(), cfg.FlashSale.RecoveryInterval,
			flashentry.RecoveryRunner(flashsale.NewRecoveryDispatcher(flashStore, redisStore, producer, cfg.FlashSale.RecoveryBatch, cfg.FlashSale.RecoveryStale, cfg.FlashSale.RecoveryLease)),
			cfg.FlashSale.ExpiryInterval,
			flashentry.ExpiryRunner(flashsale.NewExpiryReaper(flashStore, cfg.FlashSale.ExpiryBatch)),
			cfg.FlashSale.ReleaseInterval, flashentry.ReleaseRunner(flashsale.NewReleaseWorker(flashStore, redisStore, cfg.FlashSale.ReleaseBatch, cfg.FlashSale.ReleaseLease)))
		defer func() {
			shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer shutdownCancel()
			_ = background.Shutdown(shutdownCtx)
		}()
		namedProbes = []adminobs.NamedProbe{
			{Name: "postgres", Check: stores.Ready},
			{Name: "redis", Check: redisStore.Ping},
			{Name: "rocketmq", Check: rocketReadiness.Ready},
			{Name: "lightrag", Check: knowledgeService.Ready},
		}
	} else {
		namedProbes = []adminobs.NamedProbe{
			{Name: "postgres", Check: stores.Ready},
			{Name: "redis", Check: redisPing},
			{Name: "lightrag", Check: knowledgeService.Ready},
		}
	}
	readinessChecks := make([]func(context.Context) error, 0, len(namedProbes))
	for _, p := range namedProbes {
		readinessChecks = append(readinessChecks, p.Check)
	}
	server.RegisterReadinessChecks(readinessChecks...)
	adminobsService := adminobs.NewService(
		adminobsruntime.NewMetricsAdapter(platformmetrics.Default()),
		adminobsruntime.NewRedisPoolAdapter(redisConnection),
		adminobsruntime.NewLogRingAdapter(logRing),
		adminobsruntime.NewTraceRingAdapter(traceRing),
		namedProbes,
		adminobs.Config{OTelExportEnabled: otelExportActive},
	)
	adminobsentry.NewHTTP(adminobsService, accountService).Register(server.Router())
	adminEvalService := admineval.NewService(stores.AdminEval, admineval.ServiceConfig{
		GitSHA:    strings.TrimSpace(os.Getenv("XLH_GIT_SHA")),
		ModelName: cfg.AIModel,
	}).
		WithOfflineEvaluator(adminevalruntime.NewOfflineRunner()).
		WithAssistantRunner(adminevalruntime.NewAssistantRunner(unifiedAssistant)).
		WithKnowledgeRunner(adminevalruntime.NewKnowledgeRunner(knowledgeService)).
		WithWebFetchRunner(adminevalruntime.NewWebFetchRunner(chainFetcher)).
		WithPageExtractor(adminevalruntime.NewPageExtractorAdapter(deepSearchNodes)).
		WithPreferenceRunner(adminevalruntime.NewPreferenceRunner(prefExtractorNode)).
		WithJudgeRunner(adminevalruntime.NewEinoJudgeRunner(structuredChatModel, structuredModelName))
	if recoverCtx, recoverCancel := context.WithTimeout(context.Background(), 5*time.Second); true {
		if recovered, recoverErr := adminEvalService.RecoverStaleRuns(recoverCtx); recoverErr != nil {
			slog.Warn("recover stale admin eval runs failed", "error_class", telemetry.ErrorClass(recoverErr))
		} else if recovered > 0 {
			slog.Info("recovered stale admin eval runs", "count", recovered)
		}
		recoverCancel()
	}
	adminevalentry.NewHTTP(adminEvalService, accountService, cfg.PublicOrigin).Register(server.Router())
	cleanupCtx, stopCleanup := context.WithCancel(context.Background())
	cleanupDone := make(chan struct{})
	go func() { defer close(cleanupDone); quotaService.RunCleanup(cleanupCtx) }()
	defer func() { stopCleanup(); <-cleanupDone }()
	slog.Info("xiaolanhe started", "address", cfg.Address, "model", cfg.AIModel)
	server.Spin()
}

func buildAssistantWebFetchers(
	cfg config.WebFetchConfig,
	cache webfetch.PageCache,
	naive webfetch.Fetcher,
	fastNaive webfetch.Fetcher,
	tavily webfetch.Fetcher,
) (chainFetcher *webfetch.ChainFetcher, fastNaiveChain *webfetch.ChainFetcher, tavilyFallbackChain *webfetch.ChainFetcher) {
	chainFetcher = webfetch.NewChainFetcher(webfetch.ChainConfig{
		Enabled:     cfg.Enabled,
		Impls:       cfg.CrawlerImpls,
		RawMaxChars: cfg.RawMaxChars,
		Cache:       cache,
	}, naive, tavily)

	fastNaiveChain = webfetch.NewChainFetcher(webfetch.ChainConfig{
		Enabled:     cfg.Enabled,
		Impls:       []string{"naive"},
		RawMaxChars: cfg.RawMaxChars,
		Cache:       cache,
	}, fastNaive, nil)

	if cfg.Enabled && tavily != nil && crawlerImplsInclude(cfg.CrawlerImpls, "tavily") {
		tavilyFallbackChain = webfetch.NewChainFetcher(webfetch.ChainConfig{
			Enabled:     true,
			Impls:       []string{"tavily"},
			RawMaxChars: cfg.RawMaxChars,
			Cache:       cache,
		}, nil, tavily)
	}
	return chainFetcher, fastNaiveChain, tavilyFallbackChain
}

func crawlerImplsInclude(impls []string, target string) bool {
	for _, impl := range impls {
		if strings.EqualFold(strings.TrimSpace(impl), target) {
			return true
		}
	}
	return false
}

// buildKnowledgeCacheOptions decouples Redis SearchCache (which also provides
// {prefix}:kb:gen for hybrid kb_version invalidation) from SearchCacheEnabled so
// reply cache and KB search cache can be toggled independently, while disabling
// both guarantees zero Redis cache operations.
func buildKnowledgeCacheOptions(cfg config.CacheConfig, redisConn *redisclient.Client, keyPrefix string) knowledgefactory.BuildOptions {
	if redisConn == nil || (!cfg.KBSearchEnabled && !cfg.AssistantReplyEnabled) {
		return knowledgefactory.BuildOptions{}
	}
	return knowledgefactory.BuildOptions{
		SearchCache:        knowledgeredis.NewSearchCache(redisConn, keyPrefix),
		SearchCacheEnabled: cfg.KBSearchEnabled,
		SearchCacheTTL:     cfg.KBSearchTTL,
	}
}
