package usecase

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/red060324/XiaoLanHe/internal/assistant/entity"
	catalogentity "github.com/red060324/XiaoLanHe/internal/catalog/entity"
	catalog "github.com/red060324/XiaoLanHe/internal/catalog/usecase"
	legacy "github.com/red060324/XiaoLanHe/internal/usecase"
)

type CatalogRetriever interface {
	SearchDetailed(context.Context, catalog.DetailedSearchInput) (catalog.DetailedSearchResult, error)
	Get(context.Context, string, string, string, int64) (catalogentity.Game, error)
}

type KnowledgeRetriever interface {
	SearchEvidence(context.Context, string, string, string, string, int) ([]legacy.Evidence, error)
}

// DegradedKnowledgeRetriever is an optional narrow extension implemented by
// SearchAdapter so ParallelRetriever can propagate implicit Graphiti degradation
// (PG fallback, Rerank degradation, source resolution or group listing errors)
// to prevent writing degraded answers into the shared reply cache.
type DegradedKnowledgeRetriever interface {
	SearchEvidenceWithMeta(ctx context.Context, query, gameCode, regionCode, mode string, limit int) ([]legacy.Evidence, bool, error)
}

type ForumRetriever interface {
	SearchForum(context.Context, string, int) ([]legacy.Evidence, error)
}

type WebRetriever interface {
	SearchWeb(context.Context, string) ([]legacy.Evidence, error)
}

type FreshnessWebRetriever interface {
	WebRetriever
	SearchWebWithOptions(ctx context.Context, query, freshness string) ([]legacy.Evidence, error)
}

type ParallelRetrievalConfig struct {
	CatalogTimeout  time.Duration
	ForumTimeout    time.Duration
	LightRAGTimeout time.Duration
	WebTimeout      time.Duration
	WebEnabled      bool
}

func (c ParallelRetrievalConfig) withDefaults() ParallelRetrievalConfig {
	if c.CatalogTimeout <= 0 {
		c.CatalogTimeout = 500 * time.Millisecond
	}
	if c.ForumTimeout <= 0 {
		c.ForumTimeout = 600 * time.Millisecond
	}
	if c.LightRAGTimeout <= 0 {
		c.LightRAGTimeout = 4500 * time.Millisecond
	}
	if c.WebTimeout <= 0 {
		c.WebTimeout = 4000 * time.Millisecond
	}
	return c
}

type ParallelRetriever struct {
	catalog   CatalogRetriever
	knowledge KnowledgeRetriever
	forum     ForumRetriever
	web       WebRetriever
	config    ParallelRetrievalConfig
}

func NewParallelRetriever(
	catalogRetriever CatalogRetriever,
	knowledgeRetriever KnowledgeRetriever,
	forumRetriever ForumRetriever,
	webRetriever WebRetriever,
	cfg ParallelRetrievalConfig,
) *ParallelRetriever {
	return &ParallelRetriever{
		catalog:   catalogRetriever,
		knowledge: knowledgeRetriever,
		forum:     forumRetriever,
		web:       webRetriever,
		config:    cfg.withDefaults(),
	}
}

type RetrievalOutcome struct {
	Evidence          []entity.Evidence
	CatalogGames      []catalogentity.Game
	EvidenceBySlug    map[string]string
	CoveredFacets     []string
	MissingFacets     []string
	SourceErrors      map[string]string
	Partial           bool
	AllSourcesFailed  bool
	WebDegraded       bool
	KnowledgeDegraded bool
}

func (r *ParallelRetriever) Execute(
	ctx context.Context,
	units []entity.QueryUnit,
	eff entity.EffectiveConstraints,
	userID int64,
	budget *Budget,
	store *EvidenceStore,
) (RetrievalOutcome, error) {
	if store == nil {
		store = NewEvidenceStore()
	}
	type task struct {
		unit   entity.QueryUnit
		source entity.QuerySource
	}
	var tasks []task
	for _, unit := range units {
		for _, source := range unit.Sources {
			if source == entity.SourceWeb && (!r.config.WebEnabled || r.web == nil) {
				continue
			}
			tasks = append(tasks, task{unit: unit, source: source})
		}
	}
	if len(tasks) == 0 {
		return RetrievalOutcome{EvidenceBySlug: map[string]string{}, SourceErrors: map[string]string{}}, nil
	}

	var (
		mu                sync.Mutex
		wg                sync.WaitGroup
		evidence          []entity.Evidence
		catalogGames      []catalogentity.Game
		seenGames         = map[string]bool{}
		seenEvidence      = map[string]bool{}
		evidenceBySlug    = map[string]string{}
		sourceErrors      = map[string]string{}
		successCount      int
		failCount         int
		webDegraded       bool
		knowledgeDegraded bool
	)

	addEvidence := func(item entity.Evidence, gameSlug string) {
		key := strings.ToLower(item.Source + "|" + item.URL + "|" + item.Title)
		if seenEvidence[key] {
			return
		}
		seenEvidence[key] = true
		stored := store.Add(item)
		evidence = append(evidence, stored)
		if gameSlug != "" {
			if _, exists := evidenceBySlug[gameSlug]; !exists {
				evidenceBySlug[gameSlug] = stored.ID
			}
		}
	}

	for _, t := range tasks {
		// Only external web searches consume tool-call budget; internal MySQL/LightRAG
		// lookups are bounded by per-source timeouts and query-unit limits.
		if budget != nil && t.source == entity.SourceWeb {
			if err := budget.TakeTool(ctx); err != nil {
				mu.Lock()
				sourceErrors[string(t.source)] = "budget_exceeded"
				mu.Unlock()
				continue
			}
		}
		wg.Add(1)
		go func(cur task) {
			defer wg.Done()
			switch cur.source {
			case entity.SourceCatalog:
				if r.catalog == nil {
					return
				}
				tCtx, cancel := context.WithTimeout(ctx, r.config.CatalogTimeout)
				defer cancel()
				region := cur.unit.Filters.Region
				if region == "" {
					region = eff.Region
				}
				res, err := r.catalog.SearchDetailed(tCtx, catalog.DetailedSearchInput{
					Query:    cur.unit.Text,
					Region:   region,
					Currency: eff.Currency,
					Limit:    5,
					ViewerID: userID,
				})
				mu.Lock()
				defer mu.Unlock()
				if err != nil {
					failCount++
					sourceErrors["catalog"] = classifySourceErr(err)
					return
				}
				successCount++
				for _, game := range res.Items {
					if !seenGames[game.Slug] {
						seenGames[game.Slug] = true
						catalogGames = append(catalogGames, game)
					}
					addEvidence(entity.Evidence{
						Source:  "catalog",
						Title:   game.Name,
						Content: FormatCatalogEvidenceContent(game),
						URL:     "/api/games/" + url.PathEscape(game.Slug),
						Score:   1.0,
					}, game.Slug)
				}

			case entity.SourceLightRAG:
				if r.knowledge == nil {
					return
				}
				tCtx, cancel := context.WithTimeout(ctx, r.config.LightRAGTimeout)
				defer cancel()
				region := cur.unit.Filters.Region
				if region == "" {
					region = eff.Region
				}
				mode := string(cur.unit.LightRAGMode)
				if mode == "" {
					mode = string(entity.LightRAGMix)
				}
				var (
					items  []legacy.Evidence
					kbDegr bool
					err    error
				)
				if dkr, ok := r.knowledge.(DegradedKnowledgeRetriever); ok {
					items, kbDegr, err = dkr.SearchEvidenceWithMeta(tCtx, cur.unit.Text, cur.unit.Filters.GameCode, region, mode, 5)
				} else {
					items, err = r.knowledge.SearchEvidence(tCtx, cur.unit.Text, cur.unit.Filters.GameCode, region, mode, 5)
				}
				mu.Lock()
				defer mu.Unlock()
				if err != nil {
					failCount++
					sourceErrors["lightrag"] = classifySourceErr(err)
					return
				}
				if kbDegr {
					knowledgeDegraded = true
				}
				successCount++
				for _, item := range items {
					addEvidence(entity.Evidence{
						Source:  "lightrag",
						Title:   item.Title,
						Content: item.Content,
						URL:     item.URL,
						Score:   item.Score,
					}, "")
				}

			case entity.SourceForum:
				if r.forum == nil {
					return
				}
				tCtx, cancel := context.WithTimeout(ctx, r.config.ForumTimeout)
				defer cancel()
				items, err := r.forum.SearchForum(tCtx, cur.unit.Text, 5)
				mu.Lock()
				defer mu.Unlock()
				if err != nil {
					failCount++
					sourceErrors["forum"] = classifySourceErr(err)
					return
				}
				successCount++
				for _, item := range items {
					addEvidence(entity.Evidence{
						Source:  "forum",
						Title:   item.Title,
						Content: item.Content,
						URL:     item.URL,
						Score:   item.Score,
					}, "")
				}

			case entity.SourceWeb:
				if r.web == nil || !r.config.WebEnabled {
					return
				}
				tCtx, cancel := context.WithTimeout(ctx, r.config.WebTimeout)
				defer cancel()
				var (
					items []legacy.Evidence
					err   error
				)
				if fw, ok := r.web.(FreshnessWebRetriever); ok {
					items, err = fw.SearchWebWithOptions(tCtx, cur.unit.Text, cur.unit.Freshness)
				} else {
					items, err = r.web.SearchWeb(tCtx, cur.unit.Text)
				}
				mu.Lock()
				defer mu.Unlock()
				if err != nil {
					failCount++
					sourceErrors["web"] = classifySourceErr(err)
					return
				}
				successCount++
				for _, item := range items {
					src := strings.ToLower(strings.TrimSpace(item.Source))
					if src != "" && src != "tavily" && src != "web" {
						webDegraded = true
					}
					content := strings.TrimSpace(item.Content)
					if content != "" {
						content = "[外网资讯，非站内售价] " + content
					}
					addEvidence(entity.Evidence{
						Source:      "web",
						Title:       item.Title,
						Content:     content,
						URL:         item.URL,
						PublishedAt: item.PublishedAt,
						Score:       item.Score,
					}, "")
				}
			}
		}(t)
	}
	wg.Wait()

	if errors.Is(ctx.Err(), context.Canceled) {
		return RetrievalOutcome{}, context.Canceled
	}

	required := collectUniqueFacets(units)
	covered, missing := EvaluateFacetCoverage(required, evidence)

	return RetrievalOutcome{
		Evidence:          evidence,
		CatalogGames:      catalogGames,
		EvidenceBySlug:    evidenceBySlug,
		CoveredFacets:     covered,
		MissingFacets:     missing,
		SourceErrors:      sourceErrors,
		Partial:           failCount > 0 && successCount > 0,
		AllSourcesFailed:  failCount > 0 && successCount == 0,
		WebDegraded:       webDegraded,
		KnowledgeDegraded: knowledgeDegraded,
	}, nil
}

func classifySourceErr(err error) string {
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return "deadline"
	case errors.Is(err, context.Canceled):
		return "cancelled"
	default:
		return "dependency_unavailable"
	}
}

func collectUniqueFacets(units []entity.QueryUnit) []string {
	seen := map[string]bool{}
	out := make([]string, 0, 8)
	for _, u := range units {
		for _, f := range u.RequiredFacets {
			norm := strings.ToLower(strings.TrimSpace(f))
			if norm == "" || seen[norm] {
				continue
			}
			seen[norm] = true
			out = append(out, norm)
		}
	}
	return out
}

var facetSynonyms = map[string][]string{
	"price":       {"price", "价格", "售价", "现价", "报价", "cny", "usd", "元", "¥", "$"},
	"edition":     {"edition", "版本", "标准版", "豪华版", "终极版"},
	"platform":    {"platform", "平台", "pc", "switch", "ps5", "ps4", "xbox", "steam"},
	"multiplayer": {"multiplayer", "co-op", "coop", "联机", "多人", "双人", "合作"},
	"genre":       {"genre", "类型", "rpg", "动作", "肉鸽", "roguelike", "策略", "射击", "模拟"},
	"healing":     {"healing", "heal", "治疗", "回血", "回复", "生命"},
	"patch":       {"patch", "版本", "补丁", "更新", "热修", "改动"},
	"mechanics":   {"mechanics", "机制", "技能", "护符", "流派", "配装", "数值"},
}

// EvaluateFacetCoverage checks facet coverage using bilingual synonym groups
// instead of English-only lowercase substring matching.
func EvaluateFacetCoverage(required []string, evidence []entity.Evidence) (covered []string, missing []string) {
	if len(required) == 0 {
		return nil, nil
	}
	var b strings.Builder
	for _, item := range evidence {
		b.WriteString(strings.ToLower(item.Title))
		b.WriteByte(' ')
		b.WriteString(strings.ToLower(item.Content))
		b.WriteByte(' ')
	}
	haystack := b.String()
	for _, facet := range required {
		norm := strings.ToLower(strings.TrimSpace(facet))
		terms := facetSynonyms[norm]
		if len(terms) == 0 {
			terms = []string{norm}
		}
		matched := false
		for _, term := range terms {
			if strings.Contains(haystack, term) {
				matched = true
				break
			}
		}
		if matched {
			covered = append(covered, facet)
		} else {
			missing = append(missing, facet)
		}
	}
	return covered, missing
}

func FormatSourceDegradationNotes(sourceErrors map[string]string) []string {
	if len(sourceErrors) == 0 {
		return nil
	}
	notes := make([]string, 0, len(sourceErrors))
	for src, reason := range sourceErrors {
		notes = append(notes, fmt.Sprintf("数据源 %s 暂时受限（%s），当前回答基于其他可用来源生成。", src, reason))
	}
	return notes
}
