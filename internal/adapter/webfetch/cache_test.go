package webfetch

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type memoryPageCache struct {
	mu       sync.Mutex
	items    map[string]PageContent
	getCalls atomic.Int32
	setCalls atomic.Int32
	getErr   error
	setErr   error
}

func newMemoryPageCache() *memoryPageCache {
	return &memoryPageCache{items: make(map[string]PageContent)}
}

func (m *memoryPageCache) Get(_ context.Context, normalizedURL string) (PageContent, bool, error) {
	m.getCalls.Add(1)
	if m.getErr != nil {
		return PageContent{}, false, m.getErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	page, ok := m.items[normalizedURL]
	return page, ok, nil
}

func (m *memoryPageCache) Set(_ context.Context, normalizedURL string, page PageContent) error {
	m.setCalls.Add(1)
	if m.setErr != nil {
		return m.setErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.items[normalizedURL] = page
	return nil
}

func TestChainFetcherCacheAndSingleflight(t *testing.T) {
	body := `<html><body><article><h1>Apex 赛季补丁</h1><p>` + strings.Repeat("小帮手双持模式伤害调整为45，和平捍卫者射速提升。", 20) + `</p></article></body></html>`

	t.Run("V1 cache hit avoids second downstream fetch", func(t *testing.T) {
		var srvCalls atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			srvCalls.Add(1)
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(body))
		}))
		defer srv.Close()

		cache := newMemoryPageCache()
		naive := NewNaiveFetcher(NaiveConfig{Timeout: 2 * time.Second, MinValidChars: 100, AllowLoopbackForTest: true})
		chain := NewChainFetcher(ChainConfig{
			Enabled:              true,
			Impls:                []string{"naive"},
			RawMaxChars:          50000,
			Cache:                cache,
			AllowLoopbackForTest: true,
		}, naive, nil)

		p1, err := chain.Fetch(context.Background(), srv.URL+"/patch")
		if err != nil {
			t.Fatalf("first fetch err=%v", err)
		}
		p2, err := chain.Fetch(context.Background(), srv.URL+"/patch")
		if err != nil {
			t.Fatalf("second fetch err=%v", err)
		}
		if srvCalls.Load() != 1 {
			t.Fatalf("srvCalls=%d, want 1", srvCalls.Load())
		}
		if cache.setCalls.Load() != 1 || cache.getCalls.Load() != 2 {
			t.Fatalf("cache gets=%d sets=%d", cache.getCalls.Load(), cache.setCalls.Load())
		}
		if p1.Markdown != p2.Markdown || !strings.Contains(p2.Markdown, "小帮手双持模式") {
			t.Fatalf("cached markdown mismatch: %q vs %q", p1.Markdown, p2.Markdown)
		}
	})

	t.Run("V2 concurrent fetches for same URL coalesce via singleflight", func(t *testing.T) {
		var srvCalls atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			srvCalls.Add(1)
			time.Sleep(80 * time.Millisecond)
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(body))
		}))
		defer srv.Close()

		cache := newMemoryPageCache()
		naive := NewNaiveFetcher(NaiveConfig{Timeout: 2 * time.Second, MinValidChars: 100, AllowLoopbackForTest: true})
		chain := NewChainFetcher(ChainConfig{
			Enabled:              true,
			Impls:                []string{"naive"},
			RawMaxChars:          50000,
			Cache:                cache,
			AllowLoopbackForTest: true,
		}, naive, nil)

		const callers = 5
		var wg sync.WaitGroup
		errs := make(chan error, callers)
		for i := 0; i < callers; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				p, err := chain.Fetch(context.Background(), srv.URL+"/concurrent")
				if err != nil {
					errs <- err
					return
				}
				if !strings.Contains(p.Markdown, "和平捍卫者") {
					errs <- errors.New("missing content")
				}
			}()
		}
		wg.Wait()
		close(errs)
		for err := range errs {
			t.Fatalf("concurrent fetch err=%v", err)
		}
		if srvCalls.Load() != 1 {
			t.Fatalf("srvCalls=%d, want 1 via singleflight", srvCalls.Load())
		}
	})

	t.Run("V3 fail-open on cache error and SSRF blocks before cache", func(t *testing.T) {
		var srvCalls atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			srvCalls.Add(1)
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(body))
		}))
		defer srv.Close()

		brokenCache := newMemoryPageCache()
		brokenCache.getErr = errors.New("redis connection refused")
		brokenCache.setErr = errors.New("redis read-only")

		naive := NewNaiveFetcher(NaiveConfig{Timeout: 2 * time.Second, MinValidChars: 100, AllowLoopbackForTest: true})
		chain := NewChainFetcher(ChainConfig{
			Enabled:              true,
			Impls:                []string{"naive"},
			RawMaxChars:          50000,
			Cache:                brokenCache,
			AllowLoopbackForTest: true,
		}, naive, nil)

		page, err := chain.Fetch(context.Background(), srv.URL+"/failopen")
		if err != nil || !strings.Contains(page.Markdown, "Apex 赛季补丁") || srvCalls.Load() != 1 {
			t.Fatalf("fail-open failed: err=%v calls=%d", err, srvCalls.Load())
		}

		// SSRF-blocked URL must never touch cache
		ssrfCache := newMemoryPageCache()
		strictChain := NewChainFetcher(ChainConfig{
			Enabled: true,
			Impls:   []string{"naive"},
			Cache:   ssrfCache,
		}, NewNaiveFetcher(NaiveConfig{Timeout: time.Second}), nil)
		_, err = strictChain.Fetch(context.Background(), "http://169.254.169.254/latest/meta-data/")
		if !errors.Is(err, ErrBlockedURL) {
			t.Fatalf("err=%v, want ErrBlockedURL", err)
		}
		if ssrfCache.getCalls.Load() != 0 || ssrfCache.setCalls.Load() != 0 {
			t.Fatalf("blocked URL touched cache: get=%d set=%d", ssrfCache.getCalls.Load(), ssrfCache.setCalls.Load())
		}
	})

	t.Run("shared cache with aligned RawMaxChars avoids 8000-char truncation pollution", func(t *testing.T) {
		longBody := "<html><head><title>Long Patch Notes</title></head><body><article><h1>Season 31</h1><p>" +
			strings.Repeat("和平捍卫者与新传奇技能数值详细调整记录。", 600) +
			"</p></article></body></html>"
		var calls atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			calls.Add(1)
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(longBody))
		}))
		defer srv.Close()

		sharedCache := newMemoryPageCache()
		naive := NewNaiveFetcher(NaiveConfig{Timeout: 2 * time.Second, MinValidChars: 100, AllowLoopbackForTest: true})
		fastChain := NewChainFetcher(ChainConfig{
			Enabled:              true,
			Impls:                []string{"naive"},
			RawMaxChars:          50000,
			Cache:                sharedCache,
			AllowLoopbackForTest: true,
		}, naive, nil)
		deepChain := NewChainFetcher(ChainConfig{
			Enabled:              true,
			Impls:                []string{"naive", "tavily"},
			RawMaxChars:          50000,
			Cache:                sharedCache,
			AllowLoopbackForTest: true,
		}, naive, nil)

		p1, err := fastChain.Fetch(context.Background(), srv.URL+"/long-patch")
		if err != nil {
			t.Fatalf("fastChain.Fetch err=%v", err)
		}
		p2, err := deepChain.Fetch(context.Background(), srv.URL+"/long-patch")
		if err != nil {
			t.Fatalf("deepChain.Fetch err=%v", err)
		}
		if calls.Load() != 1 {
			t.Fatalf("expected shared cache hit on deepChain (calls=1), got %d", calls.Load())
		}
		if len([]rune(p1.Markdown)) <= 8000 || len([]rune(p2.Markdown)) <= 8000 {
			t.Fatalf("expected >8000 runes preserved without truncation pollution, got p1=%d p2=%d", len([]rune(p1.Markdown)), len([]rune(p2.Markdown)))
		}
	})
}
