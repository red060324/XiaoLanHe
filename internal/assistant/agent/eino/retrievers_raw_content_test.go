package eino

import (
	"context"
	"strings"
	"testing"
	"unicode/utf8"

	legacy "github.com/red060324/XiaoLanHe/internal/usecase"
)

type stubOptionsSearchClient struct {
	lastOpts legacy.WebSearchOptions
	items    []legacy.WebSearchItem
}

func (s *stubOptionsSearchClient) Search(_ context.Context, query string) (legacy.WebSearchResult, error) {
	return s.SearchWithOptions(context.Background(), query, legacy.WebSearchOptions{})
}

func (s *stubOptionsSearchClient) SearchWithOptions(_ context.Context, query string, opts legacy.WebSearchOptions) (legacy.WebSearchResult, error) {
	s.lastOpts = opts
	return legacy.WebSearchResult{Enabled: true, Provider: "tavily", Query: query, Items: s.items}, nil
}

func TestWebAdapterIncludeRawContentAndT4Isolation(t *testing.T) {
	longRaw := strings.Repeat("EA official patch notes full markdown body text. ", 25)
	client := &stubOptionsSearchClient{
		items: []legacy.WebSearchItem{
			{
				Title:      "EA Official",
				URL:        "https://www.ea.com/en-us/games/apex-legends/news/s31",
				Snippet:    "short snippet",
				RawContent: longRaw,
				Source:     "tavily",
				Score:      0.9,
			},
			{
				Title:      "Fallback Snippet",
				URL:        "https://www.ign.com/articles/apex",
				Snippet:    "ign snippet only",
				RawContent: "",
				Source:     "tavily",
				Score:      0.8,
			},
		},
	}
	adapter := NewWebAdapter(legacy.NewWebSearch(client))

	t2Items, err := adapter.SearchWebWithOptions(context.Background(), "Apex Legends official patch notes", "recent")
	if err != nil {
		t.Fatalf("SearchWebWithOptions err=%v", err)
	}
	if !client.lastOpts.IncludeRawContent || client.lastOpts.Freshness != "recent" {
		t.Fatalf("expected IncludeRawContent=true & Freshness=recent, got %+v", client.lastOpts)
	}
	if len(t2Items) != 2 || utf8.RuneCountInString(t2Items[0].Content) < 600 {
		t.Fatalf("expected T2 item 0 to consume RawContent (>=600 runes), got %+v", t2Items)
	}
	if t2Items[1].Content != "ign snippet only" {
		t.Fatalf("expected T2 item 1 to fall back to Snippet, got %q", t2Items[1].Content)
	}

	t4Items, err := adapter.SearchWebDetailed(context.Background(), "Apex Legends", 8)
	if err != nil {
		t.Fatalf("SearchWebDetailed err=%v", err)
	}
	if client.lastOpts.IncludeRawContent {
		t.Fatalf("T4 SearchWebDetailed must keep IncludeRawContent=false, got %+v", client.lastOpts)
	}
	if len(t4Items) != 2 || t4Items[0].Excerpt != "short snippet" {
		t.Fatalf("expected T4 SearchWebDetailed to keep short EffectiveExcerpt, got %+v", t4Items)
	}
}

func TestTriageInstructionOfficialSourceBilingualStrategy(t *testing.T) {
	for _, want := range []string{"官网优先双语策略", "stable", "recent", "official patch notes", "official guide", "wiki"} {
		if !strings.Contains(triageInstruction, want) {
			t.Fatalf("triageInstruction missing %q", want)
		}
	}
}
