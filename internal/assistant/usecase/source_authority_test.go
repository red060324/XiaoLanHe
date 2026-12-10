package usecase

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/red060324/XiaoLanHe/internal/assistant/entity"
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

	out := a.enrichTopWebEvidence(context.Background(), in, func(ev legacy.ProgressEvent) {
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
