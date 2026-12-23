package usecase

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/red060324/XiaoLanHe/internal/assistant/entity"
	"github.com/red060324/XiaoLanHe/internal/assistant/skill"
	catalogentity "github.com/red060324/XiaoLanHe/internal/catalog/entity"
	catalog "github.com/red060324/XiaoLanHe/internal/catalog/usecase"
	legacy "github.com/red060324/XiaoLanHe/internal/usecase"
)

func TestSourceAuthorityTiers(t *testing.T) {
	cases := []struct {
		url      string
		wantTier int
	}{
		{"https://help.ea.com/zh-cn/help/apex-legends/apex-legends/legends-guide/", AuthorityTierOfficial},
		{"https://store.steampowered.com/app/1172470/Apex_Legends/", AuthorityTierOfficial},
		{"https://apexlegends.wiki.gg/wiki/Apex_Legends", AuthorityTierWikiMedia},
		{"https://www.ign.com/wikis/apex-legends/Modes", AuthorityTierWikiMedia},
		{"https://zhuanlan.zhihu.com/p/123456", AuthorityTierCommunity},
		{"https://www.noping.com/blog/apex-legends-modes", AuthorityTierLowSEO},
		{"https://kuku.baidu.com/apex", AuthorityTierLowSEO},
		{"https://example.org/apex-notes", AuthorityTierGeneral},
	}

	for _, tc := range cases {
		tier, score, _ := SourceAuthority(tc.url)
		if tier != tc.wantTier {
			t.Fatalf("SourceAuthority(%q) tier=%d, want %d (score=%.2f)", tc.url, tier, tc.wantTier, score)
		}
		if score <= 0 || score > 1 {
			t.Fatalf("SourceAuthority(%q) score=%.2f out of range", tc.url, score)
		}
	}
}

func TestRankAndCapWebEvidence(t *testing.T) {
	input := []entity.Evidence{
		{ID: "ev_1", Source: "catalog", Title: "站内目录", URL: "/api/games/apex", Score: 1.0},
		{ID: "ev_2", Source: "web", Title: "SEO 1", URL: "https://www.noping.com/blog/apex", Content: "short", Score: 0.9},
		{ID: "ev_3", Source: "web", Title: "SEO 2", URL: "https://kuku.baidu.com/apex", Content: "short", Score: 0.9},
		{ID: "ev_4", Source: "web", Title: "Zhihu 1", URL: "https://zhuanlan.zhihu.com/p/1", Content: "c1", Score: 0.7},
		{ID: "ev_5", Source: "web", Title: "Zhihu 2", URL: "https://zhuanlan.zhihu.com/p/2", Content: "c2", Score: 0.7},
		{ID: "ev_6", Source: "web", Title: "Zhihu 3", URL: "https://zhuanlan.zhihu.com/p/3", Content: "c3", Score: 0.7},
		{ID: "ev_7", Source: "web", Title: "Wiki", URL: "https://apexlegends.wiki.gg/wiki/Apex_Legends", Content: "wiki content", Score: 0.7},
		{ID: "ev_8", Source: "web", Title: "EA Official", URL: "https://help.ea.com/apex", Content: "official guide", Score: 0.7},
	}

	ranked := RankAndCapWebEvidence(input, 5, 2)

	// Catalog stays first.
	if ranked[0].ID != "ev_1" || ranked[0].Source != "catalog" {
		t.Fatalf("expected catalog evidence first, got %+v", ranked[0])
	}
	// Official > Wiki > Zhihu (capped at 2); SEO farms dropped.
	if len(ranked) != 5 { // 1 catalog + 4 web (EA, Wiki, Zhihu1, Zhihu2)
		t.Fatalf("len(ranked)=%d, want 5: %+v", len(ranked), ranked)
	}
	if ranked[1].ID != "ev_8" {
		t.Fatalf("expected EA official first among web, got %+v", ranked[1])
	}
	if ranked[2].ID != "ev_7" {
		t.Fatalf("expected Wiki second among web, got %+v", ranked[2])
	}
	for _, ev := range ranked {
		if ev.ID == "ev_2" || ev.ID == "ev_3" {
			t.Fatalf("low-quality SEO item %s should have been filtered out", ev.ID)
		}
		if ev.ID == "ev_6" {
			t.Fatalf("third item from same domain (%s) should have been capped", ev.ID)
		}
	}
}

type stubFastFetcher struct {
	mu    sync.Mutex
	pages map[string]WebPageDocument
	errs  map[string]error
	calls []string
}

func (s *stubFastFetcher) FetchPage(_ context.Context, targetURL string) (WebPageDocument, error) {
	s.mu.Lock()
	s.calls = append(s.calls, targetURL)
	s.mu.Unlock()
	if err, ok := s.errs[targetURL]; ok {
		return WebPageDocument{}, err
	}
	if doc, ok := s.pages[targetURL]; ok {
		return doc, nil
	}
	return WebPageDocument{}, errors.New("not found")
}

func TestEnrichTopWebEvidence(t *testing.T) {
	fetcher := &stubFastFetcher{
		pages: map[string]WebPageDocument{
			"https://help.ea.com/apex": {
				URL:      "https://help.ea.com/apex",
				Title:    "EA Official Apex Guide",
				Markdown: "## Core Modes\nBattle Royale, Mixtape (Team Deathmatch, Control, Gun Run), and Firing Range.",
			},
		},
		errs: map[string]error{
			"https://apexlegends.wiki.gg/wiki/Modes": errors.New("timeout"),
		},
	}
	a := &UnifiedAssistant{fastFetcher: fetcher}
	var events []legacy.ProgressEvent
	in := []entity.Evidence{
		{ID: "ev_1", Source: "web", Title: "EA", URL: "https://help.ea.com/apex", Content: "short snippet", Score: 0.7},
		{ID: "ev_2", Source: "web", Title: "Wiki", URL: "https://apexlegends.wiki.gg/wiki/Modes", Content: "wiki snippet", Score: 0.6},
		{ID: "ev_3", Source: "web", Title: "IGN", URL: "https://www.ign.com/wikis/apex-legends", Content: "ign snippet", Score: 0.5},
	}

	out := a.enrichTopWebEvidence(context.Background(), in, false, false, func(ev legacy.ProgressEvent) {
		events = append(events, ev)
	})

	if len(fetcher.calls) != 2 {
		t.Fatalf("expected exactly 2 fast fetch calls, got %d (%v)", len(fetcher.calls), fetcher.calls)
	}
	if !strings.Contains(out[0].Content, "Mixtape") {
		t.Fatalf("expected EA evidence to be enriched, got %q", out[0].Content)
	}
	if out[1].Content != "wiki snippet" {
		t.Fatalf("expected failed fetch to keep snippet, got %q", out[1].Content)
	}
	if out[2].Content != "ign snippet" {
		t.Fatalf("expected 3rd item to stay untouched, got %q", out[2].Content)
	}
	if len(events) < 2 || events[len(events)-1].Status != "done" || events[len(events)-1].Count != 1 {
		t.Fatalf("unexpected progress events: %+v", events)
	}
}

func TestIsNonPreferredLocaleURL(t *testing.T) {
	cases := []struct {
		url  string
		want bool
	}{
		{"https://www.ea.com/pl/games/apex-legends/news/amped", true},
		{"https://www.ea.com/PL/games/apex-legends/news/amped", true},
		{"https://www.ea.com/pt_br/games/apex-legends", true},
		{"https://www.ea.com/de-de/games/apex-legends", true},
		{"https://www.ea.com/play/apex-legends", false},
		{"https://www.ea.com/platform/apex-legends", false},
		{"https://www.ea.com/en-us/games/apex-legends", false},
		{"https://www.ea.com/zh-cn/games/apex-legends", false},
		{"https://www.ea.com/games/pl/apex-legends", false},
		{"https://store.steampowered.com/app/1172470/Apex_Legends/", false},
	}
	for _, tc := range cases {
		if got := isNonPreferredLocaleURL(tc.url); got != tc.want {
			t.Fatalf("isNonPreferredLocaleURL(%q)=%v, want %v", tc.url, got, tc.want)
		}
	}
}

func TestRankAndCapWebEvidenceWithFreshness(t *testing.T) {
	fixedNow := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)

	t.Run("preferRecent ranks fresh EN/ZH above stale and /pl/, drops >365d stale once >=2 fresh exist, protects /play/ /en-us/ /zh-cn/", func(t *testing.T) {
		input := []entity.Evidence{
			{ID: "ev_pl_old", Source: "web", Title: "EA PL S27", URL: "https://www.ea.com/pl/games/apex/news/s27", PublishedAt: "2025-11-10", Content: "old polish", Score: 0.9},
			{ID: "ev_s17", Source: "web", Title: "DotEsports S17", URL: "https://dotesports.com/apex/s17", PublishedAt: "2023-05-10", Content: "2023 stale", Score: 0.85},
			{ID: "ev_fresh_ign", Source: "web", Title: "IGN S31", URL: "https://www.ign.com/articles/apex-s31", PublishedAt: "2026-11-20T10:00:00Z", Content: "fresh rfc3339", Score: 0.85},
			{ID: "ev_fresh_ea_en", Source: "web", Title: "EA EN-US S31", URL: "https://www.ea.com/en-us/games/apex/news/s31", PublishedAt: "Tue, 01 Dec 2026 12:00:00 GMT", Content: "fresh rfc1123", Score: 0.80},
			{ID: "ev_fresh_zh", Source: "web", Title: "EA ZH-CN", URL: "https://help.ea.com/zh-cn/apex/latest", PublishedAt: "2026-12-24", Content: "tz skew fresh", Score: 0.78},
			{ID: "ev_play_path", Source: "web", Title: "EA Play Path", URL: "https://www.ea.com/play/apex-updates", PublishedAt: "", Content: "no date", Score: 0.75},
		}

		ranked := RankAndCapWebEvidenceWithFreshness(input, 6, 3, true, fixedNow)
		if len(ranked) < 4 {
			t.Fatalf("unexpected ranked length: %+v", ranked)
		}
		// Top 3 must be the 3 fresh preferred-locale items (EA EN-US, EA ZH-CN, IGN S31).
		top3 := map[string]bool{ranked[0].ID: true, ranked[1].ID: true, ranked[2].ID: true}
		if !top3["ev_fresh_ea_en"] || !top3["ev_fresh_ign"] || !top3["ev_fresh_zh"] {
			t.Fatalf("expected 3 fresh EN/ZH items in top 3, got %+v", ranked[:3])
		}
		// >365d stale items (2023-05-10 and 2025-11-10 > 365d before 2026-12-23) must be dropped once >=2 fresh preferred-locale non-SEO sources exist.
		for _, ev := range ranked {
			if ev.ID == "ev_s17" || ev.ID == "ev_pl_old" {
				t.Fatalf("stale item %s should have been dropped when >=2 fresh preferred sources exist: %+v", ev.ID, ranked)
			}
			if ev.Score < 0 || ev.Score > 1 {
				t.Fatalf("ev.Score out of [0,1]: %+v", ev)
			}
		}
	})

	t.Run("missing, malformed, and far-future PublishedAt are neutral and rank above >365d stale items", func(t *testing.T) {
		input := []entity.Evidence{
			{ID: "ev_stale", Source: "web", Title: "2023", URL: "https://www.ign.com/s17", PublishedAt: "2023-05-10", Content: "old", Score: 0.8},
			{ID: "ev_missing", Source: "web", Title: "NoDate", URL: "https://www.pcgamer.com/apex", PublishedAt: "", Content: "undated", Score: 0.8},
			{ID: "ev_malformed", Source: "web", Title: "BadDate", URL: "https://www.gamespot.com/apex", PublishedAt: "not-a-date", Content: "bad", Score: 0.8},
			{ID: "ev_future", Source: "web", Title: "Future", URL: "https://www.eurogamer.net/apex", PublishedAt: "2027-06-01", Content: "bogus future", Score: 0.8},
		}
		ranked := RankAndCapWebEvidenceWithFreshness(input, 6, 2, true, fixedNow)
		if len(ranked) != 4 {
			t.Fatalf("expected all 4 kept when <2 fresh items, got %+v", ranked)
		}
		if ranked[3].ID != "ev_stale" {
			t.Fatalf("expected >365d stale item ranked last below neutral missing/malformed/far-future items, got %+v", ranked)
		}
	})

	t.Run("preferRecent=false keeps existing tier-first authority ordering", func(t *testing.T) {
		input := []entity.Evidence{
			{ID: "ev_fresh_ign", Source: "web", Title: "IGN Fresh", URL: "https://www.ign.com/s31", PublishedAt: "2026-12-10", Content: "fresh", Score: 0.9},
			{ID: "ev_ea_old", Source: "web", Title: "EA Old", URL: "https://www.ea.com/pl/s27", PublishedAt: "2025-11-10", Content: "old", Score: 0.7},
		}
		ranked := RankAndCapWebEvidenceWithFreshness(input, 6, 2, false, fixedNow)
		if ranked[0].ID != "ev_ea_old" {
			t.Fatalf("stable mode should preserve tier-first ordering (EA Official before IGN), got %+v", ranked)
		}
	})
}

type stubBatchFetcher struct {
	mu         sync.Mutex
	pages      map[string]WebPageDocument
	batchCalls [][]string
	err        error
}

func (s *stubBatchFetcher) FetchPage(_ context.Context, targetURL string) (WebPageDocument, error) {
	if s.err != nil {
		return WebPageDocument{}, s.err
	}
	if doc, ok := s.pages[targetURL]; ok {
		return doc, nil
	}
	return WebPageDocument{}, errors.New("not found")
}

func (s *stubBatchFetcher) FetchPages(_ context.Context, targetURLs []string) (map[string]WebPageDocument, error) {
	s.mu.Lock()
	s.batchCalls = append(s.batchCalls, append([]string(nil), targetURLs...))
	s.mu.Unlock()
	if s.err != nil {
		return nil, s.err
	}
	out := make(map[string]WebPageDocument, len(targetURLs))
	for _, u := range targetURLs {
		if doc, ok := s.pages[u]; ok {
			out[u] = doc
		}
	}
	return out, nil
}

func TestEnrichTopWebEvidenceSchemeA(t *testing.T) {
	t.Run("raw_content >= 600 runes skips secondary fetch completely", func(t *testing.T) {
		naive := &stubFastFetcher{}
		batch := &stubBatchFetcher{}
		a := &UnifiedAssistant{fastFetcher: naive, fallbackFetcher: batch}
		var events []legacy.ProgressEvent
		longBody := strings.Repeat("Official Apex Legends Season 31 patch notes body content. ", 15)
		in := []entity.Evidence{
			{ID: "ev_1", Source: "web", URL: "https://www.ea.com/en-us/games/apex/s31", Content: longBody},
		}
		out := a.enrichTopWebEvidence(context.Background(), in, true, false, func(ev legacy.ProgressEvent) {
			events = append(events, ev)
		})
		if len(naive.calls) != 0 || len(batch.batchCalls) != 0 || len(events) != 0 || out[0].Content != longBody {
			t.Fatalf("expected zero secondary fetch calls and zero read_page events: naive=%v batch=%v events=%+v", naive.calls, batch.batchCalls, events)
		}
	})

	t.Run("Scheme A active (!webDegraded) covers BOTH stable and recent, skips naive, filters steamdb.info and /pl/ before 2-URL cap, and runs single batch extract", func(t *testing.T) {
		for _, preferRecent := range []bool{false, true} {
			naive := &stubFastFetcher{}
			batch := &stubBatchFetcher{
				pages: map[string]WebPageDocument{
					"https://www.ea.com/en-us/games/apex/s31": {
						URL:      "https://www.ea.com/en-us/games/apex/s31",
						Title:    "EA S31 Patch Notes",
						Markdown: "## Season 31\nOfficial patch notes via batch Tavily Extract.",
					},
					"https://www.ign.com/articles/apex-s31": {
						URL:      "https://www.ign.com/articles/apex-s31",
						Title:    "IGN S31 Breakdown",
						Markdown: "## IGN Breakdown\nSeason 31 ranked and legend changes.",
					},
				},
			}
			a := &UnifiedAssistant{fastFetcher: naive, fallbackFetcher: batch}
			var events []legacy.ProgressEvent
			in := []entity.Evidence{
				{ID: "ev_steamdb", Source: "web", URL: "https://steamdb.info/app/1172470/patchnotes/", Content: "steamdb snippet"},
				{ID: "ev_pl", Source: "web", URL: "https://www.ea.com/pl/games/apex/s31", Content: "pl snippet"},
				{ID: "ev_ea", Source: "web", URL: "https://www.ea.com/en-us/games/apex/s31", Content: "ea snippet"},
				{ID: "ev_ign", Source: "web", URL: "https://www.ign.com/articles/apex-s31", Content: "ign snippet"},
				{ID: "ev_extra", Source: "web", URL: "https://www.pcgamer.com/apex-s31", Content: "extra snippet"},
			}
			out := a.enrichTopWebEvidence(context.Background(), in, preferRecent, false, func(ev legacy.ProgressEvent) {
				events = append(events, ev)
			})
			if len(naive.calls) != 0 {
				t.Fatalf("preferRecent=%v: Scheme A must make 0 naive calls when Tavily is active, got %v", preferRecent, naive.calls)
			}
			if len(batch.batchCalls) != 1 || len(batch.batchCalls[0]) != 2 ||
				batch.batchCalls[0][0] != "https://www.ea.com/en-us/games/apex/s31" ||
				batch.batchCalls[0][1] != "https://www.ign.com/articles/apex-s31" {
				t.Fatalf("preferRecent=%v: expected single 2-URL batch skipping steamdb.info and /pl/, got %v", preferRecent, batch.batchCalls)
			}
			if out[0].Content != "steamdb snippet" || !strings.Contains(out[2].Content, "Season 31") || !strings.Contains(out[3].Content, "IGN Breakdown") {
				t.Fatalf("preferRecent=%v: unexpected enriched output: %+v", preferRecent, out)
			}
			if len(events) < 2 || events[len(events)-1].Status != "done" || events[len(events)-1].Count != 2 {
				t.Fatalf("preferRecent=%v: expected final progress done with count=2, got %+v", preferRecent, events)
			}
		}
	})

	t.Run("SearXNG webDegraded=true falls back to fastNaiveChain with 0 Tavily calls; fastFetcher==nil emits no phantom degraded event", func(t *testing.T) {
		naiveHit := &stubFastFetcher{
			pages: map[string]WebPageDocument{
				"https://www.ea.com/en-us/games/apex/s31": {Markdown: "Naive fallback body"},
			},
		}
		batch := &stubBatchFetcher{}
		a := &UnifiedAssistant{fastFetcher: naiveHit, fallbackFetcher: batch}
		in := []entity.Evidence{
			{ID: "ev_1", Source: "web", URL: "https://www.ea.com/en-us/games/apex/s31", Content: "short"},
		}
		out := a.enrichTopWebEvidence(context.Background(), in, true, true, nil)
		if len(batch.batchCalls) != 0 || len(naiveHit.calls) != 1 || !strings.Contains(out[0].Content, "Naive fallback body") {
			t.Fatalf("expected webDegraded=true to fall back to fastNaiveChain: naive=%v batch=%v out=%+v", naiveHit.calls, batch.batchCalls, out)
		}

		// fastFetcher==nil + webDegraded=true must return immediately without emitting phantom degraded read_page progress
		aNoFast := &UnifiedAssistant{fastFetcher: nil, fallbackFetcher: batch}
		var events []legacy.ProgressEvent
		_ = aNoFast.enrichTopWebEvidence(context.Background(), in, true, true, func(ev legacy.ProgressEvent) {
			events = append(events, ev)
		})
		if len(events) != 0 || len(batch.batchCalls) != 0 {
			t.Fatalf("expected 0 events and 0 batch calls when webDegraded=true and fastFetcher==nil: events=%+v batch=%v", events, batch.batchCalls)
		}
	})

	t.Run("Scheme A batch failure keeps snippet and emits degraded progress", func(t *testing.T) {
		fbFail := &stubBatchFetcher{err: errors.New("empty shell")}
		a := &UnifiedAssistant{fastFetcher: &stubFastFetcher{}, fallbackFetcher: fbFail}
		var events []legacy.ProgressEvent
		in := []entity.Evidence{
			{ID: "ev_1", Source: "web", URL: "https://www.ea.com/en-us/s31", Content: "snippet"},
		}
		out := a.enrichTopWebEvidence(context.Background(), in, true, false, func(ev legacy.ProgressEvent) {
			events = append(events, ev)
		})
		if len(fbFail.batchCalls) != 1 || out[0].Content != "snippet" {
			t.Fatalf("batchCalls=%v out=%+v", fbFail.batchCalls, out)
		}
		if len(events) < 2 || events[len(events)-1].Status != "degraded" || events[len(events)-1].Title != "高权威网页正文受限，已保留搜索摘要" {
			t.Fatalf("unexpected progress events: %+v", events)
		}
	})
}

type stubSourceWebRetriever struct {
	source string
}

func (s stubSourceWebRetriever) SearchWeb(_ context.Context, _ string) ([]legacy.Evidence, error) {
	return []legacy.Evidence{{Source: s.source, Title: "Result", Content: "snippet", URL: "https://www.ea.com/news", Score: 0.8}}, nil
}

func TestParallelRetrieverWebDegradedAndMergePropagation(t *testing.T) {
	for _, tc := range []struct {
		src          string
		wantDegraded bool
	}{
		{"tavily", false},
		{"web", false},
		{"", false},
		{"bing", true},
		{"searxng", true},
	} {
		pr := NewParallelRetriever(nil, nil, nil, stubSourceWebRetriever{source: tc.src}, ParallelRetrievalConfig{WebEnabled: true})
		out, err := pr.Execute(context.Background(), []entity.QueryUnit{
			{ID: "q1", Text: "apex", Sources: []entity.QuerySource{entity.SourceWeb}, Freshness: "recent"},
		}, entity.EffectiveConstraints{}, 1, nil, nil)
		if err != nil {
			t.Fatalf("src=%q err=%v", tc.src, err)
		}
		if out.WebDegraded != tc.wantDegraded {
			t.Fatalf("src=%q WebDegraded=%v, want %v", tc.src, out.WebDegraded, tc.wantDegraded)
		}
		if len(out.Evidence) != 1 || out.Evidence[0].Source != "web" {
			t.Fatalf("src=%q must preserve entity.Evidence.Source==\"web\", got %+v", tc.src, out.Evidence)
		}
	}

	merged := mergeRetrievalOutcomes(
		RetrievalOutcome{WebDegraded: false},
		RetrievalOutcome{WebDegraded: true},
		nil,
	)
	if !merged.WebDegraded {
		t.Fatal("mergeRetrievalOutcomes must propagate retry.WebDegraded=true")
	}
}

type captureFreshnessWebRetriever struct {
	mu          sync.Mutex
	freshnesses []string
}

func (r *captureFreshnessWebRetriever) SearchWeb(_ context.Context, _ string) ([]legacy.Evidence, error) {
	return r.SearchWebWithOptions(context.Background(), "", "")
}

func (r *captureFreshnessWebRetriever) SearchWebWithOptions(_ context.Context, _ string, freshness string) ([]legacy.Evidence, error) {
	r.mu.Lock()
	r.freshnesses = append(r.freshnesses, freshness)
	r.mu.Unlock()
	return []legacy.Evidence{{Source: "web", Title: "Web Result", Content: "content", URL: "https://example.com/1", PublishedAt: "2026-12-01", Score: 0.8}}, nil
}

type stubEmptyCatalog struct{}

func (stubEmptyCatalog) SearchDetailed(_ context.Context, _ catalog.DetailedSearchInput) (catalog.DetailedSearchResult, error) {
	return catalog.DetailedSearchResult{}, nil
}
func (stubEmptyCatalog) Get(_ context.Context, _, _, _ string, _ int64) (catalogentity.Game, error) {
	return catalogentity.Game{}, errors.New("not found")
}

type stubEmptyProfileStore struct{}

func (stubEmptyProfileStore) LoadAssistantProfile(_ context.Context, _ int64) (entity.Profile, bool, error) {
	return entity.Profile{}, false, nil
}
func (stubEmptyProfileStore) ReplaceAssistantProfile(_ context.Context, _ int64, p entity.Profile) (entity.Profile, error) {
	return p, nil
}
func (stubEmptyProfileStore) ClearAssistantProfile(_ context.Context, _ int64) error {
	return nil
}

type stubStaticTriage struct{ decision entity.TriageDecision }

func (s stubStaticTriage) Triage(_ context.Context, _, _ string, _ entity.WorkingState, _ map[entity.QuerySource]bool, _ map[entity.LightRAGMode]bool, _ bool, _ *Budget) (entity.TriageDecision, string, error) {
	return s.decision, "", nil
}

type stubOKAnswerer struct{}

func (stubOKAnswerer) GenerateAnswer(_ context.Context, req legacy.AnswerRequest) (legacy.Answer, error) {
	return legacy.Answer{Text: "ok", Route: string(req.Route)}, nil
}
func (stubOKAnswerer) StreamAnswer(_ context.Context, _ legacy.AnswerRequest) (legacy.AnswerStream, error) {
	return nil, errors.New("unused")
}

func TestWebFallbackFreshnessInheritance(t *testing.T) {
	limit := entity.BudgetLimit{ModelCalls: 12, ToolCalls: 12, Delegations: 3, TimeoutMilliseconds: 45_000}
	skills, err := skill.Load(limit)
	if err != nil {
		t.Fatalf("load skills: %v", err)
	}
	for _, tc := range []struct {
		name          string
		unitFreshness string
		wantFallback  string
	}{
		{"stable query inherits stable on local miss", "stable", "stable"},
		{"recent query inherits recent on local miss", "recent", "recent"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			web := &captureFreshnessWebRetriever{}
			pr := NewParallelRetriever(stubEmptyCatalog{}, nil, nil, web, ParallelRetrievalConfig{WebEnabled: true})
			asst, err := NewUnifiedAssistant(
				stubStaticTriage{decision: entity.TriageDecision{
					SchemaVersion: 2,
					Tier:          entity.TierResearch,
					Intent:        "game_guide",
					SkillID:       "research_guide",
					SkillVersion:  "1.0.0",
					ResponseMode:  "guide",
					ResolvedQuery: "test game",
					Units: []entity.QueryUnit{
						{ID: "q1", Text: "test game", Sources: []entity.QuerySource{entity.SourceCatalog}, Freshness: tc.unitFreshness},
					},
				}},
				pr,
				stubEmptyCatalog{},
				stubOKAnswerer{},
				skills,
				stubEmptyProfileStore{},
				UnifiedConfig{Limit: limit, WebEnabled: true},
			)
			if err != nil {
				t.Fatalf("NewUnifiedAssistant: %v", err)
			}
			if _, err := asst.Generate(context.Background(), legacy.AssistantInput{Message: "test game"}); err != nil {
				t.Fatalf("Generate: %v", err)
			}
			if len(web.freshnesses) != 1 || web.freshnesses[0] != tc.wantFallback {
				t.Fatalf("fallback freshness=%v, want [%s]", web.freshnesses, tc.wantFallback)
			}
		})
	}
}
