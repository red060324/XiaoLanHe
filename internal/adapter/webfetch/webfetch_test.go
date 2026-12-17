package webfetch

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"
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
