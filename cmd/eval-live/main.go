package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"sort"
	"strings"
	"time"

	openai "github.com/cloudwego/eino-ext/components/model/openai"
	redisclient "github.com/redis/go-redis/v9"

	einoadapter "github.com/red060324/XiaoLanHe/internal/adapter/eino"
	"github.com/red060324/XiaoLanHe/internal/adapter/steamprice"
	"github.com/red060324/XiaoLanHe/internal/adapter/webfetch"
	"github.com/red060324/XiaoLanHe/internal/adapter/websearch"
	adminevalentity "github.com/red060324/XiaoLanHe/internal/admineval/entity"
	"github.com/red060324/XiaoLanHe/internal/admineval/golden"
	adminevalruntime "github.com/red060324/XiaoLanHe/internal/admineval/repository/runtime"
	admineval "github.com/red060324/XiaoLanHe/internal/admineval/usecase"
	assistantagent "github.com/red060324/XiaoLanHe/internal/assistant/agent/eino"
	assistantentity "github.com/red060324/XiaoLanHe/internal/assistant/entity"
	assistantlightrag "github.com/red060324/XiaoLanHe/internal/assistant/repository/lightrag"
	assistantredis "github.com/red060324/XiaoLanHe/internal/assistant/repository/redis"
	assistantskill "github.com/red060324/XiaoLanHe/internal/assistant/skill"
	assistantuc "github.com/red060324/XiaoLanHe/internal/assistant/usecase"
	catalog "github.com/red060324/XiaoLanHe/internal/catalog/usecase"
	communityredis "github.com/red060324/XiaoLanHe/internal/community/repository/redis"
	community "github.com/red060324/XiaoLanHe/internal/community/usecase"
	"github.com/red060324/XiaoLanHe/internal/config"
	knowledgelightrag "github.com/red060324/XiaoLanHe/internal/knowledge/repository/lightrag"
	knowledgeuc "github.com/red060324/XiaoLanHe/internal/knowledge/usecase"
	platformmetrics "github.com/red060324/XiaoLanHe/internal/platform/metrics"
	"github.com/red060324/XiaoLanHe/internal/storage"
	"github.com/red060324/XiaoLanHe/internal/usecase"
)

const (
	defaultBatchTimeout      = 600 * time.Second
	maxE2ENormalPerBatch     = 5
	maxE2EDeepSearchPerBatch = 2
	maxOtherPerBatch         = 10
)

type evalServiceAPI interface {
	ListCases(ctx context.Context, caseType adminevalentity.CaseType, limit int) ([]adminevalentity.EvalCase, error)
	CreateCase(ctx context.Context, actorID int64, c adminevalentity.EvalCase) (adminevalentity.EvalCase, error)
	UpdateCase(ctx context.Context, id int64, item adminevalentity.EvalCase) (adminevalentity.EvalCase, error)
	RunOfflineSuite(ctx context.Context, actorID int64, label string) (adminevalentity.EvalRun, error)
	RunLive(ctx context.Context, actorID int64, req admineval.LiveRunRequest) (adminevalentity.EvalRun, error)
}

type seedSummary struct {
	Total   int `json:"total"`
	Created int `json:"created"`
	Updated int `json:"updated,omitempty"`
	Skipped int `json:"skipped"`
}

type liveBatchPlan struct {
	Label      string
	CaseType   adminevalentity.CaseType
	DeepSearch bool
	Cases      []adminevalentity.EvalCase
}

type batchReport struct {
	RunID       int64                         `json:"runId"`
	Label       string                        `json:"label"`
	Status      adminevalentity.RunStatus     `json:"status"`
	CaseType    string                        `json:"caseType"`
	DeepSearch  bool                          `json:"deepSearch,omitempty"`
	TotalCases  int                           `json:"totalCases"`
	PassedCases int                           `json:"passedCases"`
	PassRate    float64                       `json:"passRate"`
	Summary     map[string]any                `json:"summary,omitempty"`
	Items       []adminevalentity.EvalRunItem `json:"items"`
}

type evalCLIReport struct {
	Label       string                   `json:"label"`
	EnableJudge bool                     `json:"enableJudge"`
	CaseType    string                   `json:"caseType"`
	Seed        *seedSummary             `json:"seed,omitempty"`
	Offline     *adminevalentity.EvalRun `json:"offline,omitempty"`
	LiveBatches []batchReport            `json:"liveBatches,omitempty"`
	TotalLive   int                      `json:"totalLive"`
	PassedLive  int                      `json:"passedLive"`
	LiveRate    float64                  `json:"livePassRate"`
}

func main() {
	var (
		seedFlag    = flag.Bool("seed", false, "idempotently seed the 24-case Golden Eval Set into eval_case")
		syncGolden  = flag.Bool("sync-golden", false, "update existing golden-* eval cases in place and create any missing golden cases (never modifies eval_run history)")
		runOffline  = flag.Bool("run-offline", false, "run deterministic offline fixture + 70-case replay suite")
		runLive     = flag.Bool("run-live", false, "run bounded sequential live evaluation batches against the seeded golden cases")
		caseType    = flag.String("case-type", "all", "filter live cases: all | assistant_e2e | kb_recall | web_extract | preference_extract")
		enableJudge = flag.Bool("enable-judge", false, "enable optional temperature=0 LLM-as-a-Judge scoring")
		label       = flag.String("label", "golden-baseline", "label prefix for persisted eval runs")
		jsonOut     = flag.Bool("json", true, "emit structured JSON diagnostic report to stdout")
	)
	flag.Parse()

	if !*seedFlag && !*syncGolden && !*runOffline && !*runLive {
		slog.Error("at least one of --seed, --sync-golden, --run-offline, or --run-live is required")
		os.Exit(2)
	}
	if _, err := normalizeCaseTypeFilter(*caseType); err != nil {
		slog.Error("invalid --case-type", "value", *caseType, "error", err)
		os.Exit(2)
	}

	// Send slog output to stderr so --json stdout stays clean machine-readable JSON.
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo})))

	cfg, err := config.Load()
	if err != nil {
		slog.Error("load config failed", "error", err)
		os.Exit(1)
	}
	cfg.Database.MaxOpenConnections = 4
	cfg.Database.MaxIdleConnections = 2

	rootCtx := context.Background()
	openCtx, openCancel := context.WithTimeout(rootCtx, 30*time.Second)
	stores, err := storage.Open(openCtx, cfg.DatabaseURL, cfg.Database)
	openCancel()
	if err != nil {
		slog.Error("open storage failed", "error", err)
		os.Exit(1)
	}
	defer stores.Close()

	migCtx, migCancel := context.WithTimeout(rootCtx, 30*time.Second)
	err = stores.Migrate(migCtx)
	migCancel()
	if err != nil {
		slog.Error("migrate database failed", "error", err)
		os.Exit(1)
	}

	svc, cleanup, err := buildAdminEvalService(rootCtx, cfg, stores, *runLive)
	if err != nil {
		slog.Error("build admineval service failed", "error", err)
		os.Exit(1)
	}
	defer cleanup()

	report, err := executeEvalCLI(rootCtx, svc, cliOptions{
		Seed:        *seedFlag,
		SyncGolden:  *syncGolden,
		RunOffline:  *runOffline,
		RunLive:     *runLive,
		CaseType:    *caseType,
		EnableJudge: *enableJudge,
		Label:       *label,
	})
	if err != nil {
		slog.Error("eval-live execution failed", "error", err)
		os.Exit(1)
	}

	if *jsonOut {
		raw, _ := json.MarshalIndent(report, "", "  ")
		fmt.Println(string(raw))
	} else {
		fmt.Printf("label=%s live=%d/%d (%.1f%%)\n", report.Label, report.PassedLive, report.TotalLive, report.LiveRate*100)
	}
}

type cliOptions struct {
	Seed        bool
	SyncGolden  bool
	RunOffline  bool
	RunLive     bool
	CaseType    string
	EnableJudge bool
	Label       string
}

func executeEvalCLI(ctx context.Context, svc evalServiceAPI, opts cliOptions) (evalCLIReport, error) {
	filterType, err := normalizeCaseTypeFilter(opts.CaseType)
	if err != nil {
		return evalCLIReport{}, err
	}
	label := strings.TrimSpace(opts.Label)
	if label == "" {
		label = "golden-baseline"
	}
	report := evalCLIReport{
		Label:       label,
		EnableJudge: opts.EnableJudge,
		CaseType:    strings.ToLower(strings.TrimSpace(opts.CaseType)),
	}

	if opts.SyncGolden {
		synced, syncErr := syncGoldenCases(ctx, svc, golden.DefaultCases())
		if syncErr != nil {
			return report, fmt.Errorf("sync golden cases: %w", syncErr)
		}
		report.Seed = &synced
	} else if opts.Seed {
		seeded, seedErr := seedGoldenCases(ctx, svc, golden.DefaultCases())
		if seedErr != nil {
			return report, fmt.Errorf("seed golden cases: %w", seedErr)
		}
		report.Seed = &seeded
	}

	if opts.RunOffline {
		offRun, offErr := svc.RunOfflineSuite(ctx, 0, label+"-offline")
		if offErr != nil {
			return report, fmt.Errorf("run offline suite: %w", offErr)
		}
		report.Offline = &offRun
	}

	if opts.RunLive {
		allCases, listErr := svc.ListCases(ctx, filterType, adminevalentity.MaxCaseListLimit)
		if listErr != nil {
			return report, fmt.Errorf("list eval cases: %w", listErr)
		}
		goldenCases := selectGoldenCases(allCases, filterType)
		if len(goldenCases) == 0 {
			return report, fmt.Errorf("no golden eval cases found (run with --seed first)")
		}
		plans := planLiveBatches(goldenCases, label)
		for _, plan := range plans {
			ids := make([]int64, 0, len(plan.Cases))
			for _, c := range plan.Cases {
				ids = append(ids, c.ID)
			}
			slog.Info("running live eval batch", "label", plan.Label, "case_type", plan.CaseType, "deep_search", plan.DeepSearch, "cases", len(ids), "enable_judge", opts.EnableJudge)
			run, runErr := svc.RunLive(ctx, 0, admineval.LiveRunRequest{
				Mode:        "batch",
				Label:       plan.Label,
				EnableJudge: opts.EnableJudge,
				CaseIDs:     ids,
			})
			if runErr != nil {
				return report, fmt.Errorf("run live batch %q: %w", plan.Label, runErr)
			}
			report.LiveBatches = append(report.LiveBatches, batchReport{
				RunID:       run.ID,
				Label:       run.Label,
				Status:      run.Status,
				CaseType:    string(plan.CaseType),
				DeepSearch:  plan.DeepSearch,
				TotalCases:  run.TotalCases,
				PassedCases: run.PassedCases,
				PassRate:    run.PassRate,
				Summary:     run.Summary,
				Items:       run.Items,
			})
			report.TotalLive += run.TotalCases
			report.PassedLive += run.PassedCases
		}
		if report.TotalLive > 0 {
			report.LiveRate = float64(report.PassedLive) / float64(report.TotalLive)
		}
	}
	return report, nil
}

func normalizeCaseTypeFilter(raw string) (adminevalentity.CaseType, error) {
	trimmed := strings.ToLower(strings.TrimSpace(raw))
	if trimmed == "" || trimmed == "all" {
		return "", nil
	}
	ct := adminevalentity.CaseType(trimmed)
	if !ct.Valid() {
		return "", fmt.Errorf("unsupported case type %q", raw)
	}
	return ct, nil
}

func seedGoldenCases(ctx context.Context, svc evalServiceAPI, cases []adminevalentity.EvalCase) (seedSummary, error) {
	existing, err := svc.ListCases(ctx, "", adminevalentity.MaxCaseListLimit)
	if err != nil {
		return seedSummary{}, err
	}
	seenKeys := make(map[string]bool, len(existing))
	for _, c := range existing {
		seenKeys[strings.TrimSpace(c.CaseKey)] = true
	}
	summary := seedSummary{Total: len(cases)}
	for _, c := range cases {
		if seenKeys[strings.TrimSpace(c.CaseKey)] {
			summary.Skipped++
			continue
		}
		_, createErr := svc.CreateCase(ctx, 0, c)
		if createErr != nil {
			if errors.Is(createErr, adminevalentity.ErrConflict) {
				summary.Skipped++
				seenKeys[strings.TrimSpace(c.CaseKey)] = true
				continue
			}
			return summary, fmt.Errorf("create golden case %q: %w", c.CaseKey, createErr)
		}
		seenKeys[strings.TrimSpace(c.CaseKey)] = true
		summary.Created++
	}
	return summary, nil
}

func syncGoldenCases(ctx context.Context, svc evalServiceAPI, cases []adminevalentity.EvalCase) (seedSummary, error) {
	existing, err := svc.ListCases(ctx, "", adminevalentity.MaxCaseListLimit)
	if err != nil {
		return seedSummary{}, err
	}
	byKey := make(map[string]adminevalentity.EvalCase, len(existing))
	for _, c := range existing {
		key := strings.TrimSpace(c.CaseKey)
		if key != "" {
			byKey[key] = c
		}
	}
	summary := seedSummary{Total: len(cases)}
	for _, c := range cases {
		key := strings.TrimSpace(c.CaseKey)
		if !strings.HasPrefix(key, "golden-") {
			summary.Skipped++
			continue
		}
		if cur, exists := byKey[key]; exists {
			if _, updateErr := svc.UpdateCase(ctx, cur.ID, c); updateErr != nil {
				return summary, fmt.Errorf("update golden case %q: %w", c.CaseKey, updateErr)
			}
			summary.Updated++
			continue
		}
		created, createErr := svc.CreateCase(ctx, 0, c)
		if createErr != nil {
			return summary, fmt.Errorf("create golden case %q: %w", c.CaseKey, createErr)
		}
		byKey[key] = created
		summary.Created++
	}
	return summary, nil
}

func selectGoldenCases(all []adminevalentity.EvalCase, filterType adminevalentity.CaseType) []adminevalentity.EvalCase {
	out := make([]adminevalentity.EvalCase, 0, len(all))
	for _, c := range all {
		if !strings.HasPrefix(c.CaseKey, "golden-") {
			continue
		}
		if filterType != "" && c.CaseType != filterType {
			continue
		}
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].CaseKey < out[j].CaseKey
	})
	return out
}

// planLiveBatches groups cases by type and separates deepSearch=true cases into
// dedicated small batches so every batch strictly satisfies len <= 10 and
// deepSearch <= 3 while staying well within per-batch timeout limits.
func planLiveBatches(cases []adminevalentity.EvalCase, labelPrefix string) []liveBatchPlan {
	var (
		e2eNormal []adminevalentity.EvalCase
		e2eDeep   []adminevalentity.EvalCase
		kb        []adminevalentity.EvalCase
		web       []adminevalentity.EvalCase
		pref      []adminevalentity.EvalCase
	)
	for _, c := range cases {
		switch c.CaseType {
		case adminevalentity.CaseTypeAssistantE2E:
			if c.Input.DeepSearch {
				e2eDeep = append(e2eDeep, c)
			} else {
				e2eNormal = append(e2eNormal, c)
			}
		case adminevalentity.CaseTypeKBRecall:
			kb = append(kb, c)
		case adminevalentity.CaseTypeWebExtract:
			web = append(web, c)
		case adminevalentity.CaseTypePreferenceExtract:
			pref = append(pref, c)
		}
	}

	var plans []liveBatchPlan
	appendChunks := func(group []adminevalentity.EvalCase, ct adminevalentity.CaseType, tag string, deep bool, maxSize int) {
		if len(group) == 0 {
			return
		}
		if maxSize <= 0 {
			maxSize = adminevalentity.MaxLiveBatchCases
		}
		if maxSize > adminevalentity.MaxLiveBatchCases {
			maxSize = adminevalentity.MaxLiveBatchCases
		}
		if deep && maxSize > adminevalentity.MaxDeepSearchBatchCases {
			maxSize = adminevalentity.MaxDeepSearchBatchCases
		}
		part := 0
		for start := 0; start < len(group); start += maxSize {
			part++
			end := min(start+maxSize, len(group))
			batchLabel := fmt.Sprintf("%s-%s", labelPrefix, tag)
			if len(group) > maxSize {
				batchLabel = fmt.Sprintf("%s-%s-%d", labelPrefix, tag, part)
			}
			plans = append(plans, liveBatchPlan{
				Label:      adminevalentity.TruncateRunes(batchLabel, adminevalentity.MaxLabelRunes),
				CaseType:   ct,
				DeepSearch: deep,
				Cases:      group[start:end],
			})
		}
	}

	appendChunks(e2eNormal, adminevalentity.CaseTypeAssistantE2E, "e2e", false, maxE2ENormalPerBatch)
	appendChunks(e2eDeep, adminevalentity.CaseTypeAssistantE2E, "deep", true, maxE2EDeepSearchPerBatch)
	appendChunks(kb, adminevalentity.CaseTypeKBRecall, "kb", false, maxOtherPerBatch)
	appendChunks(web, adminevalentity.CaseTypeWebExtract, "web", false, maxOtherPerBatch)
	appendChunks(pref, adminevalentity.CaseTypePreferenceExtract, "pref", false, maxOtherPerBatch)
	return plans
}

func buildAdminEvalService(
	ctx context.Context,
	cfg config.Config,
	stores *storage.Bundle,
	withLiveRunners bool,
) (*admineval.Service, func(), error) {
	svc := admineval.NewService(stores.AdminEval, admineval.ServiceConfig{
		GitSHA:              strings.TrimSpace(os.Getenv("XLH_GIT_SHA")),
		ModelName:           cfg.AIModel,
		BatchOverallTimeout: defaultBatchTimeout,
	}).WithOfflineEvaluator(adminevalruntime.NewOfflineRunner())

	if !withLiveRunners {
		return svc, func() {}, nil
	}

	redisOptions, err := redisclient.ParseURL(cfg.Redis.URL)
	if err != nil {
		return nil, func() {}, fmt.Errorf("parse Redis URL: %w", err)
	}
	redisConn := redisclient.NewClient(redisOptions)
	cleanup := func() { _ = redisConn.Close() }

	pingCtx, pingCancel := context.WithTimeout(ctx, 10*time.Second)
	pingErr := redisConn.Ping(pingCtx).Err()
	pingCancel()
	if pingErr != nil {
		cleanup()
		return nil, func() {}, fmt.Errorf("ping Redis: %w", pingErr)
	}

	answerTemp := float32(cfg.AITemperature)
	structuredTemp := float32(cfg.AIStructuredTemperature)
	structuredModelName := cfg.AIFastModel
	if structuredModelName == "" {
		structuredModelName = cfg.AIModel
	}
	modelCtx, modelCancel := context.WithTimeout(ctx, 20*time.Second)
	defer modelCancel()
	providerAnswerModel, err := openai.NewChatModel(modelCtx, &openai.ChatModelConfig{
		APIKey:      cfg.AIAPIKey,
		BaseURL:     cfg.AIBaseURL,
		Model:       cfg.AIModel,
		Timeout:     cfg.AITimeout,
		Temperature: &answerTemp,
		ExtraFields: map[string]any{"enable_thinking": false},
	})
	if err != nil {
		cleanup()
		return nil, func() {}, fmt.Errorf("create answer model: %w", err)
	}
	providerStructuredModel, err := openai.NewChatModel(modelCtx, &openai.ChatModelConfig{
		APIKey:      cfg.AIAPIKey,
		BaseURL:     cfg.AIBaseURL,
		Model:       structuredModelName,
		Timeout:     cfg.AITimeout,
		Temperature: &structuredTemp,
		ExtraFields: map[string]any{"enable_thinking": false},
	})
	if err != nil {
		cleanup()
		return nil, func() {}, fmt.Errorf("create structured model: %w", err)
	}
	answerChatModel := einoadapter.ObserveChatModel(providerAnswerModel, platformmetrics.Default())
	structuredChatModel := einoadapter.ObserveChatModel(providerStructuredModel, platformmetrics.Default())

	assistantRedis, err := assistantredis.NewStore(redisConn, cfg.Redis.KeyPrefix)
	if err != nil {
		cleanup()
		return nil, func() {}, fmt.Errorf("init assistant Redis store: %w", err)
	}
	assistantProfileStore := assistantredis.NewCachedProfileStore(assistantRedis, stores.Profile)

	lrClient, err := knowledgelightrag.NewClient(knowledgelightrag.Config{
		BaseURL:             cfg.AdvancedAI.LightRAG.BaseURL,
		APIKey:              cfg.AdvancedAI.LightRAG.APIKey,
		Workspace:           cfg.AdvancedAI.LightRAG.Workspace,
		WorkingDirectory:    cfg.AdvancedAI.LightRAG.WorkingDirectory,
		CoreVersion:         cfg.AdvancedAI.LightRAG.CoreVersion,
		APIVersion:          cfg.AdvancedAI.LightRAG.APIVersion,
		KVStorage:           cfg.AdvancedAI.LightRAG.KVStorage,
		VectorStorage:       cfg.AdvancedAI.LightRAG.VectorStorage,
		GraphStorage:        cfg.AdvancedAI.LightRAG.GraphStorage,
		DocStatusStorage:    cfg.AdvancedAI.LightRAG.DocStatusStorage,
		ExpectedWorkers:     cfg.AdvancedAI.LightRAG.ExpectedWorkers,
		FenceMode:           cfg.AdvancedAI.LightRAG.FenceMode,
		FencePath:           cfg.AdvancedAI.LightRAG.FencePath,
		FenceGeneration:     cfg.AdvancedAI.LightRAG.FenceGeneration,
		FenceContractSHA256: cfg.AdvancedAI.LightRAG.FenceContractSHA256,
		AllowInsecure:       cfg.AdvancedAI.LightRAG.AllowInsecure,
		Timeout:             cfg.AdvancedAI.LightRAG.Timeout,
	})
	if err != nil {
		cleanup()
		return nil, func() {}, fmt.Errorf("configure LightRAG: %w", err)
	}
	knowledgeService := knowledgeuc.NewService(lrClient)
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

	pageCache := webfetch.NewRedisPageCache(redisConn, cfg.Redis.KeyPrefix, cfg.WebFetch.CacheTTL)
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

	catalogService := catalog.NewService(stores.Catalog)
	communityCache := communityredis.NewStore(redisConn, cfg.Redis.KeyPrefix)
	communityService := community.NewService(stores.Community, catalogService).WithRecommendCache(communityCache)

	nodes := einoadapter.NewModelNodes(answerChatModel, cfg.AIModel, cfg.DirectPrompt, cfg.SynthesisPrompt)
	registry, err := assistantskill.Load(assistantentity.BudgetLimit{
		ModelCalls: cfg.AdvancedAI.MaxModelCalls, ToolCalls: cfg.AdvancedAI.MaxToolCalls,
		Delegations: cfg.AdvancedAI.MaxDelegations, TimeoutMilliseconds: cfg.AdvancedAI.OverallTimeout.Milliseconds(),
	})
	if err != nil {
		cleanup()
		return nil, func() {}, fmt.Errorf("load assistant skills: %w", err)
	}
	webAdapter := assistantagent.NewWebAdapter(search)
	parallelRetriever := assistantuc.NewParallelRetriever(
		catalogService,
		researchKnowledge,
		assistantagent.NewForumAdapter(communityService),
		webAdapter,
		assistantuc.ParallelRetrievalConfig{
			LightRAGTimeout: cfg.AdvancedAI.LightRAG.QueryTimeout,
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
		steamprice.NewRedisCache(redisConn, cfg.Redis.KeyPrefix),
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

	unifiedAssistant, err := assistantuc.NewUnifiedAssistant(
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
	if err != nil {
		cleanup()
		return nil, func() {}, fmt.Errorf("create unified assistant: %w", err)
	}
	unifiedAssistant.WithWorkingState(assistantRedis).
		WithCorrectiveReplan(assistantagent.NewCorrectiveReplanNode(structuredChatModel)).
		WithDeepSearch(deepSearchRunner).
		WithFastWebFetcher(assistantagent.NewWebPageFetchAdapter(fastNaiveChain)).
		WithLivePriceSearcher(steamPriceClient)
	if tavilyFallbackChain != nil {
		unifiedAssistant.WithFallbackWebFetcher(assistantagent.NewWebPageFetchAdapter(tavilyFallbackChain))
	}

	prefExtractorNode := assistantagent.NewPreferenceExtractorNode(structuredChatModel)

	svc.WithAssistantRunner(adminevalruntime.NewAssistantRunner(unifiedAssistant)).
		WithKnowledgeRunner(adminevalruntime.NewKnowledgeRunner(knowledgeService)).
		WithWebFetchRunner(adminevalruntime.NewWebFetchRunner(chainFetcher)).
		WithPageExtractor(adminevalruntime.NewPageExtractorAdapter(deepSearchNodes)).
		WithPreferenceRunner(adminevalruntime.NewPreferenceRunner(prefExtractorNode)).
		WithJudgeRunner(adminevalruntime.NewEinoJudgeRunner(structuredChatModel, structuredModelName))

	return svc, cleanup, nil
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
