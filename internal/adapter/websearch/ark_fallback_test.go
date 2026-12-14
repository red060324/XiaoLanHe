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

func TestArkSearchAndFallback(t *testing.T) {
	t.Run("ark grounds items strictly to url_citation annotations and extracts rich summaries", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/responses" {
				t.Fatalf("path=%s, want /responses", r.URL.Path)
			}
			if got := r.Header.Get("Authorization"); got != "Bearer test-ark-key" {
				t.Fatalf("auth=%q", got)
			}
			var reqBody map[string]any
			if err := json.NewDecoder(r.Body).Decode(&reqBody); err != nil {
				t.Fatalf("decode req: %v", err)
			}
			if reqBody["model"] != "doubao-seed-2-1-lite-260915" {
				t.Fatalf("model=%v", reqBody["model"])
			}

			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"output": [
					{
						"type": "message",
						"content": [
							{
								"type": "output_text",
								"text": "{\"results\":[{\"title\":\"黑神话悟空 2026 更新补丁说明\",\"url\":\"https://www.gamersky.com/news/202609/wukong.shtml\",\"summary\":\"黑神话悟空最新补丁新增连战挑战模式与帧生成优化，Steam 国区标准版维持 268 元。\",\"publishedAt\":\"2026-09-12\"},{\"title\":\"幻觉捏造链接\",\"url\":\"https://hallucinated.invalid/fake\",\"summary\":\"未出现在引用里的捏造结果\"}]}",
								"annotations": [
									{
										"type": "url_citation",
										"title": "黑神话悟空更新说明 - 游民星空",
										"url": "https://www.gamersky.com/news/202609/wukong.shtml"
									},
									{
										"type": "url_citation",
										"title": "Steam 官方公告",
										"url": "https://store.steampowered.com/news/app/2358720"
									}
								]
							}
						]
					}
				]
			}`))
		}))
		defer server.Close()

		client := NewArkSearch(ArkConfig{
			Enabled:    true,
			BaseURL:    server.URL,
			APIKey:     "test-ark-key",
			Model:      "doubao-seed-2-1-lite-260915",
			Timeout:    2 * time.Second,
			MaxResults: 5,
		})

		res, err := client.SearchWithLimit(context.Background(), "黑神话悟空 最新补丁", 5)
		if err != nil {
			t.Fatalf("SearchWithLimit err=%v", err)
		}
		if !res.Enabled || res.Provider != "ark" {
			t.Fatalf("unexpected metadata: %#v", res)
		}
		// Unannotated hallucinated URL must be filtered out; both grounded URLs remain.
		if len(res.Items) != 2 {
			t.Fatalf("len(items)=%d, want 2: %#v", len(res.Items), res.Items)
		}
		if res.Items[0].SiteName != "gamersky.com" || !strings.Contains(res.Items[0].Summary, "连战挑战模式") {
			t.Fatalf("first item=%#v", res.Items[0])
		}
		if res.Items[0].EffectiveExcerpt() != res.Items[0].Summary {
			t.Fatalf("EffectiveExcerpt=%q, want summary", res.Items[0].EffectiveExcerpt())
		}
		if res.Items[1].URL != "https://store.steampowered.com/news/app/2358720" || res.Items[1].SiteName != "store.steampowered.com" {
			t.Fatalf("second item=%#v", res.Items[1])
		}
	})

	t.Run("ark api error surfaces clearly", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":{"code":"QuotaExceeded","message":"tool quota exhausted"}}`))
		}))
		defer server.Close()

		client := NewArkSearch(ArkConfig{
			Enabled: true,
			BaseURL: server.URL,
			APIKey:  "test-ark-key",
			Timeout: time.Second,
		})
		_, err := client.Search(context.Background(), "elden ring")
		if err == nil || !strings.Contains(err.Error(), "QuotaExceeded") {
			t.Fatalf("err=%v, want QuotaExceeded", err)
		}
	})

	t.Run("auto fallback degrades gracefully from ark failure to searxng", func(t *testing.T) {
		arkSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusServiceUnavailable)
		}))
		defer arkSrv.Close()

		searxSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"results":[
				{"title":"Result 1","url":"https://igm.gg/1","content":"snippet 1","engine":"bing"},
				{"title":"Result 2","url":"https://igm.gg/2","content":"snippet 2","engine":"bing"},
				{"title":"Result 3","url":"https://igm.gg/3","content":"snippet 3","engine":"bing"}
			]}`))
		}))
		defer searxSrv.Close()

		primary := NewArkSearch(ArkConfig{Enabled: true, BaseURL: arkSrv.URL, APIKey: "k", Timeout: time.Second})
		secondary := NewSearXNGWithLimit(true, searxSrv.URL, time.Second, 5)
		fb := NewFallbackSearch(true, "auto", primary, secondary)

		res, err := fb.SearchWithLimit(context.Background(), "elden ring dlc", 2)
		if err != nil {
			t.Fatalf("fallback search err=%v", err)
		}
		if !res.Degraded || res.Provider != "searxng" || len(res.Items) != 2 {
			t.Fatalf("unexpected fallback result: %#v", res)
		}
	})

	t.Run("explicit ark mode does not silently fall back", func(t *testing.T) {
		arkSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusForbidden)
		}))
		defer arkSrv.Close()

		searxCalled := false
		searxSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			searxCalled = true
			_, _ = w.Write([]byte(`{"results":[{"title":"R","url":"https://a.com","content":"c"}]}`))
		}))
		defer searxSrv.Close()

		primary := NewArkSearch(ArkConfig{Enabled: true, BaseURL: arkSrv.URL, APIKey: "k", Timeout: time.Second})
		secondary := NewSearXNGWithLimit(true, searxSrv.URL, time.Second, 5)
		fb := NewFallbackSearch(true, "ark", primary, secondary)

		if _, err := fb.Search(context.Background(), "query"); err == nil {
			t.Fatal("expected explicit ark failure")
		}
		if searxCalled {
			t.Fatal("searxng should not be called when mode=ark")
		}
	})

	t.Run("auto fallback gets independent timeout window even after primary exhausts parent deadline", func(t *testing.T) {
		arkSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-time.After(200 * time.Millisecond):
				w.WriteHeader(http.StatusGatewayTimeout)
			case <-r.Context().Done():
			}
		}))
		defer arkSrv.Close()

		searxSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			time.Sleep(80 * time.Millisecond)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"results":[{"title":"Fallback Hit","url":"https://igm.gg/fb","content":"fresh fallback snippet","engine":"bing"}]}`))
		}))
		defer searxSrv.Close()

		primary := NewArkSearch(ArkConfig{Enabled: true, BaseURL: arkSrv.URL, APIKey: "k", Timeout: time.Second})
		secondary := NewSearXNGWithLimit(true, searxSrv.URL, time.Second, 5)
		fb := NewFallbackSearch(true, "auto", primary, secondary)
		fb.fallbackTimeout = 500 * time.Millisecond

		// Parent context expires in 60ms while primary is still running; fallback must still get its own 500ms budget.
		parentCtx, cancel := context.WithTimeout(context.Background(), 60*time.Millisecond)
		defer cancel()

		res, err := fb.SearchWithLimit(parentCtx, "apex pubg", 2)
		if err != nil {
			t.Fatalf("expected fallback to succeed with independent timeout, got err=%v", err)
		}
		if !res.Degraded || res.Provider != "searxng" || len(res.Items) != 1 {
			t.Fatalf("unexpected fallback result: %#v", res)
		}
	})

	t.Run("auto fallback does not run when parent context is explicitly canceled", func(t *testing.T) {
		parentCtx, cancel := context.WithCancel(context.Background())

		arkSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			cancel()
			w.WriteHeader(http.StatusServiceUnavailable)
		}))
		defer arkSrv.Close()

		searxCalled := false
		searxSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			searxCalled = true
			_, _ = w.Write([]byte(`{"results":[{"title":"R","url":"https://a.com","content":"c"}]}`))
		}))
		defer searxSrv.Close()

		primary := NewArkSearch(ArkConfig{Enabled: true, BaseURL: arkSrv.URL, APIKey: "k", Timeout: time.Second})
		secondary := NewSearXNGWithLimit(true, searxSrv.URL, time.Second, 5)
		fb := NewFallbackSearch(true, "auto", primary, secondary)

		if _, err := fb.SearchWithLimit(parentCtx, "apex pubg", 2); err == nil {
			t.Fatal("expected error on canceled context")
		}
		if searxCalled {
			t.Fatal("searxng must not be called after explicit context cancellation")
		}
	})
}
