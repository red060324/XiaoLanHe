package usecase

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/red060324/XiaoLanHe/internal/assistant/entity"
	"github.com/red060324/XiaoLanHe/internal/assistant/skill"
	catalogentity "github.com/red060324/XiaoLanHe/internal/catalog/entity"
	catalog "github.com/red060324/XiaoLanHe/internal/catalog/usecase"
	"github.com/red060324/XiaoLanHe/internal/platform/aiusage"
	platformmetrics "github.com/red060324/XiaoLanHe/internal/platform/metrics"
	"github.com/red060324/XiaoLanHe/internal/platform/telemetry"
	legacy "github.com/red060324/XiaoLanHe/internal/usecase"
)

type TriageAndPlanNode interface {
	Triage(
		ctx context.Context,
		message string,
		contextText string,
		workingState entity.WorkingState,
		allowedSources map[entity.QuerySource]bool,
		allowedModes map[entity.LightRAGMode]bool,
		webEnabled bool,
		budget *Budget,
	) (entity.TriageDecision, string, error)
}

type CorrectiveReplanNode interface {
	Replan(
		ctx context.Context,
		query string,
		missingFacets []string,
		failedSources map[entity.QuerySource]string,
		allowedSources map[entity.QuerySource]bool,
		allowedModes map[entity.LightRAGMode]bool,
		webEnabled bool,
		budget *Budget,
	) ([]entity.QueryUnit, string, error)
}

type WorkingStateStore interface {
	LoadWorkingState(ctx context.Context, sessionKey string) (entity.WorkingState, error)
	SaveWorkingState(ctx context.Context, sessionKey string, state entity.WorkingState) error
}

type UnifiedConfig struct {
	Limit      entity.BudgetLimit
	WebEnabled bool
}

type UnifiedAssistant struct {
	triage          TriageAndPlanNode
	replan          CorrectiveReplanNode
	deepSearch      DeepSearchRunner
	fastFetcher     WebPageFetcher
	fallbackFetcher WebPageFetcher
	livePrice       LivePriceSearcher
	retriever       *ParallelRetriever
	catalog         CatalogRetriever
	answerer        legacy.AnswerNode
	skills          *skill.Registry
	profiles        ProfileStore
	workingState    WorkingStateStore
	replyCache      ReplyCache
	replyCacheCfg   ReplyCacheConfig
	metrics         *platformmetrics.Registry
	config          UnifiedConfig
	newRunID        func() (string, error)
	now             func() time.Time
}

func NewUnifiedAssistant(
	triage TriageAndPlanNode,
	retriever *ParallelRetriever,
	catalogRetriever CatalogRetriever,
	answerer legacy.AnswerNode,
	skills *skill.Registry,
	profiles ProfileStore,
	cfg UnifiedConfig,
) (*UnifiedAssistant, error) {
	if triage == nil || retriever == nil || catalogRetriever == nil || answerer == nil || skills == nil || profiles == nil {
		return nil, entity.ErrInvalidAgentContract
	}
	if _, err := NewBudget(cfg.Limit); err != nil {
		return nil, err
	}
	return &UnifiedAssistant{
		triage:    triage,
		retriever: retriever,
		catalog:   catalogRetriever,
		answerer:  answerer,
		skills:    skills,
		profiles:  profiles,
		config:    cfg,
		newRunID:  newAgentRunID,
		now:       time.Now,
	}, nil
}

func (a *UnifiedAssistant) WithWorkingState(store WorkingStateStore) *UnifiedAssistant {
	a.workingState = store
	return a
}

func (a *UnifiedAssistant) WithCorrectiveReplan(node CorrectiveReplanNode) *UnifiedAssistant {
	a.replan = node
	return a
}

func (a *UnifiedAssistant) WithDeepSearch(runner DeepSearchRunner) *UnifiedAssistant {
	a.deepSearch = runner
	return a
}

// WithFastWebFetcher attaches a lightweight zero-LLM page fetcher (typically
// pure-Go naive readability) used in normal T2_RESEARCH to enrich the top 1-2
// highest-authority web results without incurring cloud fetch or extra LLM calls.
func (a *UnifiedAssistant) WithFastWebFetcher(fetcher WebPageFetcher) *UnifiedAssistant {
	a.fastFetcher = fetcher
	return a
}

// WithFallbackWebFetcher attaches a bounded single-page fallback fetcher
// (typically a tavily-only chain sharing Redis PageCache) invoked only for
// recency-sensitive queries when fast naive enrichment yields zero hits.
func (a *UnifiedAssistant) WithFallbackWebFetcher(fetcher WebPageFetcher) *UnifiedAssistant {
	a.fallbackFetcher = fetcher
	return a
}

// WithClock overrides the clock used for recency-aware evidence ranking in tests.
func (a *UnifiedAssistant) WithClock(fn func() time.Time) *UnifiedAssistant {
	if fn != nil {
		a.now = fn
	}
	return a
}

func (a *UnifiedAssistant) currentTime() time.Time {
	if a != nil && a.now != nil {
		return a.now()
	}
	return time.Now()
}

// WithLivePriceSearcher attaches an external storefront multi-region price
// searcher (e.g. Steam Storefront API with Redis read-through cache).
func (a *UnifiedAssistant) WithLivePriceSearcher(searcher LivePriceSearcher) *UnifiedAssistant {
	a.livePrice = searcher
	return a
}

// WithMetrics attaches an explicit metrics registry (defaults to platformmetrics.Default()).
func (a *UnifiedAssistant) WithMetrics(reg *platformmetrics.Registry) *UnifiedAssistant {
	a.metrics = reg
	return a
}

// WithReplyCache attaches a bounded Redis exact normalized reply cache.
func (a *UnifiedAssistant) WithReplyCache(cache ReplyCache, cfg ReplyCacheConfig) *UnifiedAssistant {
	a.replyCache = cache
	a.replyCacheCfg = cfg.withDefaults()
	return a
}

// DiagnosticAnswer extends legacy.Answer with internal routing, evidence, and
// budget diagnostics for read-only admin evaluation without changing the public
// legacy.Answer contract.
type DiagnosticAnswer struct {
	Answer               legacy.Answer
	Tier                 entity.Tier
	SkillID              string
	EvidenceCount        int
	CitableEvidenceCount int
	SourceCounts         map[string]int
	BudgetUsage          entity.BudgetUsage
}

func (a *UnifiedAssistant) Generate(ctx context.Context, input legacy.AssistantInput) (legacy.Answer, error) {
	diag, err := a.generate(ctx, input, false)
	return diag.Answer, err
}

// GenerateDiagnostic runs the read-only assistant pipeline in strict isolation
// (UserID=0, SessionKey="") and returns structured routing, evidence, and
// budget diagnostics for admin evaluation.
func (a *UnifiedAssistant) GenerateDiagnostic(ctx context.Context, input legacy.AssistantInput) (DiagnosticAnswer, error) {
	input.UserID = 0
	input.SessionKey = ""
	return a.generate(ctx, input, true)
}

type preparedRun struct {
	request        legacy.AnswerRequest
	budget         *Budget
	runCtx         context.Context
	cancel         context.CancelFunc
	tier           entity.Tier
	skillID        string
	progress       []legacy.ProgressEvent
	degradeReasons []string
	cachedHit      *cachedReplyPayload
	cachePlan      replyCachePlan
}

func (a *UnifiedAssistant) writeReplyCache(ctx context.Context, plan replyCachePlan, text, model string, citations []legacy.Citation) {
	if !plan.eligible || a.replyCache == nil || !a.replyCacheCfg.Enabled || plan.key == "" || plan.ttl <= 0 {
		return
	}
	original, write := plan.collector.ForCache()
	if !write {
		return
	}
	encoded, ok := encodeReplyCachePayload(text, model, plan.route, plan.tier, citations, a.replyCacheCfg.MaxPayloadBytes, original)
	if !ok {
		return
	}
	baseCtx := context.Background()
	if ctx != nil {
		baseCtx = context.WithoutCancel(ctx)
	}
	writeCtx, cancel := context.WithTimeout(baseCtx, replyCacheWriteTimeout)
	defer cancel()
	if err := a.replyCache.Set(writeCtx, plan.key, encoded, plan.ttl); err != nil {
		RecordCacheOperationWithMetrics(ctx, a.metrics, "assistant_reply", "error")
		if !IsTelemetrySuppressed(ctx) {
			slog.WarnContext(ctx, "assistant reply cache set failed",
				"event", "assistant.cache.set",
				"error_class", ErrorClass(err),
			)
		}
	}
}

func (a *UnifiedAssistant) generate(ctx context.Context, input legacy.AssistantInput, diagnostic bool) (DiagnosticAnswer, error) {
	started := time.Now()
	if ruleName, blocked := DetectDirectPromptInjection(input.Message); blocked {
		runID, idErr := a.newRunID()
		if idErr != nil {
			runID = "unavailable"
		}
		if !IsTelemetrySuppressed(ctx) {
			slog.WarnContext(ctx, "assistant direct prompt injection blocked",
				"event", "assistant.guardrail",
				"run_id", runID,
				"rule", ruleName,
				"deep_search", input.DeepSearch,
				"outcome", "blocked",
				"static_refusal", true,
			)
		}
		RecordGuardrailStaticRefusalWithMetrics(ctx, a.metrics, ruleName)
		degraded := false
		ans := legacy.Answer{
			Text:     StaticPromptInjectionRefusal,
			Model:    "guardrail_static",
			Route:    string(legacy.RouteDirect),
			Degraded: &degraded,
		}
		LogRunEventWithMetrics(ctx, a.metrics, "assistant.run", runID, "unified_assistant", "answer", "ok", "complete", started, entity.BudgetUsage{},
			slog.String("tier", string(entity.TierDirect)),
			slog.String("route", string(legacy.RouteDirect)),
			slog.String("skill_id", "guardrail_refusal"),
			slog.Int("evidence_count", 0),
		)
		diag := DiagnosticAnswer{
			Answer:      ans,
			Tier:        entity.TierDirect,
			SkillID:     "guardrail_refusal",
			BudgetUsage: entity.BudgetUsage{},
		}
		if diagnostic {
			diag.SourceCounts = map[string]int{}
		}
		return diag, nil
	}

	prep, err := a.prepare(ctx, input, diagnostic)
	if prep.cancel != nil {
		defer prep.cancel()
	}
	if err != nil {
		LogRunEventWithMetrics(ctx, a.metrics, "assistant.run", "unavailable", "unified_assistant", "prepare", "error", StopReason(err), started, entity.BudgetUsage{}, slog.String("error_class", ErrorClass(err)))
		return DiagnosticAnswer{}, err
	}
	if prep.cachedHit != nil {
		degraded := false
		ans := legacy.Answer{
			Text:      prep.cachedHit.Text,
			Model:     prep.cachedHit.Model,
			Route:     prep.cachedHit.Route,
			Citations: cloneCitations(prep.cachedHit.Citations),
			Degraded:  &degraded,
		}
		LogRunEventWithMetrics(ctx, a.metrics, "assistant.run", runIDFromContext(prep.runCtx), "unified_assistant", "answer", "ok", "complete", started, entity.BudgetUsage{},
			slog.String("tier", prep.cachedHit.Tier),
			slog.String("route", prep.cachedHit.Route),
			slog.Bool("cache_hit", true),
			slog.Int("evidence_count", 0),
		)
		return DiagnosticAnswer{
			Answer:      ans,
			Tier:        entity.Tier(prep.cachedHit.Tier),
			BudgetUsage: entity.BudgetUsage{},
		}, nil
	}
	if err := prep.budget.TakeModel(prep.runCtx); err != nil {
		LogRunEventWithMetrics(ctx, a.metrics, "assistant.run", runIDFromContext(prep.runCtx), "unified_assistant", "answer", "bounded", StopReason(err), started, prep.budget.Usage(), slog.String("tier", string(prep.tier)))
		return DiagnosticAnswer{}, err
	}
	answer, err := a.answerer.GenerateAnswer(prep.runCtx, prep.request)
	answer.Route = string(prep.request.Route)
	answer.Progress = prep.progress
	reasons := legacy.NormalizeDegradeReasons(prep.degradeReasons)
	degraded := len(reasons) > 0
	answer.Degraded = &degraded
	answer.DegradeReasons = reasons
	outcome := "ok"
	if err != nil {
		outcome = "error"
	} else if prep.cachePlan.eligible && !degraded {
		a.writeReplyCache(ctx, prep.cachePlan, answer.Text, answer.Model, answer.Citations)
	}
	usage := prep.budget.Usage()
	LogRunEventWithMetrics(ctx, a.metrics, "assistant.run", runIDFromContext(prep.runCtx), "unified_assistant", "answer", outcome, StopReason(err), started, usage, slog.String("tier", string(prep.tier)), slog.String("route", string(prep.request.Route)), slog.Int("evidence_count", len(prep.request.Evidence)))
	diag := DiagnosticAnswer{
		Answer:      answer,
		Tier:        prep.tier,
		SkillID:     prep.skillID,
		BudgetUsage: usage,
	}
	if diagnostic {
		diag.EvidenceCount, diag.CitableEvidenceCount, diag.SourceCounts = summarizeRequestEvidence(prep.request.Evidence)
	}
	return diag, err
}

func summarizeRequestEvidence(items []legacy.Evidence) (total int, citable int, bySource map[string]int) {
	bySource = make(map[string]int)
	for _, ev := range items {
		total++
		src := strings.ToLower(strings.TrimSpace(ev.Source))
		if src == "" {
			src = "unknown"
		}
		bySource[src]++
		if isPublicCitableURL(ev.URL) {
			citable++
		}
	}
	return total, citable, bySource
}

// isPublicCitableURL matches einoadapter.isPublicWebURL so citation checks
// only expect web citations when at least one evidence item carries a citable
// public http(s) URL.
func isPublicCitableURL(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return false
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return false
	}
	scheme := strings.ToLower(parsed.Scheme)
	return (scheme == "http" || scheme == "https") && parsed.Host != "" && parsed.User == nil
}

func (a *UnifiedAssistant) Stream(ctx context.Context, input legacy.AssistantInput) (legacy.AnswerStream, error) {
	started := time.Now()
	if ruleName, blocked := DetectDirectPromptInjection(input.Message); blocked {
		runID, idErr := a.newRunID()
		if idErr != nil {
			runID = "unavailable"
		}
		if !IsTelemetrySuppressed(ctx) {
			slog.WarnContext(ctx, "assistant direct prompt injection blocked",
				"event", "assistant.guardrail",
				"run_id", runID,
				"rule", ruleName,
				"deep_search", input.DeepSearch,
				"outcome", "blocked",
				"static_refusal", true,
			)
		}
		RecordGuardrailStaticRefusalWithMetrics(ctx, a.metrics, ruleName)
		return newStaticReplayStream(
			ctx,
			a.metrics,
			StaticPromptInjectionRefusal,
			"guardrail_static",
			string(legacy.RouteDirect),
			string(entity.TierDirect),
			"guardrail_refusal",
			runID,
			started,
			nil,
			false,
		), nil
	}

	prep, err := a.prepare(ctx, input, false)
	if err != nil {
		if prep.cancel != nil {
			prep.cancel()
		}
		LogRunEventWithMetrics(ctx, a.metrics, "assistant.run", "unavailable", "unified_assistant", "stream_prepare", "error", StopReason(err), started, entity.BudgetUsage{}, slog.String("error_class", ErrorClass(err)))
		return nil, err
	}
	if prep.cachedHit != nil {
		runID := runIDFromContext(prep.runCtx)
		if prep.cancel != nil {
			prep.cancel()
		}
		return newStaticReplayStream(
			ctx,
			a.metrics,
			prep.cachedHit.Text,
			prep.cachedHit.Model,
			prep.cachedHit.Route,
			prep.cachedHit.Tier,
			"",
			runID,
			started,
			prep.cachedHit.Citations,
			true,
		), nil
	}
	if err := prep.budget.TakeModel(prep.runCtx); err != nil {
		LogRunEventWithMetrics(ctx, a.metrics, "assistant.run", runIDFromContext(prep.runCtx), "unified_assistant", "stream_answer", "bounded", StopReason(err), started, prep.budget.Usage(), slog.String("tier", string(prep.tier)))
		prep.cancel()
		return nil, err
	}
	stream, err := a.answerer.StreamAnswer(prep.runCtx, prep.request)
	if err != nil {
		LogRunEventWithMetrics(ctx, a.metrics, "assistant.run", runIDFromContext(prep.runCtx), "unified_assistant", "stream_answer", "error", StopReason(err), started, prep.budget.Usage(), slog.String("tier", string(prep.tier)))
		prep.cancel()
		return nil, err
	}
	reasons := legacy.NormalizeDegradeReasons(prep.degradeReasons)
	degraded := len(reasons) > 0
	var writePlan replyCachePlan
	if prep.cachePlan.eligible && !degraded {
		writePlan = prep.cachePlan
	}
	return &advancedStream{
		AnswerStream:   stream,
		ctx:            ctx,
		runCtx:         prep.runCtx,
		metrics:        a.metrics,
		route:          string(prep.request.Route),
		tier:           string(prep.tier),
		runID:          runIDFromContext(prep.runCtx),
		budget:         prep.budget,
		started:        started,
		evidenceCount:  len(prep.request.Evidence),
		hasPlan:        prep.request.Plan != "",
		progress:       prep.progress,
		degraded:       degraded,
		degradeReasons: reasons,
		cancel:         prep.cancel,
		cachePlan:      writePlan,
		cacheMaxBytes:  a.replyCacheCfg.MaxPayloadBytes,
		onCacheWrite:   a.writeReplyCache,
	}, nil
}

func (a *UnifiedAssistant) prepare(parent context.Context, input legacy.AssistantInput, diagnostic bool) (preparedRun, error) {
	runID, err := a.newRunID()
	if err != nil {
		return preparedRun{}, err
	}
	limit := a.config.Limit
	if input.DeepSearch && a.deepSearch != nil {
		limit = a.deepSearch.BudgetLimit()
	}
	budget, err := NewBudget(limit)
	if err != nil {
		return preparedRun{}, err
	}
	runCtx, cancel := budget.Context(parent)
	runCtx = context.WithValue(runCtx, runIDContextKey{}, runID)

	// Unconditionally propagate BypassCache to all downstream knowledge retrievers
	// whenever input.BypassCache or diagnostic is true, independent of whether the
	// reply cache itself is wired or enabled.
	if diagnostic || input.BypassCache {
		runCtx = legacy.WithCacheBypass(runCtx)
	}

	// Load explicit user profile before triage so constraints & region are available.
	profile := entity.EmptyProfile()
	if input.UserID > 0 {
		if loaded, found, profileErr := a.profiles.LoadAssistantProfile(runCtx, input.UserID); profileErr != nil {
			cancel()
			return preparedRun{}, fmt.Errorf("load assistant profile: %w", profileErr)
		} else if found {
			profile = loaded
		}
	}

	var (
		working         entity.WorkingState
		workingStateErr error
	)
	if a.workingState != nil && input.SessionKey != "" {
		loadedState, stateErr := a.workingState.LoadWorkingState(runCtx, input.SessionKey)
		if stateErr == nil {
			working = loadedState
		} else {
			workingStateErr = stateErr
		}
	}

	// Pre-flight exact normalized reply cache lookup (after Layer 1 guardrail,
	// profile load, and working-state load; before DeepSearch and Triage).
	var preFlightCacheKey string
	if a.replyCache != nil && a.replyCacheCfg.Enabled {
		if diagnostic || input.BypassCache {
			RecordCacheOperationWithMetrics(runCtx, a.metrics, "assistant_reply", "bypass")
		} else {
			normMsg := NormalizeExactCacheKeyText(input.Message)
			structurallyEligible := normMsg != "" &&
				!input.DeepSearch &&
				strings.TrimSpace(input.Context) == "" &&
				!messageBlocksReplyCache(input.Message, a.currentTime()) &&
				isNeutralProfile(profile) &&
				workingStateErr == nil &&
				isNeutralWorkingState(working)
			if structurallyEligible {
				var (
					kbVer  string
					verErr error
				)
				if a.replyCacheCfg.KBVersion == nil {
					verErr = errors.New("kb version provider is not configured")
				} else {
					kbVer, verErr = a.replyCacheCfg.KBVersion(runCtx)
				}
				if verErr != nil || strings.TrimSpace(kbVer) == "" {
					RecordCacheOperationWithMetrics(runCtx, a.metrics, "assistant_reply", "error")
					if !IsTelemetrySuppressed(runCtx) {
						slog.WarnContext(runCtx, "assistant reply cache kb version failed; falling back to live",
							"event", "assistant.cache.version",
							"error_class", ErrorClass(verErr),
						)
					}
				} else {
					candidateKey := buildReplyCacheKey(normMsg, a.replyCacheCfg, kbVer)
					raw, hit, getErr := a.replyCache.Get(runCtx, candidateKey)
					if getErr != nil {
						RecordCacheOperationWithMetrics(runCtx, a.metrics, "assistant_reply", "error")
						if !IsTelemetrySuppressed(runCtx) {
							slog.WarnContext(runCtx, "assistant reply cache get failed; falling back to live",
								"event", "assistant.cache.get",
								"error_class", ErrorClass(getErr),
							)
						}
					} else if hit {
						if payload, ok := decodeReplyCachePayload(raw); ok {
							if !IsTelemetrySuppressed(runCtx) {
								resolveMetricsRegistry(a.metrics).RecordReplyHit(payload.original())
							}
							return preparedRun{
								runCtx:    runCtx,
								cancel:    cancel,
								cachedHit: &payload,
							}, nil
						}
						RecordCacheOperationWithMetrics(runCtx, a.metrics, "assistant_reply", "error")
						if !IsTelemetrySuppressed(runCtx) {
							slog.WarnContext(runCtx, "assistant reply cache payload invalid; falling back to live",
								"event", "assistant.cache.decode",
							)
						}
						preFlightCacheKey = candidateKey
					} else {
						RecordCacheOperationWithMetrics(runCtx, a.metrics, "assistant_reply", "miss")
						preFlightCacheKey = candidateKey
					}
				}
			}
		}
	}

	var collector *aiusage.Collector
	if preFlightCacheKey != "" {
		collector = &aiusage.Collector{}
		runCtx = telemetry.WithReplyCollector(runCtx, collector)
	}

	// Tier 4: Explicit bounded multi-round Deep Search loop.
	if input.DeepSearch && a.deepSearch != nil {
		a.clearPendingDisambiguation(runCtx, input.SessionKey, &working)
		eff := entity.MergeEffectiveConstraints(
			entity.ConstraintOverrides{},
			working.ConstraintOverrides,
			profile,
			profile.Inferred,
			profile.AutoMemoryEnabled,
		)
		request := legacy.AnswerRequest{
			Message:      input.Message,
			Context:      input.Context,
			ResponseMode: "deep_research",
			Route:        legacy.RouteEvidence,
			Profile: legacy.AssistantProfile{
				FavoriteGenres:     append([]string(nil), eff.SoftGenres...),
				PreferredPlatforms: append([]string(nil), eff.Platforms...),
				DefaultRegion:      eff.Region,
				PreferredLanguages: append([]string(nil), profile.PreferredLanguages...),
				MaxPriceMinor:      eff.MaxPriceMinor,
				Currency:           eff.Currency,
			},
		}
		var (
			progressMu  sync.Mutex
			progressLog []legacy.ProgressEvent
		)
		emitProgress := func(ev legacy.ProgressEvent) {
			progressMu.Lock()
			updated := false
			for i := range progressLog {
				if ev.StepID != "" && progressLog[i].StepID == ev.StepID {
					progressLog[i] = ev
					updated = true
					break
				}
			}
			if !updated {
				progressLog = append(progressLog, ev)
			}
			progressMu.Unlock()
			if input.OnProgress != nil {
				input.OnProgress(ev)
			}
		}

		dsStarted := time.Now()
		evidenceStore := NewEvidenceStore()
		dsOutcome, dsErr := a.deepSearch.Execute(runCtx, input.Message, input.Context, eff, input.UserID, budget, evidenceStore, emitProgress)
		if dsErr != nil {
			cancel()
			return preparedRun{}, dsErr
		}
		request.Notes = append(request.Notes, dsOutcome.Notes...)
		cappedEvidence := capDeepSearchEvidence(dsOutcome.Evidence, messagePrefersRecent(input.Message), a.currentTime())
		for _, ev := range cappedEvidence {
			request.Evidence = append(request.Evidence, legacy.Evidence{
				ID:          ev.ID,
				Source:      ev.Source,
				Title:       ev.Title,
				Content:     ev.Content,
				URL:         ev.URL,
				PublishedAt: ev.PublishedAt,
				Score:       ev.Score,
			})
		}
		RecordAssistantEventWithMetrics(runCtx, a.metrics, "assistant.deep_search", "deep_search", "multi_round", "ok", "complete", string(entity.TierDeepSearch), "research_guide", dsStarted)
		progressMu.Lock()
		finalProgress := append([]legacy.ProgressEvent(nil), progressLog...)
		progressMu.Unlock()
		dsReasons := legacy.NormalizeDegradeReasons(dsOutcome.DegradeReasons)
		if dsOutcome.Degraded && len(dsReasons) == 0 {
			dsReasons = []string{legacy.DegradeReasonDeepSearchFallback}
		}
		return preparedRun{
			request:        request,
			budget:         budget,
			runCtx:         runCtx,
			cancel:         cancel,
			tier:           entity.TierDeepSearch,
			skillID:        "research_guide",
			progress:       finalProgress,
			degradeReasons: dsReasons,
		}, nil
	}

	allSources := map[entity.QuerySource]bool{
		entity.SourceCatalog:  true,
		entity.SourceLightRAG: true,
		entity.SourceForum:    true,
		entity.SourceWeb:      a.config.WebEnabled,
	}
	allModes := map[entity.LightRAGMode]bool{
		entity.LightRAGLocal:  true,
		entity.LightRAGGlobal: true,
		entity.LightRAGHybrid: true,
		entity.LightRAGMix:    true,
	}

	triageStarted := time.Now()
	decision, fallbackReason, err := a.triage.Triage(runCtx, input.Message, input.Context, working, allSources, allModes, a.config.WebEnabled, budget)
	if err != nil {
		cancel()
		return preparedRun{}, fmt.Errorf("triage: %w", err)
	}
	var degradeReasons []string
	if !IsTelemetrySuppressed(runCtx) {
		slog.InfoContext(runCtx, "assistant triage completed",
			"event", "assistant.triage",
			"run_id", runID,
			"tier", decision.Tier,
			"skill_id", decision.SkillID,
			"fallback_reason", fallbackReason,
			"outcome", "ok",
		)
	}
	if fallbackReason != "" {
		RecordAssistantFallbackWithMetrics(runCtx, a.metrics, "triage", fallbackReason)
		degradeReasons = append(degradeReasons, legacy.DegradeReasonTriageFallback)
	}
	RecordAssistantEventWithMetrics(runCtx, a.metrics, "assistant.triage", "triage", "route", "ok", "complete", string(decision.Tier), decision.SkillID, triageStarted)

	eff := entity.MergeEffectiveConstraints(
		decision.ConstraintOverrides,
		working.ConstraintOverrides,
		profile,
		profile.Inferred,
		profile.AutoMemoryEnabled,
	)

	request := legacy.AnswerRequest{
		Message:      input.Message,
		Context:      input.Context,
		ResponseMode: decision.ResponseMode,
		Route:        tierToLegacyRoute(decision.Tier),
		Profile: legacy.AssistantProfile{
			FavoriteGenres:     append([]string(nil), eff.SoftGenres...),
			PreferredPlatforms: append([]string(nil), eff.Platforms...),
			DefaultRegion:      eff.Region,
			PreferredLanguages: append([]string(nil), profile.PreferredLanguages...),
			MaxPriceMinor:      eff.MaxPriceMinor,
			Currency:           eff.Currency,
		},
	}

	// PendingDisambiguation is strictly a 1-turn state: if this turn did not
	// route to T1_CATALOG_FACT, clear any stale pending disambiguation in Redis.
	if decision.Tier != entity.TierCatalogFact {
		a.clearPendingDisambiguation(runCtx, input.SessionKey, &working)
	}

	// Tier 0: Direct chat or clarification.
	if decision.Tier == entity.TierDirect {
		normReasons := legacy.NormalizeDegradeReasons(degradeReasons)
		var plan replyCachePlan
		if preFlightCacheKey != "" && len(normReasons) == 0 && decision.SkillID != "guardrail_refusal" {
			plan = replyCachePlan{
				collector: collector,
				key:       preFlightCacheKey,
				eligible:  true,
				ttl:       a.replyCacheCfg.TTL,
				route:     string(request.Route),
				tier:      string(decision.Tier),
			}
		}
		return preparedRun{
			request:        request,
			budget:         budget,
			runCtx:         runCtx,
			cancel:         cancel,
			tier:           decision.Tier,
			skillID:        decision.SkillID,
			degradeReasons: normReasons,
			cachePlan:      plan,
		}, nil
	}

	evidenceStore := NewEvidenceStore()

	var (
		progressMu  sync.Mutex
		progressLog []legacy.ProgressEvent
	)
	emitProgress := func(ev legacy.ProgressEvent) {
		progressMu.Lock()
		updated := false
		for i := range progressLog {
			if ev.StepID != "" && progressLog[i].StepID == ev.StepID {
				progressLog[i] = ev
				updated = true
				break
			}
		}
		if !updated {
			progressLog = append(progressLog, ev)
		}
		progressMu.Unlock()
		if input.OnProgress != nil {
			input.OnProgress(ev)
		}
	}
	snapshotProgress := func() []legacy.ProgressEvent {
		progressMu.Lock()
		defer progressMu.Unlock()
		return append([]legacy.ProgressEvent(nil), progressLog...)
	}

	// Tier 1: Authoritative catalog fact, multi-region live price & fuzzy disambiguation.
	if decision.Tier == entity.TierCatalogFact {
		emitProgress(legacy.ProgressEvent{
			StepID: "t1-catalog",
			Phase:  "search",
			Status: "running",
			Round:  1,
			Title:  "正在查询站内目录与多地区实时价格…",
			Detail: firstNonEmpty(decision.TargetGameQuery, decision.ConfirmCandidateSlug),
		})
		updatedWorking, catNotes, catEvidence, catErr := a.handleCatalogFact(runCtx, decision, input.Message, eff, input.UserID, working, budget, evidenceStore)
		if catErr != nil {
			cancel()
			return preparedRun{}, catErr
		}
		if a.workingState != nil && input.SessionKey != "" {
			_ = a.workingState.SaveWorkingState(runCtx, input.SessionKey, updatedWorking)
		}
		emitProgress(legacy.ProgressEvent{
			StepID: "t1-catalog",
			Phase:  "search",
			Status: "done",
			Round:  1,
			Count:  len(catEvidence),
			Title:  fmt.Sprintf("游戏目录与价格核查完成（命中 %d 条资料）", len(catEvidence)),
		})
		request.Notes = append(request.Notes, catNotes...)
		request.Evidence = append(request.Evidence, catEvidence...)
		return preparedRun{
			request:        request,
			budget:         budget,
			runCtx:         runCtx,
			cancel:         cancel,
			tier:           decision.Tier,
			skillID:        decision.SkillID,
			progress:       snapshotProgress(),
			degradeReasons: legacy.NormalizeDegradeReasons(degradeReasons),
		}, nil
	}

	// Tier 2 & Tier 3: Parallel multi-source retrieval.
	executedUnits := append([]entity.QueryUnit(nil), decision.Units...)
	var queryLabels []string
	for _, u := range decision.Units {
		if q := strings.TrimSpace(u.Text); q != "" {
			queryLabels = append(queryLabels, q)
		}
	}
	emitProgress(legacy.ProgressEvent{
		StepID: "r1-plan",
		Phase:  "decompose",
		Status: "done",
		Round:  0,
		Count:  len(decision.Units),
		Title:  fmt.Sprintf("已完成意图识别与检索规划（%d 条子查询）", len(decision.Units)),
		Detail: strings.Join(queryLabels, " / "),
	})
	emitProgress(legacy.ProgressEvent{
		StepID: "r1-search",
		Phase:  "search",
		Status: "running",
		Round:  1,
		Title:  "正在并行检索站内目录、攻略库与联网资料…",
	})
	outcome, err := a.retriever.Execute(runCtx, decision.Units, eff, input.UserID, budget, evidenceStore)
	if err != nil {
		cancel()
		return preparedRun{}, err
	}
	preferRecent := unitsPreferRecent(executedUnits)
	// If local sources yielded zero evidence on a research query and web search is enabled
	// but was not queried yet, automatically broaden once to web search so valid questions
	// about games outside the local catalog/KB still get grounded answers.
	if decision.Tier == entity.TierResearch && len(outcome.Evidence) == 0 && a.config.WebEnabled && !unitsIncludeSource(decision.Units, entity.SourceWeb) && budget.Remaining().ToolCalls > 0 {
		emitProgress(legacy.ProgressEvent{
			StepID: "r1-web-fallback",
			Phase:  "search",
			Status: "running",
			Round:  1,
			Title:  "站内暂无对应记录，正在自动补充联网检索…",
		})
		fallbackFreshness := "stable"
		if preferRecent {
			fallbackFreshness = "recent"
		}
		webUnit := entity.QueryUnit{
			ID:        "q_web_fallback",
			Text:      firstNonEmpty(decision.ResolvedQuery, input.Message),
			Sources:   []entity.QuerySource{entity.SourceWeb},
			Freshness: fallbackFreshness,
		}
		executedUnits = append(executedUnits, webUnit)
		if webOut, webErr := a.retriever.Execute(runCtx, []entity.QueryUnit{webUnit}, eff, input.UserID, budget, evidenceStore); webErr == nil && len(webOut.Evidence) > 0 {
			outcome.AllSourcesFailed = false
			outcome = mergeRetrievalOutcomes(outcome, webOut, collectRequiredFacets(decision.Units))
			emitProgress(legacy.ProgressEvent{
				StepID: "r1-web-fallback",
				Phase:  "search",
				Status: "done",
				Round:  1,
				Count:  len(webOut.Evidence),
				Title:  fmt.Sprintf("联网补充检索完成（命中 %d 条资料）", len(webOut.Evidence)),
			})
		} else {
			if webErr != nil {
				if outcome.SourceErrors == nil {
					outcome.SourceErrors = make(map[string]string)
				}
				outcome.SourceErrors[string(entity.SourceWeb)] = ErrorClass(webErr)
			} else if len(webOut.SourceErrors) > 0 {
				if outcome.SourceErrors == nil {
					outcome.SourceErrors = make(map[string]string, len(webOut.SourceErrors))
				}
				for src, msg := range webOut.SourceErrors {
					outcome.SourceErrors[src] = msg
				}
			}
			if len(outcome.SourceErrors) > 0 && !outcome.AllSourcesFailed {
				outcome.Partial = true
			}
			emitProgress(legacy.ProgressEvent{
				StepID: "r1-web-fallback",
				Phase:  "search",
				Status: "degraded",
				Round:  1,
				Title:  "联网补充检索未命中新资料",
			})
		}
	}
	r1Status := "done"
	if outcome.Partial || outcome.AllSourcesFailed {
		r1Status = "degraded"
	}
	emitProgress(legacy.ProgressEvent{
		StepID: "r1-search",
		Phase:  "search",
		Status: r1Status,
		Round:  1,
		Count:  len(outcome.Evidence),
		Title:  fmt.Sprintf("多源并行检索完成（命中 %d 条资料）", len(outcome.Evidence)),
	})
	if outcome.AllSourcesFailed {
		RecordAssistantFallbackWithMetrics(runCtx, a.metrics, "retrieval", "all_sources_failed")
		degradeReasons = append(degradeReasons, legacy.DegradeReasonRetrievalAllFailed)
		request.Notes = append(request.Notes, ResearchEvidenceUnavailableNote)
		return preparedRun{
			request:        request,
			budget:         budget,
			runCtx:         runCtx,
			cancel:         cancel,
			tier:           decision.Tier,
			skillID:        decision.SkillID,
			progress:       snapshotProgress(),
			degradeReasons: legacy.NormalizeDegradeReasons(degradeReasons),
		}, nil
	}
	if len(outcome.MissingFacets) > 0 && a.replan != nil {
		replanStarted := time.Now()
		emitProgress(legacy.ProgressEvent{
			StepID: "r2-replan",
			Phase:  "evaluate",
			Status: "running",
			Round:  2,
			Title:  fmt.Sprintf("检测到 %d 项信息缺口，正在定向补搜…", len(outcome.MissingFacets)),
			Detail: strings.Join(outcome.MissingFacets, "、"),
		})
		failedSources := make(map[entity.QuerySource]string, len(outcome.SourceErrors))
		for src, msg := range outcome.SourceErrors {
			failedSources[entity.QuerySource(src)] = msg
		}
		replanUnits, replanReason, replanErr := a.replan.Replan(
			runCtx,
			firstNonEmpty(decision.ResolvedQuery, input.Message),
			outcome.MissingFacets,
			failedSources,
			allSources,
			allModes,
			a.config.WebEnabled,
			budget,
		)
		if replanErr != nil || (replanReason != "" && replanReason != "no_missing_facets") {
			degradeReasons = append(degradeReasons, legacy.DegradeReasonReplanFallback)
			if replanReason != "" {
				RecordAssistantFallbackWithMetrics(runCtx, a.metrics, "replan", replanReason)
			} else {
				RecordAssistantFallbackWithMetrics(runCtx, a.metrics, "replan", ErrorClass(replanErr))
			}
		}
		if replanErr == nil && len(replanUnits) > 0 {
			executedUnits = append(executedUnits, replanUnits...)
			preferRecent = unitsPreferRecent(executedUnits)
			retryOutcome, retryErr := a.retriever.Execute(runCtx, replanUnits, eff, input.UserID, budget, evidenceStore)
			if retryErr == nil {
				outcome = mergeRetrievalOutcomes(outcome, retryOutcome, collectRequiredFacets(decision.Units))
			} else {
				degradeReasons = append(degradeReasons, legacy.DegradeReasonRetrievalPartial)
			}
			if !IsTelemetrySuppressed(runCtx) {
				slog.InfoContext(runCtx, "assistant corrective replan completed",
					"event", "assistant.replan",
					"run_id", runID,
					"tier", decision.Tier,
					"fallback_reason", replanReason,
					"remaining_missing_facets", len(outcome.MissingFacets),
					"outcome", "ok",
				)
			}
			RecordAssistantEventWithMetrics(runCtx, a.metrics, "assistant.replan", "replan", "corrective", "ok", "complete", string(decision.Tier), decision.SkillID, replanStarted)
		}
		emitProgress(legacy.ProgressEvent{
			StepID: "r2-replan",
			Phase:  "evaluate",
			Status: "done",
			Round:  2,
			Count:  len(outcome.Evidence),
			Title:  fmt.Sprintf("定向补搜完成（累计 %d 条资料）", len(outcome.Evidence)),
		})
	}
	if outcome.Partial || len(outcome.SourceErrors) > 0 {
		RecordAssistantFallbackWithMetrics(runCtx, a.metrics, "retrieval", "partial_source")
		degradeReasons = append(degradeReasons, legacy.DegradeReasonRetrievalPartial)
		request.Notes = append(request.Notes, FormatSourceDegradationNotes(outcome.SourceErrors)...)
	}
	if len(outcome.MissingFacets) > 0 {
		request.Notes = append(request.Notes, fmt.Sprintf("以下方面在本次检索中缺少可靠证据，请在回答中如实说明缺口，不得编造：%s。", strings.Join(outcome.MissingFacets, "、")))
	}
	outcome.Evidence = RankAndCapWebEvidenceWithFreshness(outcome.Evidence, 6, 2, preferRecent, a.currentTime())
	if (a.fastFetcher != nil || a.fallbackFetcher != nil) && a.config.WebEnabled {
		outcome.Evidence = a.enrichTopWebEvidence(runCtx, outcome.Evidence, preferRecent, outcome.WebDegraded, emitProgress)
	}
	for _, ev := range outcome.Evidence {
		request.Evidence = append(request.Evidence, legacy.Evidence{
			ID:          ev.ID,
			Source:      ev.Source,
			Title:       ev.Title,
			Content:     ev.Content,
			URL:         ev.URL,
			PublishedAt: ev.PublishedAt,
			Score:       ev.Score,
		})
	}

	// Tier 3: Deterministic hard-constraint filtering for game recommendations.
	// When initial catalog lookup by game name/alias returned 0 games, run a
	// bounded summary/genre/platform backfill against the local catalog so
	// EvaluateCatalogCandidates can still enforce hard constraints (price,
	// platform, ownership) deterministically.
	// Only enforce catalog-only refusal when no external web/KB/forum evidence exists;
	// otherwise allow synthesis to recommend directly from retrieved web/KB evidence
	// when the small local catalog has no matching games.
	if decision.Tier == entity.TierPlanning && decision.SkillID == "recommend_games" {
		if len(outcome.CatalogGames) == 0 && a.catalog != nil {
			catQuery := truncateRunesText(firstNonEmpty(decision.ResolvedQuery, input.Message), 100)
			if catQuery != "" {
				catRegion := strings.TrimSpace(eff.Region)
				if catRegion == "" && strings.EqualFold(strings.TrimSpace(eff.Currency), "CNY") {
					catRegion = "CN"
				}
				catCtx, catCancel := context.WithTimeout(runCtx, 500*time.Millisecond)
				catRes, catErr := a.catalog.SearchDetailed(catCtx, catalog.DetailedSearchInput{
					Query:        catQuery,
					Region:       catRegion,
					Currency:     eff.Currency,
					Limit:        10,
					ViewerID:     input.UserID,
					MatchSummary: true,
				})
				catCancel()
				if catErr != nil && !IsTelemetrySuppressed(runCtx) {
					slog.WarnContext(runCtx, "assistant t3 catalog backfill degraded",
						"event", "assistant.catalog.backfill",
						"run_id", runID,
						"error_class", ErrorClass(catErr),
					)
				}
				if catErr == nil && len(catRes.Items) > 0 {
					if outcome.EvidenceBySlug == nil {
						outcome.EvidenceBySlug = make(map[string]string, len(catRes.Items))
					}
					seen := make(map[string]bool, len(catRes.Items))
					for _, game := range catRes.Items {
						if seen[game.Slug] {
							continue
						}
						seen[game.Slug] = true
						stored := evidenceStore.Add(entity.Evidence{
							Source:  "catalog",
							Title:   game.Name,
							Content: FormatCatalogEvidenceContent(game),
							URL:     "/api/games/" + url.PathEscape(game.Slug),
							Score:   1.0,
						})
						outcome.CatalogGames = append(outcome.CatalogGames, game)
						outcome.EvidenceBySlug[game.Slug] = stored.ID
						outcome.Evidence = append(outcome.Evidence, stored)
						request.Evidence = append(request.Evidence, legacy.Evidence{
							ID:          stored.ID,
							Source:      stored.Source,
							Title:       stored.Title,
							Content:     stored.Content,
							URL:         stored.URL,
							PublishedAt: stored.PublishedAt,
							Score:       stored.Score,
						})
					}
				}
			}
		}
		hasExternal := hasNonCatalogEvidence(outcome.Evidence)
		if len(outcome.CatalogGames) > 0 {
			evalResult := EvaluateCatalogCandidates(outcome.CatalogGames, eff, outcome.EvidenceBySlug)
			encoded, _ := json.Marshal(evalResult)
			request.Plan = string(encoded)
			if len(evalResult.Eligible) == 0 {
				if hasExternal {
					request.Notes = append(request.Notes, "站内目录暂无完全符合条件的游戏，请直接基于已检索到的联网与社区证据为用户推荐合适游戏并附带引用，无需拒绝推荐。")
				} else {
					request.Notes = append(request.Notes, "经确定性硬约束校验（已拥有/预算上限/支持平台），当前站内候选无完全满足全部硬条件的游戏；请诚实说明暂无完全符合项，可附带解释被排除原因或建议放宽条件。")
				}
			}
		} else if !hasExternal {
			request.Notes = append(request.Notes, "当前站内目录与外部检索均未命中候选游戏，请如实说明并建议补充偏好或开启深度搜索。")
		}
	}

	emitProgress(legacy.ProgressEvent{
		StepID: "r-synthesize",
		Phase:  "synthesize",
		Status: "done",
		Round:  1,
		Count:  len(request.Evidence),
		Title:  fmt.Sprintf("检索完成，正在综合 %d 条资料撰写回答", len(request.Evidence)),
	})

	normReasons := legacy.NormalizeDegradeReasons(degradeReasons)
	var plan replyCachePlan
	if preFlightCacheKey != "" &&
		decision.Tier == entity.TierResearch &&
		len(normReasons) == 0 &&
		!outcome.WebDegraded &&
		!outcome.KnowledgeDegraded &&
		!unitsPreferRecent(executedUnits) &&
		len(outcome.MissingFacets) == 0 &&
		len(outcome.Evidence) > 0 &&
		!unitsIncludeAnySource(executedUnits, entity.SourceCatalog, entity.SourceForum) &&
		!evidenceHasAnySource(outcome.Evidence, "catalog", "forum") &&
		len(outcome.CatalogGames) == 0 {
		ttl := a.replyCacheCfg.TTL
		if unitsIncludeAnySource(executedUnits, entity.SourceWeb) || evidenceHasAnySource(outcome.Evidence, "web") {
			ttl = a.replyCacheCfg.WebTTL
		}
		plan = replyCachePlan{
			collector: collector,
			key:       preFlightCacheKey,
			eligible:  true,
			ttl:       ttl,
			route:     string(request.Route),
			tier:      string(decision.Tier),
		}
	}

	return preparedRun{
		request:        request,
		budget:         budget,
		runCtx:         runCtx,
		cancel:         cancel,
		tier:           decision.Tier,
		skillID:        decision.SkillID,
		progress:       snapshotProgress(),
		degradeReasons: normReasons,
		cachePlan:      plan,
	}, nil
}

func hasNonCatalogEvidence(items []entity.Evidence) bool {
	for _, ev := range items {
		if strings.ToLower(strings.TrimSpace(ev.Source)) != "catalog" {
			return true
		}
	}
	return false
}

const (
	deepSearchMaxNonWebEvidence = 6
	deepSearchMaxWebEvidence    = 14
	deepSearchMaxWebPerDomain   = 3
	deepSearchMaxTotalEvidence  = 20
)

func capDeepSearchEvidence(items []entity.Evidence, preferRecent bool, now time.Time) []entity.Evidence {
	if len(items) == 0 {
		return items
	}
	priorityNonWeb := make([]entity.Evidence, 0, deepSearchMaxNonWebEvidence)
	otherNonWeb := make([]entity.Evidence, 0, deepSearchMaxNonWebEvidence)
	dedupWeb := make([]entity.Evidence, 0, len(items))
	webIndexByURL := make(map[string]int, len(items))

	for _, ev := range items {
		src := strings.ToLower(strings.TrimSpace(ev.Source))
		if src == "web" {
			key := normalizeEvidenceURL(ev.URL)
			if key != "" {
				if idx, exists := webIndexByURL[key]; exists {
					if utf8.RuneCountInString(strings.TrimSpace(ev.Content)) > utf8.RuneCountInString(strings.TrimSpace(dedupWeb[idx].Content)) {
						dedupWeb[idx] = ev
					}
					continue
				}
				webIndexByURL[key] = len(dedupWeb)
			}
			dedupWeb = append(dedupWeb, ev)
			continue
		}
		if src == "catalog" || src == "forum" {
			priorityNonWeb = append(priorityNonWeb, ev)
		} else {
			otherNonWeb = append(otherNonWeb, ev)
		}
	}

	cappedNonWeb := make([]entity.Evidence, 0, deepSearchMaxNonWebEvidence)
	for _, ev := range priorityNonWeb {
		if len(cappedNonWeb) >= deepSearchMaxNonWebEvidence {
			break
		}
		cappedNonWeb = append(cappedNonWeb, ev)
	}
	for _, ev := range otherNonWeb {
		if len(cappedNonWeb) >= deepSearchMaxNonWebEvidence {
			break
		}
		cappedNonWeb = append(cappedNonWeb, ev)
	}

	combined := make([]entity.Evidence, 0, len(cappedNonWeb)+len(dedupWeb))
	combined = append(combined, cappedNonWeb...)
	combined = append(combined, dedupWeb...)
	ranked := RankAndCapWebEvidenceWithFreshness(combined, deepSearchMaxWebEvidence, deepSearchMaxWebPerDomain, preferRecent, now)
	if len(ranked) > deepSearchMaxTotalEvidence {
		ranked = ranked[:deepSearchMaxTotalEvidence]
	}
	return ranked
}

func normalizeEvidenceURL(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Host == "" {
		return strings.ToLower(trimmed)
	}
	parsed.Scheme = strings.ToLower(parsed.Scheme)
	parsed.Host = strings.ToLower(parsed.Host)
	parsed.Fragment = ""
	parsed.Path = strings.TrimRight(parsed.Path, "/")
	return parsed.String()
}

func messagePrefersRecent(message string) bool {
	lower := strings.ToLower(strings.TrimSpace(message))
	if lower == "" {
		return false
	}
	keywords := []string{
		"最新", "近期", "最近", "发售后", "当前版本", "新赛季", "赛季", "版本更新", "补丁", "热修", "更新内容",
		"latest", "recent", "season", "patch", "hotfix", "update", "roadmap", "2025", "2026",
	}
	for _, kw := range keywords {
		if strings.Contains(lower, kw) {
			return true
		}
	}
	return false
}

func truncateRunesText(s string, maxRunes int) string {
	trimmed := strings.TrimSpace(s)
	if maxRunes <= 0 || utf8.RuneCountInString(trimmed) <= maxRunes {
		return trimmed
	}
	runes := []rune(trimmed)
	return strings.TrimSpace(string(runes[:maxRunes]))
}

func (a *UnifiedAssistant) clearPendingDisambiguation(ctx context.Context, sessionKey string, working *entity.WorkingState) {
	if working == nil || working.PendingDisambiguation == nil {
		return
	}
	working.PendingDisambiguation = nil
	working.UpdatedAt = time.Now().UTC()
	if a.workingState != nil && sessionKey != "" {
		_ = a.workingState.SaveWorkingState(ctx, sessionKey, *working)
	}
}

func (a *UnifiedAssistant) lookupSteamMultiRegionEvidence(
	ctx context.Context,
	gameQuery string,
	messageHint string,
	budget *Budget,
	store *EvidenceStore,
) (legacy.Evidence, bool) {
	if a.livePrice == nil || strings.TrimSpace(gameQuery) == "" {
		return legacy.Evidence{}, false
	}
	if budget != nil {
		if err := budget.TakeTool(ctx); err != nil {
			return legacy.Evidence{}, false
		}
	}
	quote, found, err := a.livePrice.LookupMultiRegion(ctx, gameQuery, messageHint)
	if err != nil || !found {
		return legacy.Evidence{}, false
	}
	stored := store.Add(entity.Evidence{
		Source:  "web",
		Title:   fmt.Sprintf("%s - Steam 多地区实时价格", quote.Title),
		Content: quote.Formatted,
		URL:     quote.StoreURL,
		Score:   0.98,
	})
	return legacy.Evidence{
		ID:      stored.ID,
		Source:  stored.Source,
		Title:   stored.Title,
		Content: stored.Content,
		URL:     stored.URL,
		Score:   stored.Score,
	}, true
}

func (a *UnifiedAssistant) fallbackCatalogWebPriceSearch(
	ctx context.Context,
	targetQuery string,
	eff entity.EffectiveConstraints,
	userID int64,
	budget *Budget,
	store *EvidenceStore,
) []legacy.Evidence {
	if !a.config.WebEnabled || a.retriever == nil || strings.TrimSpace(targetQuery) == "" {
		return nil
	}
	if budget != nil && budget.Remaining().ToolCalls <= 0 {
		return nil
	}
	webUnit := entity.QueryUnit{
		ID:        "t1_price_web_fallback",
		Text:      strings.TrimSpace(targetQuery) + " 各区 价格 售价",
		Sources:   []entity.QuerySource{entity.SourceWeb},
		Freshness: "recent",
	}
	webOut, err := a.retriever.Execute(ctx, []entity.QueryUnit{webUnit}, eff, userID, budget, store)
	if err != nil || len(webOut.Evidence) == 0 {
		return nil
	}
	ranked := RankAndCapWebEvidence(webOut.Evidence, 5, 2)
	out := make([]legacy.Evidence, 0, len(ranked))
	for _, ev := range ranked {
		out = append(out, legacy.Evidence{
			ID:          ev.ID,
			Source:      ev.Source,
			Title:       ev.Title,
			Content:     ev.Content,
			URL:         ev.URL,
			PublishedAt: ev.PublishedAt,
			Score:       ev.Score,
		})
	}
	return out
}

func (a *UnifiedAssistant) handleCatalogFact(
	ctx context.Context,
	decision entity.TriageDecision,
	inputMessage string,
	eff entity.EffectiveConstraints,
	userID int64,
	working entity.WorkingState,
	budget *Budget,
	store *EvidenceStore,
) (entity.WorkingState, []string, []legacy.Evidence, error) {
	updated := working
	updated.SchemaVersion = 1
	updated.UpdatedAt = time.Now().UTC()
	messageHint := firstNonEmpty(decision.ResolvedQuery, inputMessage)

	// Case A: Confirmed slug from pending 1-turn disambiguation.
	if slug := strings.TrimSpace(decision.ConfirmCandidateSlug); slug != "" {
		updated.PendingDisambiguation = nil
		game, err := a.catalog.Get(ctx, slug, eff.Region, eff.Currency, userID)
		if err != nil {
			if errors.Is(err, catalog.ErrNotFound) {
				if liveEv, ok := a.lookupSteamMultiRegionEvidence(ctx, firstNonEmpty(decision.TargetGameQuery, slug), messageHint, budget, store); ok {
					return updated, []string{"站内目录暂未收录该条目，已通过 Steam 官方商店实时查询多地区当前售价。"}, []legacy.Evidence{liveEv}, nil
				}
				return updated, []string{"站内目录未找到该游戏条目，请直接告知用户站内暂未收录。"}, nil, nil
			}
			return updated, nil, nil, err
		}
		stored := store.Add(entity.Evidence{
			Source:  "catalog",
			Title:   game.Name,
			Content: FormatCatalogEvidenceContent(game),
			URL:     "/api/games/" + url.PathEscape(game.Slug),
			Score:   1.0,
		})
		evidence := []legacy.Evidence{{
			ID:      stored.ID,
			Source:  stored.Source,
			Title:   stored.Title,
			Content: stored.Content,
			URL:     stored.URL,
			Score:   stored.Score,
		}}
		if liveEv, ok := a.lookupSteamMultiRegionEvidence(ctx, game.Name, messageHint, budget, store); ok {
			evidence = append(evidence, liveEv)
		}
		return updated, nil, evidence, nil
	}

	// Case B: Search detailed with exact -> alias -> fuzzy disambiguation.
	res, err := a.catalog.SearchDetailed(ctx, catalog.DetailedSearchInput{
		Query:    decision.TargetGameQuery,
		Region:   eff.Region,
		Currency: eff.Currency,
		Limit:    3,
		ViewerID: userID,
	})
	if err != nil {
		return updated, nil, nil, err
	}

	switch res.Disambiguation.Status {
	case catalogentity.DisambiguationExact:
		game := *res.Disambiguation.Exact
		updated.PendingDisambiguation = nil
		stored := store.Add(entity.Evidence{
			Source:  "catalog",
			Title:   game.Name,
			Content: FormatCatalogEvidenceContent(game),
			URL:     "/api/games/" + url.PathEscape(game.Slug),
			Score:   1.0,
		})
		evidence := []legacy.Evidence{{
			ID:      stored.ID,
			Source:  stored.Source,
			Title:   stored.Title,
			Content: stored.Content,
			URL:     stored.URL,
			Score:   stored.Score,
		}}
		if liveEv, ok := a.lookupSteamMultiRegionEvidence(ctx, firstNonEmpty(game.Name, decision.TargetGameQuery), messageHint, budget, store); ok {
			evidence = append(evidence, liveEv)
		}
		return updated, nil, evidence, nil

	case catalogentity.DisambiguationConfirmSingle:
		cand := res.Disambiguation.Candidates[0]
		updated.PendingDisambiguation = &entity.PendingDisambiguation{
			OriginalQuery: decision.TargetGameQuery,
			Intent:        decision.Intent,
			Region:        eff.Region,
			Currency:      eff.Currency,
			Candidates:    []entity.DisambiguationCandidate{{Slug: cand.Game.Slug, Name: cand.Game.Name, Score: cand.Score}},
		}
		note := fmt.Sprintf("站内未精确命中 %q，但找到高相似候选《%s》。请向用户确认“你指的是《%s》吗？”，不要直接假定并报错。", decision.TargetGameQuery, cand.Game.Name, cand.Game.Name)
		return updated, []string{note}, nil, nil

	case catalogentity.DisambiguationChooseMultiple:
		cands := make([]entity.DisambiguationCandidate, 0, len(res.Disambiguation.Candidates))
		names := make([]string, 0, len(res.Disambiguation.Candidates))
		for _, c := range res.Disambiguation.Candidates {
			cands = append(cands, entity.DisambiguationCandidate{Slug: c.Game.Slug, Name: c.Game.Name, Score: c.Score})
			names = append(names, "《"+c.Game.Name+"》")
		}
		updated.PendingDisambiguation = &entity.PendingDisambiguation{
			OriginalQuery: decision.TargetGameQuery,
			Intent:        decision.Intent,
			Region:        eff.Region,
			Currency:      eff.Currency,
			Candidates:    cands,
		}
		note := fmt.Sprintf("站内找到多个相近候选：%s。请列出这些候选让用户选择确认。", strings.Join(names, "、"))
		return updated, []string{note}, nil, nil

	default:
		updated.PendingDisambiguation = nil
		// Step 1: Live multi-region Steam Storefront price lookup.
		if liveEv, ok := a.lookupSteamMultiRegionEvidence(ctx, decision.TargetGameQuery, messageHint, budget, store); ok {
			note := "站内游戏目录暂未收录该条目，已通过 Steam 官方商店实时获取多地区当前售价（国区/港区/台区/美区/日区等）；请按地区清晰对比展示现价、原价与折扣。"
			return updated, []string{note}, []legacy.Evidence{liveEv}, nil
		}
		// Step 2: Automatic web_search fallback for non-Steam exclusives (e.g. Switch/PS5) or unreachable Steam API.
		if webEv := a.fallbackCatalogWebPriceSearch(ctx, decision.TargetGameQuery, eff, userID, budget, store); len(webEv) > 0 {
			note := "站内目录与 Steam 商店均未直接命中该条目，已自动补充外部联网价格参考；请基于检索证据说明对应平台与地区售价并附带引用角标。"
			return updated, []string{note}, webEv, nil
		}
		note := fmt.Sprintf("经站内游戏目录核查，未找到与 %q 匹配的在售条目。请明确告知用户“站内暂未找到该游戏的匹配条目或报价”，不要编造价格。", decision.TargetGameQuery)
		return updated, []string{note}, nil, nil
	}
}

func tierToLegacyRoute(tier entity.Tier) legacy.Route {
	if tier == entity.TierDirect {
		return legacy.RouteDirect
	}
	return legacy.RouteEvidence
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func unitsIncludeSource(units []entity.QueryUnit, target entity.QuerySource) bool {
	for _, u := range units {
		for _, s := range u.Sources {
			if s == target {
				return true
			}
		}
	}
	return false
}

func collectRequiredFacets(units []entity.QueryUnit) []string {
	seen := make(map[string]bool)
	var out []string
	for _, u := range units {
		for _, f := range u.RequiredFacets {
			trimmed := strings.TrimSpace(f)
			if trimmed == "" || seen[trimmed] {
				continue
			}
			seen[trimmed] = true
			out = append(out, trimmed)
		}
	}
	return out
}

func mergeRetrievalOutcomes(base, retry RetrievalOutcome, requiredFacets []string) RetrievalOutcome {
	merged := base
	merged.Evidence = append(append([]entity.Evidence(nil), base.Evidence...), retry.Evidence...)
	if len(retry.CatalogGames) > 0 {
		seenSlug := make(map[string]bool, len(base.CatalogGames))
		merged.CatalogGames = append([]catalogentity.Game(nil), base.CatalogGames...)
		for _, g := range base.CatalogGames {
			seenSlug[g.Slug] = true
		}
		for _, g := range retry.CatalogGames {
			if !seenSlug[g.Slug] {
				seenSlug[g.Slug] = true
				merged.CatalogGames = append(merged.CatalogGames, g)
			}
		}
	}
	if len(retry.EvidenceBySlug) > 0 {
		if merged.EvidenceBySlug == nil {
			merged.EvidenceBySlug = make(map[string]string, len(retry.EvidenceBySlug))
		}
		for slug, id := range retry.EvidenceBySlug {
			if _, exists := merged.EvidenceBySlug[slug]; !exists {
				merged.EvidenceBySlug[slug] = id
			}
		}
	}
	if len(retry.SourceErrors) > 0 {
		if merged.SourceErrors == nil {
			merged.SourceErrors = make(map[string]string, len(retry.SourceErrors))
		}
		for src, msg := range retry.SourceErrors {
			merged.SourceErrors[src] = msg
		}
	}
	if len(merged.SourceErrors) > 0 && !merged.AllSourcesFailed {
		merged.Partial = true
	}
	merged.WebDegraded = base.WebDegraded || retry.WebDegraded
	merged.KnowledgeDegraded = base.KnowledgeDegraded || retry.KnowledgeDegraded
	_, merged.MissingFacets = EvaluateFacetCoverage(requiredFacets, merged.Evidence)
	return merged
}

const (
	fastWebEnrichMaxPages  = 2
	fastWebEnrichTimeout   = 2500 * time.Millisecond
	fastWebFallbackTimeout = 4500 * time.Millisecond
	fastWebEnrichMaxRunes  = 2500
	fastWebSkipMinExisting = 600
)

func unitsPreferRecent(units []entity.QueryUnit) bool {
	for _, u := range units {
		if strings.EqualFold(strings.TrimSpace(u.Freshness), "recent") {
			return true
		}
	}
	return false
}

// enrichTopWebEvidence fills readable body excerpts for up to 2 highest-authority
// web evidence items whose content is still below fastWebSkipMinExisting (600
// runes). Under Scheme A:
//   - When Tavily Extract (fallbackFetcher) is available and web search did not
//     degrade to SearXNG (!webDegraded), it skips fastNaiveChain completely on
//     the T2/T3 hot path (across both stable and recent queries), filters out
//     known full-shield hosts (e.g. steamdb.info) and non-preferred foreign
//     locales before capping at 2 URLs, and issues a single batch extract call
//     under fastWebFallbackTimeout (4.5s).
//   - When fallbackFetcher is unavailable or webDegraded is true, it falls back
//     to fastNaiveChain concurrently under fastWebEnrichTimeout (2.5s).
func (a *UnifiedAssistant) enrichTopWebEvidence(
	ctx context.Context,
	evidence []entity.Evidence,
	_ bool,
	webDegraded bool,
	emit func(legacy.ProgressEvent),
) []entity.Evidence {
	useTavilyBatch := a.fallbackFetcher != nil && !webDegraded
	if (!useTavilyBatch && a.fastFetcher == nil) || len(evidence) == 0 {
		return evidence
	}
	targetIndices := make([]int, 0, fastWebEnrichMaxPages)
	for i, ev := range evidence {
		if len(targetIndices) >= fastWebEnrichMaxPages {
			break
		}
		if ev.Source != "web" || strings.TrimSpace(ev.URL) == "" {
			continue
		}
		tier, _, _ := SourceAuthority(ev.URL)
		if tier >= AuthorityTierLowSEO {
			continue
		}
		if isUnfetchableShieldHost(ev.URL) {
			continue
		}
		if useTavilyBatch && isNonPreferredLocaleURL(ev.URL) {
			continue
		}
		if utf8.RuneCountInString(strings.TrimSpace(ev.Content)) >= fastWebSkipMinExisting {
			continue
		}
		targetIndices = append(targetIndices, i)
	}
	if len(targetIndices) == 0 {
		return evidence
	}

	if emit != nil {
		emit(legacy.ProgressEvent{
			StepID: "r1-fast-read",
			Phase:  "read_page",
			Status: "running",
			Round:  1,
			Count:  len(targetIndices),
			Title:  fmt.Sprintf("正在快速精读高权威网页（%d 篇）…", len(targetIndices)),
		})
	}

	out := append([]entity.Evidence(nil), evidence...)
	var (
		wg       sync.WaitGroup
		mu       sync.Mutex
		enriched int
	)
	applyExcerpt := func(slot int, doc WebPageDocument) bool {
		excerpt := truncateMarkdownRunes(doc.Markdown, fastWebEnrichMaxRunes)
		if excerpt == "" {
			return false
		}
		mu.Lock()
		if strings.TrimSpace(doc.Title) != "" && strings.TrimSpace(out[slot].Title) == "" {
			out[slot].Title = strings.TrimSpace(doc.Title)
		}
		out[slot].Content = "[外网权威正文，非站内售价] " + excerpt
		if out[slot].Score < 0.9 {
			out[slot].Score = 0.9
		}
		enriched++
		mu.Unlock()
		return true
	}

	if useTavilyBatch {
		if ctx.Err() == nil {
			fbCtx, fbCancel := context.WithTimeout(ctx, fastWebFallbackTimeout)
			if bf, ok := a.fallbackFetcher.(BatchWebPageFetcher); ok {
				urls := make([]string, len(targetIndices))
				for i, idx := range targetIndices {
					urls[i] = out[idx].URL
				}
				docs, err := bf.FetchPages(fbCtx, urls)
				if err == nil && len(docs) > 0 {
					for _, idx := range targetIndices {
						if doc, found := docs[out[idx].URL]; found && strings.TrimSpace(doc.Markdown) != "" {
							applyExcerpt(idx, doc)
						}
					}
				}
			} else {
				for _, idx := range targetIndices {
					if fbCtx.Err() != nil {
						break
					}
					doc, err := a.fallbackFetcher.FetchPage(fbCtx, out[idx].URL)
					if err == nil && strings.TrimSpace(doc.Markdown) != "" {
						applyExcerpt(idx, doc)
					}
				}
			}
			fbCancel()
		}
	} else if a.fastFetcher != nil {
		fetchCtx, cancel := context.WithTimeout(ctx, fastWebEnrichTimeout)
		for _, idx := range targetIndices {
			slot := idx
			targetURL := out[slot].URL
			wg.Add(1)
			go func() {
				defer wg.Done()
				doc, err := a.fastFetcher.FetchPage(fetchCtx, targetURL)
				if err != nil || strings.TrimSpace(doc.Markdown) == "" {
					return
				}
				applyExcerpt(slot, doc)
			}()
		}
		wg.Wait()
		cancel()
	}

	if emit != nil {
		status := "done"
		title := fmt.Sprintf("高权威网页快速精读完成（成功 %d/%d 篇）", enriched, len(targetIndices))
		if enriched == 0 {
			status = "degraded"
			title = "高权威网页正文受限，已保留搜索摘要"
		}
		emit(legacy.ProgressEvent{
			StepID: "r1-fast-read",
			Phase:  "read_page",
			Status: status,
			Round:  1,
			Count:  enriched,
			Title:  title,
		})
	}
	return out
}

func truncateMarkdownRunes(raw string, maxRunes int) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || maxRunes <= 0 {
		return trimmed
	}
	if utf8.RuneCountInString(trimmed) <= maxRunes {
		return trimmed
	}
	runes := []rune(trimmed)
	cut := string(runes[:maxRunes])
	if idx := strings.LastIndex(cut, "\n\n"); idx > len(cut)/2 {
		return strings.TrimSpace(cut[:idx]) + "\n…"
	}
	if idx := strings.LastIndexByte(cut, '\n'); idx > len(cut)/2 {
		return strings.TrimSpace(cut[:idx]) + "\n…"
	}
	return strings.TrimSpace(cut) + "…"
}

type runIDContextKey struct{}

const ResearchEvidenceUnavailableNote = "所有检索来源暂时不可用，当前没有可验证证据。请明确告知用户这一限制，只提供不依赖未核实事实的有限回答，并且不要生成引用。"

func runIDFromContext(ctx context.Context) string {
	value, _ := ctx.Value(runIDContextKey{}).(string)
	if value == "" {
		return "unavailable"
	}
	return value
}

type advancedStream struct {
	legacy.AnswerStream
	ctx            context.Context
	runCtx         context.Context
	metrics        *platformmetrics.Registry
	route, runID   string
	tier           string
	budget         *Budget
	started        time.Time
	ttftMS         int64
	evidenceCount  int
	hasPlan        bool
	progress       []legacy.ProgressEvent
	degraded       bool
	degradeReasons []string
	cancel         context.CancelFunc
	mu             sync.Mutex
	closed         bool
	cachePlan      replyCachePlan
	cacheMaxBytes  int
	cacheBuf       bytes.Buffer
	cacheOverflow  bool
	onCacheWrite   func(ctx context.Context, plan replyCachePlan, text, model string, citations []legacy.Citation)
	ttftOnce       sync.Once
	closeOnce      sync.Once
	finishOnce     sync.Once
}

func (s *advancedStream) Route() string { return s.route }

func (s *advancedStream) Citations() []legacy.Citation {
	if cs, ok := s.AnswerStream.(legacy.CitedStream); ok {
		return cs.Citations()
	}
	return nil
}

func (s *advancedStream) Progress() []legacy.ProgressEvent {
	return append([]legacy.ProgressEvent(nil), s.progress...)
}

func (s *advancedStream) Degradation() (*bool, []string) {
	d := s.degraded
	return &d, append([]string(nil), s.degradeReasons...)
}

func (s *advancedStream) Recv() (string, error) {
	chunk, err := s.AnswerStream.Recv()
	if err == nil && chunk != "" {
		s.ttftOnce.Do(func() {
			elapsed := time.Since(s.started)
			s.ttftMS = elapsed.Milliseconds()
			metricRoute := s.tier
			if metricRoute == "" {
				metricRoute = s.route
			}
			RecordAssistantTTFTWithMetrics(s.ctx, s.metrics, metricRoute, elapsed)
		})
		if s.cachePlan.eligible {
			s.mu.Lock()
			if !s.closed && !s.cacheOverflow {
				maxBytes := s.cacheMaxBytes
				if maxBytes <= 0 || maxBytes > MaxReplyCachePayloadBytes {
					maxBytes = MaxReplyCachePayloadBytes
				}
				if s.cacheBuf.Len()+len(chunk) > maxBytes {
					s.cacheOverflow = true
					s.cacheBuf.Reset()
				} else {
					s.cacheBuf.WriteString(chunk)
				}
			}
			s.mu.Unlock()
		}
	}
	if err != nil {
		s.closeWithError(err)
	}
	return chunk, err
}

func (s *advancedStream) Close() {
	s.mu.Lock()
	s.closed = true
	s.cacheBuf.Reset()
	s.mu.Unlock()
	s.closeOnce.Do(s.AnswerStream.Close)
	s.closeWithError(context.Canceled)
}

func (s *advancedStream) closeWithError(err error) {
	s.finishOnce.Do(func() {
		if errors.Is(err, io.EOF) && s.cachePlan.eligible && s.onCacheWrite != nil {
			s.mu.Lock()
			closed := s.closed
			overflow := s.cacheOverflow
			var text string
			if !closed && !overflow {
				text = s.cacheBuf.String()
			}
			s.cacheBuf.Reset()
			s.mu.Unlock()

			parentOK := s.ctx == nil || s.ctx.Err() == nil
			runOK := s.runCtx == nil || s.runCtx.Err() == nil
			if !closed && !overflow && parentOK && runOK && text != "" {
				s.onCacheWrite(s.ctx, s.cachePlan, text, s.Model(), s.Citations())
			}
		}
		outcome := "ok"
		stopReason := "complete"
		errorClass := "none"
		if err != nil && !errors.Is(err, io.EOF) {
			outcome, stopReason, errorClass = "error", StopReason(err), ErrorClass(err)
		}
		LogRunEventWithMetrics(s.ctx, s.metrics, "assistant.run", s.runID, "unified_assistant", "stream_answer", outcome, stopReason, s.started, s.budget.Usage(), slog.String("error_class", errorClass), slog.String("tier", s.tier), slog.String("route", s.route), slog.Int64("ttft_ms", s.ttftMS), slog.Int("evidence_count", s.evidenceCount), slog.Bool("has_plan", s.hasPlan))
		s.cancel()
	})
}

func newAgentRunID() (string, error) {
	var value [16]byte
	if _, err := io.ReadFull(rand.Reader, value[:]); err != nil {
		return "", err
	}
	value[6] = value[6]&0x0f | 0x40
	value[8] = value[8]&0x3f | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", value[:4], value[4:6], value[6:8], value[8:10], value[10:]), nil
}

var _ legacy.Assistant = (*UnifiedAssistant)(nil)
