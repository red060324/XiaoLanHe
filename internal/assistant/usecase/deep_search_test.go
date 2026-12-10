package usecase

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/red060324/XiaoLanHe/internal/assistant/entity"
	legacy "github.com/red060324/XiaoLanHe/internal/usecase"
)

type stubDeepPlanner struct {
	plan      DeepSearchPlan
	followUps []string
}

func (s *stubDeepPlanner) Decompose(_ context.Context, _ string, _ string, _ int, budget *Budget) (DeepSearchPlan, error) {
	if budget != nil {
		_ = budget.TakeModelPreserving(context.Background(), 1)
	}
	return s.plan, nil
}

func (s *stubDeepPlanner) FollowUpQueries(_ context.Context, _ string, _ []string, _ []string, _ int, budget *Budget) ([]string, error) {
	if budget != nil {
		_ = budget.TakeModelPreserving(context.Background(), 1)
	}
	return s.followUps, nil
}

type stubPageExtractor struct {
	calls atomic.Int32
	err   error
	reply string
}

func (s *stubPageExtractor) ExtractRelevant(_ context.Context, subQuery, pageTitle, _ string, _ int, budget *Budget) (string, error) {
	s.calls.Add(1)
	if budget != nil {
		if err := budget.TakeModelPreserving(context.Background(), 1); err != nil {
			return "", err
		}
	}
	if s.err != nil {
		return "", s.err
	}
	return s.reply + " (" + pageTitle + " / " + subQuery + ")", nil
}

type stubDeepWebSearcher struct {
	byQuery map[string][]DeepWebSearchItem
}

func (s *stubDeepWebSearcher) SearchWebDetailed(_ context.Context, query string, _ int) ([]DeepWebSearchItem, error) {
	return s.byQuery[query], nil
}

type stubWebPageFetcher struct {
	pages map[string]WebPageDocument
	errs  map[string]error
}

func (s *stubWebPageFetcher) FetchPage(_ context.Context, targetURL string) (WebPageDocument, error) {
	if err, ok := s.errs[targetURL]; ok {
		return WebPageDocument{}, err
	}
	if doc, ok := s.pages[targetURL]; ok {
		return doc, nil
	}
	return WebPageDocument{}, errors.New("not found")
}

func TestDeepSearchExecutorMultiRoundPassthroughExtractionAndDegradation(t *testing.T) {
	shortPage := "# 紫云山进入方法\n\n在盘丝洞碎玉池与底层两次击败黑手道人后，互动壁画即可进入紫云山隐藏地图。"
	oversizedPage := "# 万字全支线大百科\n\n" + strings.Repeat("这是铺垫章节与地图背景描述，详细介绍盘丝岭各个土地庙的位置与怪物分布。\n\n", 220)

	planner := &stubDeepPlanner{
		plan: DeepSearchPlan{
			TargetGame:     "黑神话：悟空",
			SubQueries:     []string{"黑神话 紫云山 进入条件"},
			RequiredFacets: []string{"进入条件", "补丁"},
		},
		followUps: []string{"黑神话 紫云山 最新补丁 改动"},
	}
	extractor := &stubPageExtractor{
		reply: strings.Repeat("定向摘录核心要点：先击败毒敌大王与靡道人，最后挑战晦月魔君可拿齐法宝绣花针与耦雹。", 4),
	}
	webSearcher := &stubDeepWebSearcher{
		byQuery: map[string][]DeepWebSearchItem{
			"黑神话 紫云山 进入条件": {
				{Title: "紫云山进入指南", URL: "https://www.gamersky.com/ziyun-entry", Excerpt: "两次击败黑手道人", SiteName: "gamersky.com"},
				{Title: "紫云山万字全收集", URL: "https://www.ign.com.cn/ziyun-mega", Excerpt: "全支线顺序详解", SiteName: "ign.com.cn"},
				{Title: "反爬受限站点", URL: "https://protected.example.com/ziyun", Excerpt: "搜索摘要兜底：靡道人支线需在晦月魔君前完成", SiteName: "protected.example.com"},
			},
			"黑神话 紫云山 最新补丁 改动": {
				{Title: "最新补丁更新说明", URL: "https://store.steampowered.com/news/wukong-patch", Excerpt: "1.0.9 补丁修复了紫云山靡道人掉落异常问题", SiteName: "store.steampowered.com"},
			},
		},
	}
	fetcher := &stubWebPageFetcher{
		pages: map[string]WebPageDocument{
			"https://www.gamersky.com/ziyun-entry": {
				URL:      "https://www.gamersky.com/ziyun-entry",
				Title:    "紫云山进入指南",
				Markdown: shortPage,
				Provider: "naive",
			},
			"https://www.ign.com.cn/ziyun-mega": {
				URL:      "https://www.ign.com.cn/ziyun-mega",
				Title:    "紫云山万字全收集",
				Markdown: oversizedPage,
				Provider: "ark",
			},
			"https://store.steampowered.com/news/wukong-patch": {
				URL:      "https://store.steampowered.com/news/wukong-patch",
				Title:    "最新补丁更新说明",
				Markdown: "# 1.0.9 更新补丁\n\n本次版本更新修复了紫云山靡道人支线在击败晦月魔君后无法触发对白的问题。",
				Provider: "naive",
			},
		},
		errs: map[string]error{
			"https://protected.example.com/ziyun": errors.New("both naive and ark failed"),
		},
	}

	if utf8.RuneCountInString(oversizedPage) <= 7000 {
		t.Fatalf("expected oversizedPage > 7000 runes, got %d", utf8.RuneCountInString(oversizedPage))
	}

	cfg := DeepSearchConfig{
		OverallTimeout:     30 * time.Second,
		SearchTimeout:      2 * time.Second,
		SearchMaxResults:   8,
		MaxRounds:          3,
		PerRoundFetch:      3,
		MaxFetchedPages:    6,
		MaxModelCalls:      12,
		MaxToolCalls:       20,
		PassthroughChars:   7000,
		ExtractTargetChars: 2500,
		ExtractTimeout:     2 * time.Second,
		WebEnabled:         true,
	}
	exec := NewDeepSearchExecutor(planner, extractor, nil, webSearcher, fetcher, cfg)
	budget, err := NewBudget(cfg.BudgetLimit())
	if err != nil {
		t.Fatal(err)
	}
	store := NewEvidenceStore()
	var events []legacy.ProgressEvent

	outcome, err := exec.Execute(
		context.Background(),
		"黑神话紫云山怎么进，最新补丁有什么改动？",
		"",
		entity.EffectiveConstraints{},
		0,
		budget,
		store,
		func(ev legacy.ProgressEvent) {
			events = append(events, ev)
		},
	)
	if err != nil {
		t.Fatalf("Execute err=%v", err)
	}

	// Only the 1 oversized page (>7,000 runes) should invoke the targeted extractor;
	// the 2 short pages (<=7,000 runes) must pass through verbatim!
	if extractor.calls.Load() != 1 {
		t.Fatalf("extractor calls=%d, want 1", extractor.calls.Load())
	}

	// Both facets ("进入条件" & "补丁") are covered by Round 2, so Round 3 stops early!
	if len(outcome.MissingFacets) != 0 {
		t.Fatalf("missing facets=%v, want empty", outcome.MissingFacets)
	}
	for _, ev := range events {
		if ev.Round > 2 {
			t.Fatalf("expected early stop after round 2, got round %d event: %#v", ev.Round, ev)
		}
	}

	// Verify degraded search-summary fallback was retained when page fetch failed.
	var foundShortVerbatim, foundExtracted, foundDegradedSummary bool
	for _, ev := range outcome.Evidence {
		if strings.Contains(ev.Content, "两次击败黑手道人后，互动壁画即可进入紫云山隐藏地图") {
			foundShortVerbatim = true
		}
		if strings.Contains(ev.Content, "定向摘录核心要点") {
			foundExtracted = true
		}
		if strings.Contains(ev.Content, "搜索摘要兜底：靡道人支线需在晦月魔君前完成") {
			foundDegradedSummary = true
		}
	}
	if !foundShortVerbatim || !foundExtracted || !foundDegradedSummary {
		t.Fatalf("short=%v extracted=%v degraded=%v evidence=%#v", foundShortVerbatim, foundExtracted, foundDegradedSummary, outcome.Evidence)
	}

	// Ensure at least 1 model call remains reserved for AnswerNode synthesis!
	if budget.Remaining().ModelCalls < 1 {
		t.Fatalf("remaining model calls=%d, must reserve >=1 for synthesis", budget.Remaining().ModelCalls)
	}
}
