package usecase

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/red060324/XiaoLanHe/internal/assistant/entity"
	legacy "github.com/red060324/XiaoLanHe/internal/usecase"
)

var ErrBlockedWebPageURL = errors.New("blocked non-public web page URL")

type WebPageDocument struct {
	URL       string
	Title     string
	Markdown  string
	Provider  string
	Truncated bool
}

type WebPageFetcher interface {
	FetchPage(ctx context.Context, targetURL string) (WebPageDocument, error)
}

type BatchWebPageFetcher interface {
	FetchPages(ctx context.Context, targetURLs []string) (map[string]WebPageDocument, error)
}

type DeepWebSearchItem struct {
	Title       string
	URL         string
	Excerpt     string
	SiteName    string
	PublishedAt string
	Source      string
}

type DeepWebSearcher interface {
	SearchWebDetailed(ctx context.Context, query string, limit int) ([]DeepWebSearchItem, error)
}

type DeepSearchPlan struct {
	SubQueries     []string
	RequiredFacets []string
	TargetGame     string
}

type DeepSearchPlannerNode interface {
	Decompose(ctx context.Context, message, contextText string, maxQueries int, budget *Budget) (DeepSearchPlan, error)
	FollowUpQueries(ctx context.Context, message string, missingFacets []string, priorQueries []string, maxQueries int, budget *Budget) ([]string, error)
}

type PageContentExtractorNode interface {
	ExtractRelevant(ctx context.Context, subQuery, pageTitle, rawMarkdown string, targetChars int, budget *Budget) (string, error)
}

type DeepSearchConfig struct {
	OverallTimeout     time.Duration
	SearchTimeout      time.Duration
	SearchMaxResults   int
	MaxRounds          int
	PerRoundFetch      int
	MaxFetchedPages    int
	MaxModelCalls      int
	MaxToolCalls       int
	PassthroughChars   int
	ExtractTargetChars int
	ExtractTimeout     time.Duration
	WebEnabled         bool
}

func (c DeepSearchConfig) withDefaults() DeepSearchConfig {
	if c.OverallTimeout <= 0 {
		c.OverallTimeout = 75 * time.Second
	}
	if c.SearchTimeout <= 0 {
		c.SearchTimeout = 8 * time.Second
	}
	if c.SearchMaxResults <= 0 {
		c.SearchMaxResults = 8
	}
	if c.MaxRounds <= 0 {
		c.MaxRounds = 3
	}
	if c.PerRoundFetch <= 0 {
		c.PerRoundFetch = 3
	}
	if c.MaxFetchedPages <= 0 {
		c.MaxFetchedPages = 6
	}
	if c.MaxModelCalls <= 0 {
		c.MaxModelCalls = 12
	}
	if c.MaxToolCalls <= 0 {
		c.MaxToolCalls = 20
	}
	if c.PassthroughChars <= 0 {
		c.PassthroughChars = 7000
	}
	if c.ExtractTargetChars <= 0 {
		c.ExtractTargetChars = 2500
	}
	if c.ExtractTimeout <= 0 {
		c.ExtractTimeout = 8 * time.Second
	}
	return c
}

func (c DeepSearchConfig) BudgetLimit() entity.BudgetLimit {
	cfg := c.withDefaults()
	return entity.BudgetLimit{
		ModelCalls:          cfg.MaxModelCalls,
		ToolCalls:           cfg.MaxToolCalls,
		Delegations:         3,
		TimeoutMilliseconds: cfg.OverallTimeout.Milliseconds(),
	}
}

type DeepSearchOutcome struct {
	Evidence       []entity.Evidence
	Notes          []string
	MissingFacets  []string
	Degraded       bool
	DegradeReasons []string
}

type DeepSearchRunner interface {
	BudgetLimit() entity.BudgetLimit
	Execute(
		ctx context.Context,
		message string,
		contextText string,
		eff entity.EffectiveConstraints,
		userID int64,
		budget *Budget,
		store *EvidenceStore,
		emit func(legacy.ProgressEvent),
	) (DeepSearchOutcome, error)
}

func (c DeepSearchConfig) WithDefaults() DeepSearchConfig {
	return c.withDefaults()
}

type DeepSearchExecutor struct {
	planner   DeepSearchPlannerNode
	extractor PageContentExtractorNode
	retriever *ParallelRetriever
	webSearch DeepWebSearcher
	fetcher   WebPageFetcher
	config    DeepSearchConfig
}

func NewDeepSearchExecutor(
	planner DeepSearchPlannerNode,
	extractor PageContentExtractorNode,
	retriever *ParallelRetriever,
	webSearch DeepWebSearcher,
	fetcher WebPageFetcher,
	cfg DeepSearchConfig,
) *DeepSearchExecutor {
	return &DeepSearchExecutor{
		planner:   planner,
		extractor: extractor,
		retriever: retriever,
		webSearch: webSearch,
		fetcher:   fetcher,
		config:    cfg.withDefaults(),
	}
}

func (e *DeepSearchExecutor) BudgetLimit() entity.BudgetLimit {
	return e.config.BudgetLimit()
}

func (e *DeepSearchExecutor) Execute(
	ctx context.Context,
	message string,
	contextText string,
	eff entity.EffectiveConstraints,
	userID int64,
	budget *Budget,
	store *EvidenceStore,
	emit func(legacy.ProgressEvent),
) (DeepSearchOutcome, error) {
	if store == nil {
		store = NewEvidenceStore()
	}
	var notifyMu sync.Mutex
	notify := func(ev legacy.ProgressEvent) {
		if emit != nil {
			notifyMu.Lock()
			emit(ev)
			notifyMu.Unlock()
		}
	}

	// Step 1: Decompose research question into bounded sub-queries & facets.
	notify(legacy.ProgressEvent{
		StepID: "ds-decompose",
		Phase:  "decompose",
		Status: "running",
		Round:  0,
		Title:  "正在拆解深度研究子问题...",
	})

	plan := FallbackDeepSearchPlan(message)
	if e.planner != nil {
		if planned, err := e.planner.Decompose(ctx, message, contextText, 3, budget); err == nil && len(planned.SubQueries) > 0 {
			plan = sanitizeDeepSearchPlan(planned, message)
		}
	}
	notify(legacy.ProgressEvent{
		StepID: "ds-decompose",
		Phase:  "decompose",
		Status: "done",
		Round:  0,
		Count:  len(plan.SubQueries),
		Title:  fmt.Sprintf("已拆解为 %d 个研究子问题", len(plan.SubQueries)),
		Detail: strings.Join(plan.SubQueries, " / "),
	})

	var (
		allEvidence       []entity.Evidence
		seenEvidenceKey   = map[string]bool{}
		seenQueries       = map[string]bool{}
		seenQueryList     []string
		attemptedWebURLs  = map[string]bool{}
		sourceErrors      = map[string]string{}
		totalFetchedPages int
		activeQueries     = append([]string(nil), plan.SubQueries...)
		lastRound         = 1
	)

	appendEvidence := func(item entity.Evidence) {
		key := strings.ToLower(item.Source + "|" + item.URL + "|" + item.Title)
		if seenEvidenceKey[key] {
			return
		}
		seenEvidenceKey[key] = true
		stored := store.Add(item)
		allEvidence = append(allEvidence, stored)
	}

	for round := 1; round <= e.config.MaxRounds && len(activeQueries) > 0; round++ {
		if ctx.Err() != nil {
			break
		}
		lastRound = round

		roundQueries := make([]string, 0, len(activeQueries))
		for _, q := range activeQueries {
			norm := strings.ToLower(strings.TrimSpace(q))
			if norm == "" || seenQueries[norm] {
				continue
			}
			seenQueries[norm] = true
			seenQueryList = append(seenQueryList, strings.TrimSpace(q))
			roundQueries = append(roundQueries, strings.TrimSpace(q))
		}
		if len(roundQueries) == 0 {
			break
		}

		searchStepID := fmt.Sprintf("ds-r%d-search", round)
		notify(legacy.ProgressEvent{
			StepID: searchStepID,
			Phase:  "search",
			Status: "running",
			Round:  round,
			Title:  fmt.Sprintf("第 %d 轮多源检索中...", round),
			Detail: strings.Join(roundQueries, "；"),
		})

		type candidateWebHit struct {
			item     DeepWebSearchItem
			subQuery string
		}

		var (
			wg           sync.WaitGroup
			mu           sync.Mutex
			localEv      []entity.Evidence
			webHits      []candidateWebHit
			webHitSeen   = map[string]bool{}
			roundDegrade bool
		)

		// 1) Local Catalog + LightRAG + Forum retrieval in parallel.
		if e.retriever != nil {
			localUnits := buildLocalUnitsForRound(round, roundQueries, plan)
			if len(localUnits) > 0 {
				wg.Add(1)
				go func() {
					defer wg.Done()
					localStore := NewEvidenceStore()
					out, err := e.retriever.Execute(ctx, localUnits, eff, userID, budget, localStore)
					mu.Lock()
					defer mu.Unlock()
					if err != nil {
						roundDegrade = true
						return
					}
					if len(out.SourceErrors) > 0 {
						roundDegrade = true
						for k, v := range out.SourceErrors {
							sourceErrors[k] = v
						}
					}
					localEv = append(localEv, out.Evidence...)
				}()
			}
		}

		// 2) External Web Search across round sub-queries (strict allowlist source).
		if e.config.WebEnabled && e.webSearch != nil {
			for _, sq := range roundQueries {
				if budget != nil {
					if err := budget.TakeTool(ctx); err != nil {
						mu.Lock()
						sourceErrors["web"] = "budget_exceeded"
						roundDegrade = true
						mu.Unlock()
						continue
					}
				}
				subQuery := sq
				wg.Add(1)
				go func() {
					defer wg.Done()
					sCtx, cancel := context.WithTimeout(ctx, e.config.SearchTimeout)
					defer cancel()
					items, err := e.webSearch.SearchWebDetailed(sCtx, subQuery, e.config.SearchMaxResults)
					mu.Lock()
					defer mu.Unlock()
					if err != nil {
						sourceErrors["web"] = classifySourceErr(err)
						roundDegrade = true
						return
					}
					for _, it := range items {
						cleanURL, _ := sanitizePublicWebURL(it.URL)
						if cleanURL == "" || webHitSeen[cleanURL] {
							continue
						}
						webHitSeen[cleanURL] = true
						it.URL = cleanURL
						webHits = append(webHits, candidateWebHit{item: it, subQuery: subQuery})
					}
				}()
			}
		}
		wg.Wait()

		for _, ev := range localEv {
			ev.ID = ""
			appendEvidence(ev)
		}

		totalHits := len(localEv) + len(webHits)
		searchStatus := "done"
		if roundDegrade && totalHits == 0 {
			searchStatus = "degraded"
		}
		notify(legacy.ProgressEvent{
			StepID: searchStepID,
			Phase:  "search",
			Status: searchStatus,
			Round:  round,
			Count:  totalHits,
			Title:  fmt.Sprintf("第 %d 轮多源检索完成", round),
			Detail: fmt.Sprintf("命中 %d 条候选资料", totalHits),
		})

		// 3) Rerank candidate web URLs by domain authority (Official > Wiki/Media > Community)
		// before selecting top unseen public URLs for full-page reading.
		sort.SliceStable(webHits, func(i, j int) bool {
			ti, si, _ := SourceAuthority(webHits[i].item.URL)
			tj, sj, _ := SourceAuthority(webHits[j].item.URL)
			if ti != tj {
				return ti < tj
			}
			return si > sj
		})

		remainingPageQuota := max(0, e.config.MaxFetchedPages-totalFetchedPages)
		fetchLimit := min(e.config.PerRoundFetch, remainingPageQuota)
		if e.fetcher == nil || !e.config.WebEnabled {
			fetchLimit = 0
		}

		var toFetch []candidateWebHit
		var summaryOnly []candidateWebHit
		fetchDomainCount := map[string]int{}
		for _, cand := range webHits {
			if attemptedWebURLs[cand.item.URL] {
				continue
			}
			tier, _, dom := SourceAuthority(cand.item.URL)
			if len(toFetch) < fetchLimit && fetchDomainCount[dom] < 2 {
				attemptedWebURLs[cand.item.URL] = true
				if dom != "" {
					fetchDomainCount[dom]++
				}
				toFetch = append(toFetch, cand)
			} else if tier < AuthorityTierLowSEO && strings.TrimSpace(cand.item.Excerpt) != "" && len(summaryOnly) < 3 {
				summaryOnly = append(summaryOnly, cand)
			}
		}

		if len(toFetch) > 0 {
			type fetchedEvidenceResult struct {
				evidence entity.Evidence
				ok       bool
				fetched  bool
			}
			results := make([]fetchedEvidenceResult, len(toFetch))
			var fetchWG sync.WaitGroup

			for idx, cand := range toFetch {
				if budget != nil {
					if err := budget.TakeTool(ctx); err != nil {
						if strings.TrimSpace(cand.item.Excerpt) != "" {
							summaryOnly = append(summaryOnly, cand)
						}
						continue
					}
				}
				slotIdx := idx
				target := cand
				stepID := fmt.Sprintf("ds-r%d-page-%d", round, slotIdx+1)
				domain := target.item.SiteName
				if domain == "" {
					_, domain = sanitizePublicWebURL(target.item.URL)
				}
				displayTitle := firstNonEmpty(target.item.Title, domain, "候选网页")

				notify(legacy.ProgressEvent{
					StepID: stepID,
					Phase:  "read_page",
					Status: "running",
					Round:  round,
					Domain: domain,
					Title:  "正在精读网页：" + displayTitle,
				})

				fetchWG.Add(1)
				go func() {
					defer fetchWG.Done()
					doc, fetchErr := e.fetcher.FetchPage(ctx, target.item.URL)
					if fetchErr != nil || strings.TrimSpace(doc.Markdown) == "" {
						// Safety net: skip blocked unsafe URLs, otherwise retain search summary/snippet.
						if !errors.Is(fetchErr, ErrBlockedWebPageURL) && strings.TrimSpace(target.item.Excerpt) != "" {
							results[slotIdx] = fetchedEvidenceResult{
								ok: true,
								evidence: entity.Evidence{
									Source:  "web",
									Title:   displayTitle,
									Content: "[外网资讯，非站内售价] " + strings.TrimSpace(target.item.Excerpt),
									URL:     target.item.URL,
									Score:   0.5,
								},
							}
							notify(legacy.ProgressEvent{
								StepID: stepID,
								Phase:  "read_page",
								Status: "degraded",
								Round:  round,
								Domain: domain,
								Title:  "网页正文受限，已降级采用搜索摘要：" + displayTitle,
							})
							return
						}
						notify(legacy.ProgressEvent{
							StepID: stepID,
							Phase:  "read_page",
							Status: "degraded",
							Round:  round,
							Domain: domain,
							Title:  "跳过不可达网页：" + displayTitle,
						})
						return
					}

					pageTitle := firstNonEmpty(doc.Title, displayTitle)
					finalContent, detailNote := e.preparePageEvidenceContent(ctx, target.subQuery, pageTitle, doc.Markdown, budget)

					results[slotIdx] = fetchedEvidenceResult{
						ok:      true,
						fetched: true,
						evidence: entity.Evidence{
							Source:  "web",
							Title:   pageTitle,
							Content: "[外网资讯，非站内售价] " + finalContent,
							URL:     target.item.URL,
							Score:   0.92,
						},
					}
					notify(legacy.ProgressEvent{
						StepID: stepID,
						Phase:  "read_page",
						Status: "done",
						Round:  round,
						Domain: domain,
						Title:  "精读网页正文：" + pageTitle,
						Detail: detailNote,
					})
				}()
			}
			fetchWG.Wait()

			for _, res := range results {
				if res.fetched {
					totalFetchedPages++
				}
				if res.ok {
					appendEvidence(res.evidence)
				}
			}
		}

		// Retain up to 3 additional search summaries for breadth without extra fetch cost.
		for _, cand := range summaryOnly {
			excerpt := strings.TrimSpace(cand.item.Excerpt)
			if excerpt == "" {
				continue
			}
			appendEvidence(entity.Evidence{
				Source:  "web",
				Title:   firstNonEmpty(cand.item.Title, cand.item.SiteName, "联网摘要"),
				Content: "[外网资讯，非站内售价] " + excerpt,
				URL:     cand.item.URL,
				Score:   0.55,
			})
		}

		// 4) Evaluate coverage & decide whether another round is warranted.
		_, missing := EvaluateFacetCoverage(plan.RequiredFacets, allEvidence)
		canContinue := round < e.config.MaxRounds &&
			totalFetchedPages < e.config.MaxFetchedPages &&
			len(missing) > 0 &&
			(budget == nil || (budget.Remaining().ModelCalls > 1 && budget.Remaining().ToolCalls > 0))

		if !canContinue {
			break
		}

		evalStepID := fmt.Sprintf("ds-r%d-eval", round)
		notify(legacy.ProgressEvent{
			StepID: evalStepID,
			Phase:  "evaluate",
			Status: "done",
			Round:  round,
			Title:  fmt.Sprintf("发现信息缺口（%s），开启第 %d 轮定向补搜", strings.Join(missing, "、"), round+1),
		})

		var nextQueries []string
		if e.planner != nil {
			if generated, err := e.planner.FollowUpQueries(ctx, message, missing, seenQueryList, 2, budget); err == nil {
				nextQueries = generated
			}
		}
		if len(nextQueries) == 0 {
			for _, f := range missing {
				nextQueries = append(nextQueries, strings.TrimSpace(firstNonEmpty(plan.TargetGame, message)+" "+f))
				if len(nextQueries) >= 2 {
					break
				}
			}
		}
		activeQueries = nextQueries
	}

	_, finalMissing := EvaluateFacetCoverage(plan.RequiredFacets, allEvidence)
	var notes []string
	var degradeReasons []string
	if len(allEvidence) == 0 {
		RecordAssistantFallbackContext(ctx, "deep_search", "all_sources_failed")
		notes = append(notes, ResearchEvidenceUnavailableNote)
		degradeReasons = append(degradeReasons, legacy.DegradeReasonDeepSearchAllFailed)
	} else {
		if len(sourceErrors) > 0 {
			notes = append(notes, FormatSourceDegradationNotes(sourceErrors)...)
			degradeReasons = append(degradeReasons, legacy.DegradeReasonDeepSearchPartial)
		}
		if len(finalMissing) > 0 {
			notes = append(notes, fmt.Sprintf("深度搜索已完成多轮核查，但以下细节仍缺少权威实证，请在回答中如实标注，切勿臆造：%s。", strings.Join(finalMissing, "、")))
		}
	}
	degradeReasons = legacy.NormalizeDegradeReasons(degradeReasons)

	notify(legacy.ProgressEvent{
		StepID: "ds-synthesize",
		Phase:  "synthesize",
		Status: "done",
		Round:  lastRound,
		Count:  len(allEvidence),
		Title:  fmt.Sprintf("已完成深度检索，正在综合 %d 条多源资料撰写回答", len(allEvidence)),
	})

	return DeepSearchOutcome{
		Evidence:       allEvidence,
		Notes:          notes,
		MissingFacets:  finalMissing,
		Degraded:       len(degradeReasons) > 0,
		DegradeReasons: degradeReasons,
	}, nil
}

func (e *DeepSearchExecutor) preparePageEvidenceContent(
	ctx context.Context,
	subQuery string,
	pageTitle string,
	rawMarkdown string,
	budget *Budget,
) (string, string) {
	runeLen := utf8.RuneCountInString(rawMarkdown)
	if runeLen <= e.config.PassthroughChars {
		return rawMarkdown, fmt.Sprintf("全文直通（%d 字）", runeLen)
	}
	if e.extractor != nil {
		exCtx, cancel := context.WithTimeout(ctx, e.config.ExtractTimeout)
		extracted, err := e.extractor.ExtractRelevant(exCtx, subQuery, pageTitle, rawMarkdown, e.config.ExtractTargetChars, budget)
		cancel()
		if err == nil && utf8.RuneCountInString(strings.TrimSpace(extracted)) >= 80 {
			trimmed := strings.TrimSpace(extracted)
			return trimmed, fmt.Sprintf("长文定向摘录（%d -> %d 字）", runeLen, utf8.RuneCountInString(trimmed))
		}
	}
	truncated := TruncateOnParagraphBoundary(rawMarkdown, e.config.PassthroughChars)
	return truncated, fmt.Sprintf("长文段落截断（%d -> %d 字）", runeLen, utf8.RuneCountInString(truncated))
}

func TruncateOnParagraphBoundary(text string, maxRunes int) string {
	text = strings.TrimSpace(text)
	if maxRunes <= 0 || utf8.RuneCountInString(text) <= maxRunes {
		return text
	}
	runes := []rune(text)
	window := string(runes[:maxRunes])
	if idx := strings.LastIndex(window, "\n\n"); idx > len(window)/2 {
		return strings.TrimSpace(window[:idx])
	}
	if idx := strings.LastIndex(window, "\n"); idx > len(window)*2/3 {
		return strings.TrimSpace(window[:idx])
	}
	return strings.TrimSpace(window)
}

func FallbackDeepSearchPlan(message string) DeepSearchPlan {
	clean := strings.TrimSpace(message)
	if clean == "" {
		clean = "游戏攻略详情"
	}
	if utf8.RuneCountInString(clean) > 90 {
		clean = string([]rune(clean)[:90])
	}
	return DeepSearchPlan{
		SubQueries:     []string{clean},
		RequiredFacets: inferDefaultFacets(message),
	}
}

func inferDefaultFacets(message string) []string {
	lower := strings.ToLower(message)
	var facets []string
	checks := []struct {
		facet string
		keys  []string
	}{
		{"price", []string{"多少钱", "价格", "售价", "折扣", "史低", "price"}},
		{"edition", []string{"版本", "豪华版", "标准版", "dlc", "edition"}},
		{"platform", []string{"平台", "配置", "帧率", "ps5", "switch", "steam", "pc"}},
		{"patch", []string{"更新", "补丁", "改动", "最新", "patch"}},
		{"mechanics", []string{"怎么打", "怎么进", "攻略", "支线", "法宝", "机制", "配装", "收集", "boss"}},
	}
	for _, c := range checks {
		for _, k := range c.keys {
			if strings.Contains(lower, k) {
				facets = append(facets, c.facet)
				break
			}
		}
	}
	return facets
}

func sanitizeDeepSearchPlan(plan DeepSearchPlan, fallbackMsg string) DeepSearchPlan {
	var queries []string
	seen := map[string]bool{}
	for _, q := range plan.SubQueries {
		trimmed := strings.TrimSpace(q)
		if trimmed == "" {
			continue
		}
		if utf8.RuneCountInString(trimmed) > 95 {
			trimmed = strings.TrimSpace(string([]rune(trimmed)[:95]))
		}
		key := strings.ToLower(trimmed)
		if seen[key] {
			continue
		}
		seen[key] = true
		queries = append(queries, trimmed)
		if len(queries) >= 4 {
			break
		}
	}
	if len(queries) == 0 {
		return FallbackDeepSearchPlan(fallbackMsg)
	}
	var facets []string
	seenFacet := map[string]bool{}
	for _, f := range plan.RequiredFacets {
		trimmed := strings.TrimSpace(f)
		if trimmed == "" {
			continue
		}
		key := strings.ToLower(trimmed)
		if seenFacet[key] {
			continue
		}
		seenFacet[key] = true
		facets = append(facets, trimmed)
		if len(facets) >= 8 {
			break
		}
	}
	if len(facets) == 0 {
		facets = inferDefaultFacets(fallbackMsg)
	}
	return DeepSearchPlan{
		SubQueries:     queries,
		RequiredFacets: facets,
		TargetGame:     strings.TrimSpace(plan.TargetGame),
	}
}

func buildLocalUnitsForRound(round int, queries []string, plan DeepSearchPlan) []entity.QueryUnit {
	if len(queries) == 0 {
		return nil
	}
	primary := queries[0]
	sources := []entity.QuerySource{entity.SourceLightRAG}
	mode := entity.LightRAGHybrid
	if round == 1 {
		sources = []entity.QuerySource{entity.SourceCatalog, entity.SourceLightRAG, entity.SourceForum}
		mode = entity.LightRAGMix
	}
	units := []entity.QueryUnit{
		{
			ID:             fmt.Sprintf("ds_r%d_u1", round),
			Text:           primary,
			Sources:        sources,
			LightRAGMode:   mode,
			RequiredFacets: plan.RequiredFacets,
		},
	}
	if len(queries) > 1 {
		units = append(units, entity.QueryUnit{
			ID:           fmt.Sprintf("ds_r%d_u2", round),
			Text:         queries[1],
			Sources:      []entity.QuerySource{entity.SourceLightRAG},
			LightRAGMode: entity.LightRAGHybrid,
		})
	}
	return units
}

func sanitizePublicWebURL(raw string) (string, string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", ""
	}
	parsed, err := url.ParseRequestURI(raw)
	if err != nil || parsed.User != nil {
		return "", ""
	}
	scheme := strings.ToLower(parsed.Scheme)
	if (scheme != "http" && scheme != "https") || parsed.Host == "" {
		return "", ""
	}
	domain := strings.TrimPrefix(strings.ToLower(parsed.Hostname()), "www.")
	return parsed.String(), domain
}
