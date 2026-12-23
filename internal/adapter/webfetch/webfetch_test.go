package webfetch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/red060324/XiaoLanHe/internal/platform/telemetry"
	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

type staticResolver struct {
	hosts map[string][]net.IPAddr
}

func (s staticResolver) LookupIPAddr(_ context.Context, host string) ([]net.IPAddr, error) {
	if addrs, ok := s.hosts[strings.ToLower(host)]; ok {
		return addrs, nil
	}
	return nil, &net.DNSError{Err: "no such host", Name: host, IsNotFound: true}
}

func TestSSRFGuardBlocksPrivateAndMetadataTargets(t *testing.T) {
	resolver := staticResolver{
		hosts: map[string][]net.IPAddr{
			"public.gamer.example": {{IP: net.ParseIP("93.184.216.34")}},
			"rebind.evil.example":  {{IP: net.ParseIP("169.254.169.254")}},
			"lan.evil.example":     {{IP: net.ParseIP("192.168.1.10")}},
		},
	}

	blockedCases := []string{
		"",
		"file:///etc/passwd",
		"ftp://public.gamer.example/guide.md",
		"https://user:secret@public.gamer.example/guide",
		"http://localhost/admin",
		"http://host.docker.internal:8080/health",
		"http://metadata.google.internal/computeMetadata/v1/",
		"http://127.0.0.1/internal",
		"http://10.0.0.8/secret",
		"http://172.16.5.4/secret",
		"http://192.168.1.1/router",
		"http://169.254.169.254/latest/meta-data/",
		"http://100.64.0.1/cgnat",
		"http://[::1]/loopback",
		"http://[fe80::1]/linklocal",
		"https://public.gamer.example:8443/non-standard-port",
		"https://rebind.evil.example/metadata",
		"https://lan.evil.example/admin",
	}

	for _, raw := range blockedCases {
		if _, _, err := ValidatePublicURL(context.Background(), raw, resolver, false); !errors.Is(err, ErrBlockedURL) {
			t.Fatalf("url=%q err=%v, want ErrBlockedURL", raw, err)
		}
	}

	parsed, ips, err := ValidatePublicURL(context.Background(), "https://public.gamer.example/walkthrough/chapter-1", resolver, false)
	if err != nil || parsed == nil || len(ips) != 1 {
		t.Fatalf("expected public URL allowed, parsed=%v ips=%v err=%v", parsed, ips, err)
	}
}

func TestSafeHTTPClientBlocksRedirectToMetadataIP(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://169.254.169.254/latest/meta-data/", http.StatusFound)
	}))
	defer server.Close()

	fetcher := NewNaiveFetcher(NaiveConfig{
		Timeout:              2 * time.Second,
		MinValidChars:        50,
		AllowLoopbackForTest: true,
	})
	_, err := fetcher.Fetch(context.Background(), server.URL+"/redirect")
	if err == nil {
		t.Fatal("expected redirect to metadata IP to fail")
	}
}

func TestNaiveAndTavilyChainFetcher(t *testing.T) {
	articleParagraph := strings.Repeat("《艾尔登法环：黄金树幽影》幽影之地全地图碎片收集攻略与Boss机制详解，包含墓地平原、幽影亚坛与劳弗古遗迹路线。", 6)

	t.Run("naive extracts clean readable markdown and table without calling tavily", func(t *testing.T) {
		var tavilyCalls atomic.Int32
		articleSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<!doctype html>
<html>
<head><title>黄金树幽影全收集攻略 - 游民星空</title><script>window.__TRACKER__ = "noise";</script></head>
<body>
<nav>首页 | 商城 | 登录 | 客户端下载</nav>
<article>
<h1>黄金树幽影全地图碎片路线</h1>
<p>` + articleParagraph + `</p>
<table>
  <tr><th>区域</th><th>幽影树碎片数量</th><th>推荐等级</th></tr>
  <tr><td>墓地平原</td><td>5</td><td>150+</td></tr>
  <tr><td>幽影亚坛</td><td>6</td><td>165+</td></tr>
</table>
<ul><li>优先激活十字记号赐福点</li><li>携带圣属性减伤护符</li></ul>
</article>
<footer>版权所有 广告合作</footer>
</body>
</html>`))
		}))
		defer articleSrv.Close()

		tavilySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			tavilyCalls.Add(1)
			w.WriteHeader(http.StatusInternalServerError)
		}))
		defer tavilySrv.Close()

		naive := NewNaiveFetcher(NaiveConfig{Timeout: 2 * time.Second, MinValidChars: 250, AllowLoopbackForTest: true})
		tavily := NewTavilyFetcher(TavilyFetchConfig{BaseURL: tavilySrv.URL, APIKey: "k", Timeout: 2 * time.Second, AllowLoopbackForTest: true})
		chain := NewChainFetcher(ChainConfig{Enabled: true, Impls: []string{"naive", "tavily"}, RawMaxChars: 50000, AllowLoopbackForTest: true}, naive, tavily)

		page, err := chain.Fetch(context.Background(), articleSrv.URL+"/guide")
		if err != nil {
			t.Fatalf("chain.Fetch err=%v", err)
		}
		if page.Provider != "naive" || tavilyCalls.Load() != 0 {
			t.Fatalf("provider=%q tavilyCalls=%d, want naive with 0 tavily calls", page.Provider, tavilyCalls.Load())
		}
		if strings.Contains(page.Markdown, "客户端下载") || strings.Contains(page.Markdown, "__TRACKER__") {
			t.Fatalf("boilerplate leaked into markdown: %s", page.Markdown)
		}
		if !strings.Contains(page.Markdown, "| 区域 | 幽影树碎片数量 | 推荐等级 |") || !strings.Contains(page.Markdown, "# 黄金树幽影全地图碎片路线") {
			t.Fatalf("expected heading and markdown table in: %s", page.Markdown)
		}
	})

	t.Run("js shell on naive triggers tavily second baton and enforces rawMaxChars cap", func(t *testing.T) {
		var tavilyCalls atomic.Int32
		spaSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<html><head><title>Just a moment...</title></head><body>Enable JavaScript and cookies to continue</body></html>`))
		}))
		defer spaSrv.Close()

		longRendered := "# 动态渲染攻略正文\n\n" + strings.Repeat("女武神玛莲妮亚水鸟乱舞第一段近距离绕圈或冰冻壶打断，第二段向前翻滚，第三段向后微调即可无伤处理。\n\n", 40)
		tavilySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			tavilyCalls.Add(1)
			if r.URL.Path != "/extract" {
				t.Fatalf("path=%s", r.URL.Path)
			}
			w.Header().Set("Content-Type", "application/json")
			escaped := strings.ReplaceAll(longRendered, "\n", `\n`)
			_, _ = w.Write([]byte(`{"results":[{"url":"https://example.com/spa-article","raw_content":"` + escaped + `"}]}`))
		}))
		defer tavilySrv.Close()

		naive := NewNaiveFetcher(NaiveConfig{Timeout: 2 * time.Second, MinValidChars: 250, AllowLoopbackForTest: true})
		tavily := NewTavilyFetcher(TavilyFetchConfig{BaseURL: tavilySrv.URL, APIKey: "test-key", Timeout: 2 * time.Second, MinValidChars: 120, AllowLoopbackForTest: true})
		chain := NewChainFetcher(ChainConfig{Enabled: true, Impls: []string{"naive", "tavily"}, RawMaxChars: 600, AllowLoopbackForTest: true}, naive, tavily)

		page, err := chain.Fetch(context.Background(), spaSrv.URL+"/spa-article")
		if err != nil {
			t.Fatalf("chain.Fetch err=%v", err)
		}
		if page.Provider != "tavily" || tavilyCalls.Load() != 1 {
			t.Fatalf("provider=%q tavilyCalls=%d, want tavily with 1 call", page.Provider, tavilyCalls.Load())
		}
		if !page.Truncated || utf8.RuneCountInString(page.Markdown) > 600 {
			t.Fatalf("truncated=%v runes=%d, want <=600", page.Truncated, utf8.RuneCountInString(page.Markdown))
		}
	})

	t.Run("ssrf blocked URL at chain entry never reaches tavily cloud fetcher", func(t *testing.T) {
		var tavilyCalls atomic.Int32
		tavilySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			tavilyCalls.Add(1)
			w.WriteHeader(http.StatusOK)
		}))
		defer tavilySrv.Close()

		naive := NewNaiveFetcher(NaiveConfig{Timeout: time.Second})
		tavily := NewTavilyFetcher(TavilyFetchConfig{BaseURL: tavilySrv.URL, APIKey: "test-key", Timeout: time.Second})
		chain := NewChainFetcher(ChainConfig{Enabled: true, Impls: []string{"naive", "tavily"}}, naive, tavily)

		_, err := chain.Fetch(context.Background(), "http://169.254.169.254/latest/meta-data/")
		if !errors.Is(err, ErrBlockedURL) {
			t.Fatalf("err=%v, want ErrBlockedURL", err)
		}
		if tavilyCalls.Load() != 0 {
			t.Fatalf("tavilyCalls=%d, want 0", tavilyCalls.Load())
		}
	})
}

type memPageCache struct {
	mu       sync.Mutex
	items    map[string]PageContent
	getCalls int
	setCalls int
}

func newMemPageCache() *memPageCache {
	return &memPageCache{items: make(map[string]PageContent)}
}

func (m *memPageCache) Get(_ context.Context, key string) (PageContent, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.getCalls++
	doc, ok := m.items[key]
	return doc, ok, nil
}

func (m *memPageCache) Set(_ context.Context, key string, doc PageContent) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.setCalls++
	m.items[key] = doc
	return nil
}

type singleOnlyStubFetcher struct {
	mu    sync.Mutex
	calls []string
}

func (s *singleOnlyStubFetcher) Fetch(_ context.Context, targetURL string) (PageContent, error) {
	s.mu.Lock()
	s.calls = append(s.calls, targetURL)
	s.mu.Unlock()
	return PageContent{URL: targetURL, Title: "Stub", Markdown: strings.Repeat("Single stage body content. ", 20), Provider: "stub"}, nil
}

func TestNaiveBrowserUserAgent(t *testing.T) {
	var gotUA, gotSecFetch string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUA = r.Header.Get("User-Agent")
		gotSecFetch = r.Header.Get("Sec-Fetch-Mode")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte("<html><head><title>Guide</title></head><body><article>" + strings.Repeat("Detailed gameplay guide text. ", 25) + "</article></body></html>"))
	}))
	defer srv.Close()

	naive := NewNaiveFetcher(NaiveConfig{Timeout: 2 * time.Second, MinValidChars: 100, AllowLoopbackForTest: true})
	if _, err := naive.Fetch(context.Background(), srv.URL+"/guide"); err != nil {
		t.Fatalf("naive.Fetch err=%v", err)
	}
	if strings.Contains(gotUA, "XiaoLanHeReadOnlyBot") || !strings.Contains(gotUA, "Chrome/") || gotSecFetch != "navigate" {
		t.Fatalf("unexpected naive browser headers: UA=%q Sec-Fetch-Mode=%q", gotUA, gotSecFetch)
	}
}

func TestErrInsufficientContentTelemetryEmptyShell(t *testing.T) {
	if got := telemetry.ErrorClass(ErrInsufficientContent); got != "empty_shell" {
		t.Fatalf("ErrorClass(ErrInsufficientContent)=%q, want empty_shell", got)
	}
	wrapped := fmt.Errorf("tavily extract failed: %w", ErrInsufficientContent)
	if got := telemetry.ErrorClass(wrapped); got != "empty_shell" {
		t.Fatalf("ErrorClass(wrapped)=%q, want empty_shell", got)
	}
	if !errors.Is(wrapped, ErrInsufficientContent) {
		t.Fatal("wrapped ErrInsufficientContent must preserve errors.Is")
	}
}

func TestChainAndTavilyFetchBatch(t *testing.T) {
	validMarkdownA := "# EA Official News\n\n" + strings.Repeat("Apex Legends Season 31 introduces ranked overhaul, new legend updates, and weapon tuning. ", 10)
	validMarkdownB := "# IGN Review\n\n" + strings.Repeat("IGN full breakdown of map changes, ranked scoring updates, and legend tiers for 2026. ", 10)

	t.Run("cache hit + miss split sends only miss URL and preserves caller keys", func(t *testing.T) {
		var requestedURLs []string
		tavilySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				URLs []string `json:"urls"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			requestedURLs = append(requestedURLs, body.URLs...)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"results": []map[string]any{
					{"url": body.URLs[0], "raw_content": validMarkdownB},
				},
			})
		}))
		defer tavilySrv.Close()

		cache := newMemPageCache()
		cachedURL := "http://127.0.0.1:18080/cached-page"
		missURL := "http://127.0.0.1:18080/miss-page"
		cache.items[cachedURL] = PageContent{URL: cachedURL, Title: "Cached", Markdown: validMarkdownA, Provider: "tavily"}

		tav := NewTavilyFetcher(TavilyFetchConfig{BaseURL: tavilySrv.URL, APIKey: "k", Timeout: 2 * time.Second, MinValidChars: 80, AllowLoopbackForTest: true})
		chain := NewChainFetcher(ChainConfig{Enabled: true, Impls: []string{"tavily"}, RawMaxChars: 50000, Cache: cache, AllowLoopbackForTest: true}, nil, tav)

		docs, err := chain.FetchBatch(context.Background(), []string{cachedURL, missURL})
		if err != nil {
			t.Fatalf("FetchBatch err=%v", err)
		}
		if len(requestedURLs) != 1 || requestedURLs[0] != missURL {
			t.Fatalf("expected only missURL sent to /extract, got %v", requestedURLs)
		}
		if len(docs) != 2 || docs[cachedURL].Title != "Cached" || !strings.Contains(docs[missURL].Markdown, "IGN full breakdown") {
			t.Fatalf("unexpected batch docs: %+v", docs)
		}
		if cache.setCalls != 1 {
			t.Fatalf("expected 1 cache write for missURL, got %d", cache.setCalls)
		}
	})

	t.Run("partial success with normalized/301 same-host redirect matching and anti-bot shell non-caching", func(t *testing.T) {
		// Verify host-case, www.-stripping, and trailing-slash normalization keys directly.
		eaReqParsed, _, err := ValidatePublicURL(context.Background(), "https://ea.com/games/apex-legends/news", staticResolver{
			hosts: map[string][]net.IPAddr{"ea.com": {{IP: net.ParseIP("93.184.216.34")}}},
		}, false)
		if err != nil {
			t.Fatalf("validate ea.com: %v", err)
		}
		eaRespParsed, _, err := ValidatePublicURL(context.Background(), "https://WWW.EA.COM/games/apex-legends/news/", staticResolver{
			hosts: map[string][]net.IPAddr{"www.ea.com": {{IP: net.ParseIP("93.184.216.34")}}},
		}, false)
		if err != nil {
			t.Fatalf("validate www.ea.com: %v", err)
		}
		_, reqNoWWW, reqHost := normalizeExtractMatchKeys(eaReqParsed)
		_, respNoWWW, respHost := normalizeExtractMatchKeys(eaRespParsed)
		if reqNoWWW != respNoWWW || !sameExtractHost(reqHost, respHost) {
			t.Fatalf("expected normalized www/case/slash match: req=(%q,%q) resp=(%q,%q)", reqNoWWW, reqHost, respNoWWW, respHost)
		}

		cache := newMemPageCache()
		reqEA := "http://127.0.0.1:18081/games/apex-legends/news"
		reqIGN := "http://127.0.0.1:18082/articles/blocked"
		tavilySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"results": []map[string]any{
					// Simulated HTTP 301 redirect: /games/apex -> /en-us/games/apex/ on same host
					{"url": "http://127.0.0.1:18081/en-us/games/apex-legends/news/", "raw_content": validMarkdownA},
					// Anti-bot shell for second URL
					{"url": reqIGN, "raw_content": "Just a moment... Enable JavaScript and cookies to continue"},
				},
			})
		}))
		defer tavilySrv.Close()

		tav := NewTavilyFetcher(TavilyFetchConfig{BaseURL: tavilySrv.URL, APIKey: "k", Timeout: 2 * time.Second, MinValidChars: 80, AllowLoopbackForTest: true})
		chain := NewChainFetcher(ChainConfig{Enabled: true, Impls: []string{"tavily"}, RawMaxChars: 50000, Cache: cache, AllowLoopbackForTest: true}, nil, tav)

		docs, err := chain.FetchBatch(context.Background(), []string{reqEA, reqIGN})
		if err != nil {
			t.Fatalf("expected partial success nil err, got %v", err)
		}
		if len(docs) != 1 || !strings.Contains(docs[reqEA].Markdown, "Season 31") {
			t.Fatalf("expected redirected EA URL matched and anti-bot shell excluded, got %+v", docs)
		}
		if _, cachedBlocked := cache.items[reqIGN]; cachedBlocked || cache.setCalls != 1 {
			t.Fatalf("anti-bot shell must not be cached: setCalls=%d cache=%+v", cache.setCalls, cache.items)
		}
	})

	t.Run("single SSRF blocked URL isolated from valid sibling; all-SSRF-blocked returns ErrBlockedURL with 0 cache and 0 HTTP calls", func(t *testing.T) {
		var httpCalls atomic.Int32
		tavilySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			httpCalls.Add(1)
			var body struct {
				URLs []string `json:"urls"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			if len(body.URLs) != 1 || !strings.Contains(body.URLs[0], "127.0.0.1") {
				t.Fatalf("unexpected URLs sent to /extract: %v", body.URLs)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"results": []map[string]any{
					{"url": body.URLs[0], "raw_content": validMarkdownA},
				},
			})
		}))
		defer tavilySrv.Close()

		cache := newMemPageCache()
		tav := NewTavilyFetcher(TavilyFetchConfig{BaseURL: tavilySrv.URL, APIKey: "k", Timeout: 2 * time.Second, MinValidChars: 80, AllowLoopbackForTest: true})
		chain := NewChainFetcher(ChainConfig{Enabled: true, Impls: []string{"tavily"}, RawMaxChars: 50000, Cache: cache, AllowLoopbackForTest: true}, nil, tav)

		// All-SSRF-blocked
		_, err := chain.FetchBatch(context.Background(), []string{"http://169.254.169.254/latest/meta-data/", "http://10.0.0.1/secret"})
		if !errors.Is(err, ErrBlockedURL) {
			t.Fatalf("expected ErrBlockedURL for all-blocked batch, got %v", err)
		}
		if httpCalls.Load() != 0 || cache.getCalls != 0 || cache.setCalls != 0 {
			t.Fatalf("expected 0 HTTP/cache calls on all-SSRF-blocked: http=%d get=%d set=%d", httpCalls.Load(), cache.getCalls, cache.setCalls)
		}

		// Mixed: 1 SSRF blocked + 1 valid
		validURL := "http://127.0.0.1:18083/valid-guide"
		docs, err := chain.FetchBatch(context.Background(), []string{"http://169.254.169.254/latest/meta-data/", validURL})
		if err != nil || len(docs) != 1 || !strings.Contains(docs[validURL].Markdown, "Season 31") {
			t.Fatalf("expected valid sibling to succeed despite SSRF-blocked peer: docs=%+v err=%v", docs, err)
		}
		if httpCalls.Load() != 1 {
			t.Fatalf("expected exactly 1 HTTP call, got %d", httpCalls.Load())
		}
	})

	t.Run("zero valid results returns ErrInsufficientContent, records error.class=empty_shell in TraceRingBuffer, and does not cache", func(t *testing.T) {
		ring := telemetry.NewTraceRingBuffer(16)
		tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(telemetry.NewLocalRingSpanProcessor(ring)))
		t.Cleanup(func() { _ = tp.Shutdown(context.Background()) })
		prevTP := otel.GetTracerProvider()
		otel.SetTracerProvider(tp)
		t.Cleanup(func() { otel.SetTracerProvider(prevTP) })

		tavilySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"results": []map[string]any{
					{"url": "http://127.0.0.1:18084/shell", "raw_content": "Just a moment... Attention Required! | Cloudflare"},
				},
			})
		}))
		defer tavilySrv.Close()

		cache := newMemPageCache()
		tav := NewTavilyFetcher(TavilyFetchConfig{BaseURL: tavilySrv.URL, APIKey: "k", Timeout: 2 * time.Second, MinValidChars: 80, AllowLoopbackForTest: true})
		chain := NewChainFetcher(ChainConfig{Enabled: true, Impls: []string{"tavily"}, RawMaxChars: 50000, Cache: cache, AllowLoopbackForTest: true}, nil, tav)

		rootCtx, rootSpan := tp.Tracer("test").Start(context.Background(), "POST /api/chat/stream", trace.WithSpanKind(trace.SpanKindServer))
		_, err := chain.FetchBatch(rootCtx, []string{"http://127.0.0.1:18084/shell"})
		rootSpan.End()

		if !errors.Is(err, ErrInsufficientContent) {
			t.Fatalf("expected ErrInsufficientContent, got %v", err)
		}
		if cache.setCalls != 0 {
			t.Fatalf("empty shell must never be cached, got %d setCalls", cache.setCalls)
		}
		snap := ring.List(telemetry.TraceFilter{Limit: 5})
		if len(snap.Items) != 1 {
			t.Fatalf("expected 1 trace in ring, got %d", len(snap.Items))
		}
		detail, ok := ring.Get(snap.Items[0].TraceID)
		if !ok {
			t.Fatal("missing trace detail")
		}
		foundEmptyShell := false
		for _, sp := range detail.Spans {
			if sp.Name == "assistant.web_fetch" && sp.Attrs["error.class"] == "empty_shell" {
				foundEmptyShell = true
			}
		}
		if !foundEmptyShell {
			t.Fatalf("expected assistant.web_fetch span with error.class=empty_shell, got %+v", detail.Spans)
		}

		// Also verify single-URL Fetch rejects anti-bot shell
		if _, singleErr := tav.Fetch(context.Background(), "http://127.0.0.1:18084/shell"); !errors.Is(singleErr, ErrInsufficientContent) {
			t.Fatalf("expected single Fetch to reject anti-bot shell with ErrInsufficientContent, got %v", singleErr)
		}
	})

	t.Run("non-batch stage falls back to per-URL Fetch cleanly", func(t *testing.T) {
		stub := &singleOnlyStubFetcher{}
		chain := NewChainFetcher(ChainConfig{Enabled: true, Impls: []string{"tavily"}, RawMaxChars: 50000, AllowLoopbackForTest: true}, nil, stub)
		u1 := "http://127.0.0.1:18085/a"
		u2 := "http://127.0.0.1:18085/b"
		docs, err := chain.FetchBatch(context.Background(), []string{u1, u2})
		if err != nil || len(docs) != 2 || len(stub.calls) != 2 {
			t.Fatalf("expected non-batch stage per-URL fallback: docs=%+v calls=%v err=%v", docs, stub.calls, err)
		}
	})
}
