package websearch

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/red060324/XiaoLanHe/internal/platform/telemetry"
	"github.com/red060324/XiaoLanHe/internal/usecase"
	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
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

	t.Run("recent freshness passes time_range=month, widens once to year on <2 hits with dedup, and omits time_range on stable", func(t *testing.T) {
		// 1. >=2 hits on month: exactly 1 request, Limit==0 passes through WebSearch.RunWithOptions
		var monthOnlyCalls atomic.Int32
		srvEnough := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			monthOnlyCalls.Add(1)
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["time_range"] != "month" {
				t.Fatalf("expected time_range=month, got %+v", body)
			}
			_, _ = w.Write([]byte(`{"results":[
				{"title":"A","url":"https://a.example/1","content":"c1","score":0.92,"published_date":"2026-12-10"},
				{"title":"B","url":"https://b.example/2","content":"c2","score":0.81,"published_date":"2026-12-05"}
			]}`))
		}))
		defer srvEnough.Close()

		tavEnough := NewTavilySearch(TavilyConfig{Enabled: true, BaseURL: srvEnough.URL, APIKey: "tvly-k", Timeout: time.Second, MaxResults: 5})
		ws := usecase.NewWebSearch(NewFallbackSearch(true, "auto", tavEnough, nil))
		res, err := ws.RunWithOptions(context.Background(), "Apex Legends 2026", usecase.WebSearchOptions{Limit: 0, Freshness: "recent"})
		if err != nil || monthOnlyCalls.Load() != 1 || len(res.Items) != 2 || res.Items[0].Score != 0.92 {
			t.Fatalf("calls=%d res=%+v err=%v", monthOnlyCalls.Load(), res, err)
		}

		// 2. <2 hits on month: widens once to year, deduplicates URL, caps at limit=2, zero SearXNG failover
		var seenRanges []string
		var searxCalls atomic.Int32
		srvWiden := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			tr, _ := body["time_range"].(string)
			seenRanges = append(seenRanges, tr)
			if tr == "month" {
				_, _ = w.Write([]byte(`{"results":[{"title":"M1","url":"https://a.example/shared","content":"c1","score":0.9,"published_date":"2026-12-01"}]}`))
				return
			}
			_, _ = w.Write([]byte(`{"results":[
				{"title":"M1 dup","url":"https://a.example/shared","content":"dup","score":0.8},
				{"title":"Y2","url":"https://b.example/y2","content":"c2","score":0.7,"published_date":"2026-08-01"},
				{"title":"Y3","url":"https://c.example/y3","content":"c3","score":0.6,"published_date":"2026-07-01"}
			]}`))
		}))
		defer srvWiden.Close()
		srvSearx := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			searxCalls.Add(1)
			_, _ = w.Write([]byte(`{"results":[]}`))
		}))
		defer srvSearx.Close()

		tavWiden := NewTavilySearch(TavilyConfig{Enabled: true, BaseURL: srvWiden.URL, APIKey: "tvly-k", Timeout: time.Second, MaxResults: 5})
		fb := NewFallbackSearch(true, "auto", tavWiden, NewSearXNG(true, srvSearx.URL, time.Second))
		res, err = fb.SearchWithOptions(context.Background(), "Apex Legends 2026", usecase.WebSearchOptions{Limit: 2, Freshness: "recent"})
		if err != nil || res.Degraded || searxCalls.Load() != 0 {
			t.Fatalf("unexpected error/failover: res=%+v err=%v searxCalls=%d", res, err, searxCalls.Load())
		}
		if len(seenRanges) != 2 || seenRanges[0] != "month" || seenRanges[1] != "year" {
			t.Fatalf("seenRanges=%v, want [month year]", seenRanges)
		}
		if len(res.Items) != 2 || res.Items[0].URL != "https://a.example/shared" || res.Items[1].URL != "https://b.example/y2" {
			t.Fatalf("unexpected deduplicated/capped items: %+v", res.Items)
		}

		// 3. Call-2 HTTP 500 degrades gracefully to preserve Call-1 item with zero SearXNG failover
		var call2ErrCount atomic.Int32
		srvCall2Fail := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			call2ErrCount.Add(1)
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["time_range"] == "month" {
				_, _ = w.Write([]byte(`{"results":[{"title":"OnlyOne","url":"https://a.example/only","content":"c1","score":0.9}]}`))
				return
			}
			w.WriteHeader(http.StatusInternalServerError)
		}))
		defer srvCall2Fail.Close()

		tavCall2Fail := NewTavilySearch(TavilyConfig{Enabled: true, BaseURL: srvCall2Fail.URL, APIKey: "tvly-k", Timeout: time.Second, MaxResults: 5})
		fb2 := NewFallbackSearch(true, "auto", tavCall2Fail, NewSearXNG(true, srvSearx.URL, time.Second))
		res, err = fb2.SearchWithOptions(context.Background(), "Apex Legends 2026", usecase.WebSearchOptions{Limit: 5, Freshness: "recent"})
		if err != nil || res.Degraded || searxCalls.Load() != 0 || call2ErrCount.Load() != 2 || len(res.Items) != 1 || res.Items[0].URL != "https://a.example/only" {
			t.Fatalf("expected Call-1 preserved with zero failover: res=%+v err=%v calls=%d searx=%d", res, err, call2ErrCount.Load(), searxCalls.Load())
		}

		// 4. Context cancellation before Call-2 aborts without sending second request
		ctx, cancel := context.WithCancel(context.Background())
		var cancelCalls atomic.Int32
		srvCancel := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			if cancelCalls.Add(1) == 1 {
				cancel()
				_, _ = w.Write([]byte(`{"results":[{"title":"One","url":"https://a.example/1","content":"c1"}]}`))
				return
			}
			t.Fatal("should not issue Call-2 after ctx canceled")
		}))
		defer srvCancel.Close()
		tavCancel := NewTavilySearch(TavilyConfig{Enabled: true, BaseURL: srvCancel.URL, APIKey: "tvly-k", Timeout: time.Second})
		_, err = tavCancel.SearchWithOptions(ctx, "Apex Legends 2026", usecase.WebSearchOptions{Freshness: "recent"})
		if !errors.Is(err, context.Canceled) || cancelCalls.Load() != 1 {
			t.Fatalf("expected context.Canceled without Call-2: err=%v calls=%d", err, cancelCalls.Load())
		}

		// 5. Context canceled DURING Call-2 propagates context.Canceled
		ctx2, cancel2 := context.WithCancel(context.Background())
		srvCancelMid := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["time_range"] == "month" {
				_, _ = w.Write([]byte(`{"results":[{"title":"One","url":"https://a.example/1","content":"c1"}]}`))
				return
			}
			cancel2()
			<-r.Context().Done()
		}))
		defer srvCancelMid.Close()
		tavCancelMid := NewTavilySearch(TavilyConfig{Enabled: true, BaseURL: srvCancelMid.URL, APIKey: "tvly-k", Timeout: 2 * time.Second})
		_, err = tavCancelMid.SearchWithOptions(ctx2, "Apex Legends 2026", usecase.WebSearchOptions{Freshness: "recent"})
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected context.Canceled on Call-2 cancel, got %v", err)
		}

		// 6. Stable query omits time_range completely
		var gotStable map[string]any
		srvStable := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_ = json.NewDecoder(r.Body).Decode(&gotStable)
			_, _ = w.Write([]byte(`{"results":[{"title":"Guide","url":"https://a.example/g","content":"c"}]}`))
		}))
		defer srvStable.Close()
		tavStable := NewTavilySearch(TavilyConfig{Enabled: true, BaseURL: srvStable.URL, APIKey: "tvly-k", Timeout: time.Second})
		if _, err := tavStable.SearchWithOptions(context.Background(), "Elden Ring guide", usecase.WebSearchOptions{Freshness: "stable"}); err != nil {
			t.Fatalf("stable err=%v", err)
		}
		if _, hasTR := gotStable["time_range"]; hasTR {
			t.Fatalf("stable search should omit time_range, got %+v", gotStable)
		}
	})

	t.Run("FallbackSearch records low-cardinality search.freshness span attribute preserved by TraceRingBuffer", func(t *testing.T) {
		ring := telemetry.NewTraceRingBuffer(16)
		tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(telemetry.NewLocalRingSpanProcessor(ring)))
		t.Cleanup(func() { _ = tp.Shutdown(context.Background()) })
		prevTP := otel.GetTracerProvider()
		otel.SetTracerProvider(tp)
		t.Cleanup(func() { otel.SetTracerProvider(prevTP) })

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"results":[{"title":"A","url":"https://a.example/1","content":"c1"},{"title":"B","url":"https://b.example/2","content":"c2"}]}`))
		}))
		defer srv.Close()

		fb := NewFallbackSearch(true, "tavily", NewTavilySearch(TavilyConfig{Enabled: true, BaseURL: srv.URL, APIKey: "tvly-k", Timeout: time.Second}), nil)
		rootCtx, rootSpan := tp.Tracer("test").Start(context.Background(), "POST /api/chat/stream", trace.WithSpanKind(trace.SpanKindServer))
		if _, err := fb.SearchWithOptions(rootCtx, "Apex 2026", usecase.WebSearchOptions{Freshness: "recent"}); err != nil {
			t.Fatalf("SearchWithOptions err=%v", err)
		}
		rootSpan.End()

		snap := ring.List(telemetry.TraceFilter{Limit: 5})
		if len(snap.Items) != 1 {
			t.Fatalf("expected 1 trace in ring, got %d", len(snap.Items))
		}
		detail, ok := ring.Get(snap.Items[0].TraceID)
		if !ok {
			t.Fatal("missing trace detail")
		}
		foundFreshness := false
		for _, sp := range detail.Spans {
			if sp.Name == "assistant.web_search" && sp.Attrs["search.freshness"] == "recent" {
				foundFreshness = true
			}
		}
		if !foundFreshness {
			t.Fatalf("expected search.freshness=recent in TraceRingBuffer spans: %+v", detail.Spans)
		}
	})

	t.Run("IncludeRawContent requests markdown on demand, filters anti-bot shell, caps <=2500 runes, and retries without raw_content on >4MiB overflow", func(t *testing.T) {
		longBody := "# Apex Season 31\n\n" + strings.Repeat("Official patch notes detail ranked updates, legend balance, and weapon tuning across Kings Canyon. ", 50)
		var sawIncludeRaw []any
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			sawIncludeRaw = append(sawIncludeRaw, body["include_raw_content"])
			resp := map[string]any{
				"results": []map[string]any{
					{
						"title":       "EA Official S31",
						"url":         "https://www.ea.com/en-us/games/apex-legends/news/s31",
						"content":     "short snippet 1",
						"raw_content": longBody,
						"score":       0.95,
					},
					{
						"title":       "Cloudflare Shell",
						"url":         "https://steamdb.info/app/1172470/",
						"content":     "steamdb short snippet",
						"raw_content": "Just a moment... Enable JavaScript and cookies to continue " + strings.Repeat("wait ", 60),
						"score":       0.80,
					},
					{
						"title":       "Empty Raw",
						"url":         "https://www.ign.com/articles/apex-s31",
						"content":     "ign short snippet",
						"raw_content": "",
						"score":       0.75,
					},
				},
			}
			_ = json.NewEncoder(w).Encode(resp)
		}))
		defer srv.Close()

		tav := NewTavilySearch(TavilyConfig{Enabled: true, BaseURL: srv.URL, APIKey: "tvly-k", Timeout: 2 * time.Second})
		if tav.maxResults != 8 {
			t.Fatalf("expected default Tavily maxResults=8, got %d", tav.maxResults)
		}
		if sx := NewSearXNG(true, srv.URL, time.Second); sx.maxResults != 8 {
			t.Fatalf("expected default SearXNG maxResults=8, got %d", sx.maxResults)
		}

		// 1. IncludeRawContent=true
		res, err := tav.SearchWithOptions(context.Background(), "Apex Legends official patch notes", usecase.WebSearchOptions{
			IncludeRawContent: true,
		})
		if err != nil {
			t.Fatalf("SearchWithOptions(IncludeRawContent=true) err=%v", err)
		}
		if len(sawIncludeRaw) != 1 || sawIncludeRaw[0] != "markdown" {
			t.Fatalf("expected include_raw_content=markdown, got %#v", sawIncludeRaw)
		}
		if len(res.Items) != 3 {
			t.Fatalf("expected 3 items, got %d", len(res.Items))
		}
		if rc := len([]rune(res.Items[0].RawContent)); rc == 0 || rc > 2500 {
			t.Fatalf("expected RawContent in (0,2500] runes, got %d", rc)
		}
		if res.Items[0].EffectiveExcerpt() != "short snippet 1" {
			t.Fatalf("EffectiveExcerpt must stay isolated from RawContent, got %q", res.Items[0].EffectiveExcerpt())
		}
		if res.Items[1].RawContent != "" {
			t.Fatalf("anti-bot shell RawContent must be discarded, got %q", res.Items[1].RawContent)
		}
		if res.Items[2].RawContent != "" || res.Items[2].EffectiveExcerpt() != "ign short snippet" {
			t.Fatalf("empty RawContent must leave snippet intact: %+v", res.Items[2])
		}

		// 2. IncludeRawContent=false (T4 path) omits include_raw_content and leaves RawContent empty
		resNoRaw, err := tav.SearchWithOptions(context.Background(), "Apex Legends", usecase.WebSearchOptions{
			Limit:             5,
			IncludeRawContent: false,
		})
		if err != nil {
			t.Fatalf("SearchWithOptions(IncludeRawContent=false) err=%v", err)
		}
		if len(sawIncludeRaw) != 2 || sawIncludeRaw[1] != nil {
			t.Fatalf("expected include_raw_content omitted when false, got %#v", sawIncludeRaw)
		}
		if resNoRaw.Items[0].RawContent != "" {
			t.Fatalf("expected empty RawContent when IncludeRawContent=false, got %q", resNoRaw.Items[0].RawContent)
		}

		// 3. >4 MiB overflow with IncludeRawContent=true retries once without include_raw_content (no SearXNG failover)
		var overflowCalls atomic.Int32
		var searxCalls atomic.Int32
		srvOverflow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			overflowCalls.Add(1)
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["include_raw_content"] == "markdown" {
				_, _ = w.Write([]byte(strings.Repeat("x", maxTavilyResponseBytes+64)))
				return
			}
			_, _ = w.Write([]byte(`{"results":[{"title":"Retry OK","url":"https://www.ea.com/news","content":"clean snippet"}]}`))
		}))
		defer srvOverflow.Close()
		srvSearx := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			searxCalls.Add(1)
			_, _ = w.Write([]byte(`{"results":[]}`))
		}))
		defer srvSearx.Close()

		fb := NewFallbackSearch(true, "auto",
			NewTavilySearch(TavilyConfig{Enabled: true, BaseURL: srvOverflow.URL, APIKey: "tvly-k", Timeout: 2 * time.Second}),
			NewSearXNG(true, srvSearx.URL, time.Second),
		)
		retryRes, err := fb.SearchWithOptions(context.Background(), "Apex wiki", usecase.WebSearchOptions{IncludeRawContent: true})
		if err != nil || retryRes.Degraded || overflowCalls.Load() != 2 || searxCalls.Load() != 0 || len(retryRes.Items) != 1 {
			t.Fatalf("expected clean single retry without SearXNG failover: res=%+v err=%v calls=%d searx=%d", retryRes, err, overflowCalls.Load(), searxCalls.Load())
		}
	})
}
