package websearch

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestTavilySearchAndFallback(t *testing.T) {
	t.Run("parses tavily search results with auth header and deduplicates URLs", func(t *testing.T) {
		var gotAuth string
		var gotBody map[string]any
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost || r.URL.Path != "/search" {
				t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
			}
			gotAuth = r.Header.Get("Authorization")
			if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
				t.Fatalf("decode body: %v", err)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"query": "Apex Legends 最新赛季",
				"results": [
					{"title": "EA Help Seasons", "url": "https://help.ea.com/zh/articles/apex-legends/seasons-and-updates", "content": "## 诸神烙印\n寻血猎犬重做与罗芭更新。", "score": 0.85, "published_date": "2026-08-04"},
					{"title": "Duplicate", "url": "https://help.ea.com/zh/articles/apex-legends/seasons-and-updates", "content": "dup", "score": 0.50},
					{"title": "Invalid", "url": "javascript:alert(1)", "content": "bad", "score": 0.10},
					{"title": "", "url": "https://www.dotesports.com/apex-legends/news/seasons", "content": "| Season | Name |\n| 30 | Marked |", "score": 0.80}
				]
			}`))
		}))
		defer srv.Close()

		client := NewTavilySearch(TavilyConfig{
			Enabled:     true,
			BaseURL:     srv.URL,
			APIKey:      "tvly-secret-test",
			SearchDepth: "basic",
			Timeout:     2 * time.Second,
			MaxResults:  5,
		})
		res, err := client.SearchWithLimit(context.Background(), "Apex Legends 最新赛季", 5)
		if err != nil {
			t.Fatalf("SearchWithLimit err=%v", err)
		}
		if gotAuth != "Bearer tvly-secret-test" {
			t.Fatalf("auth=%q", gotAuth)
		}
		if gotBody["search_depth"] != "basic" || gotBody["max_results"] != float64(5) {
			t.Fatalf("body=%+v", gotBody)
		}
		if res.Provider != "tavily" || len(res.Items) != 2 {
			t.Fatalf("res=%+v", res)
		}
		if res.Items[0].SiteName != "help.ea.com" || res.Items[0].PublishedAt != "2026-08-04" {
			t.Fatalf("item0=%+v", res.Items[0])
		}
		if res.Items[1].Title != "dotesports.com" || !strings.Contains(res.Items[1].Snippet, "| 30 | Marked |") {
			t.Fatalf("item1=%+v", res.Items[1])
		}
	})

	t.Run("falls back to searxng when tavily fails in auto mode", func(t *testing.T) {
		tavilySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusTooManyRequests)
		}))
		defer tavilySrv.Close()

		searxSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"results":[{"title":"SearXNG Result","url":"https://example.com/guide","content":"fallback snippet","engine":"bing"}]}`))
		}))
		defer searxSrv.Close()

		primary := NewTavilySearch(TavilyConfig{Enabled: true, BaseURL: tavilySrv.URL, APIKey: "tvly-k", Timeout: time.Second})
		fallback := NewSearXNGWithLimit(true, searxSrv.URL, time.Second, 5)
		chain := NewFallbackSearch(true, "auto", primary, fallback)

		res, err := chain.SearchWithLimit(context.Background(), "黑神话悟空 紫云山", 5)
		if err != nil {
			t.Fatalf("fallback search err=%v", err)
		}
		if !res.Degraded || res.Provider != "searxng" || len(res.Items) != 1 {
			t.Fatalf("res=%+v", res)
		}
	})

	t.Run("does not fall back when mode is explicit tavily", func(t *testing.T) {
		tavilySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		}))
		defer tavilySrv.Close()

		searxSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			t.Fatal("searxng should not be called in explicit tavily mode")
		}))
		defer searxSrv.Close()

		primary := NewTavilySearch(TavilyConfig{Enabled: true, BaseURL: tavilySrv.URL, APIKey: "tvly-k", Timeout: time.Second})
		fallback := NewSearXNGWithLimit(true, searxSrv.URL, time.Second, 5)
		chain := NewFallbackSearch(true, "tavily", primary, fallback)

		if _, err := chain.Search(context.Background(), "test"); err == nil {
			t.Fatal("expected error when tavily fails in explicit tavily mode")
		}
	})
}
