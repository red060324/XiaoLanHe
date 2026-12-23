package main

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/red060324/XiaoLanHe/internal/adapter/webfetch"
	"github.com/red060324/XiaoLanHe/internal/config"
)

type stubFetcher struct {
	mu    sync.Mutex
	name  string
	body  string
	calls int
}

func (s *stubFetcher) Fetch(_ context.Context, targetURL string) (webfetch.PageContent, error) {
	s.mu.Lock()
	s.calls++
	s.mu.Unlock()
	return webfetch.PageContent{URL: targetURL, Title: s.name, Markdown: s.body, Provider: s.name}, nil
}

type stubPageCache struct {
	mu   sync.Mutex
	data map[string]webfetch.PageContent
	sets int
	gets int
}

func (c *stubPageCache) Get(_ context.Context, targetURL string) (webfetch.PageContent, bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.gets++
	doc, ok := c.data[targetURL]
	return doc, ok, nil
}

func (c *stubPageCache) Set(_ context.Context, targetURL string, doc webfetch.PageContent) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sets++
	if c.data == nil {
		c.data = make(map[string]webfetch.PageContent)
	}
	c.data[targetURL] = doc
	return nil
}

func TestBuildAssistantWebFetchersWiring(t *testing.T) {
	cfg := config.WebFetchConfig{
		Enabled:      true,
		CrawlerImpls: []string{"naive", "tavily"},
		RawMaxChars:  50_000,
	}
	cache := &stubPageCache{}
	naive := &stubFetcher{name: "naive", body: strings.Repeat("a", 12_000)}
	fastNaive := &stubFetcher{name: "fast-naive", body: strings.Repeat("b", 12_000)}
	tavily := &stubFetcher{name: "tavily", body: strings.Repeat("c", 12_000)}

	chainFetcher, fastNaiveChain, tavilyFallback := buildAssistantWebFetchers(cfg, cache, naive, fastNaive, tavily)
	if chainFetcher == nil || fastNaiveChain == nil || tavilyFallback == nil {
		t.Fatalf("expected all three chains when tavily is enabled: chain=%v fast=%v fb=%v", chainFetcher != nil, fastNaiveChain != nil, tavilyFallback != nil)
	}

	// 1. fastNaiveChain writes full 12,000-char doc (not truncated to 8,000) into shared cache; chainFetcher hits cache without re-fetching.
	// Using public IP literal avoids any external DNS dependency in offline tests.
	liveURL := "https://93.184.216.34/patch-notes"
	doc, err := fastNaiveChain.Fetch(context.Background(), liveURL)
	if err != nil {
		t.Fatalf("fastNaiveChain.Fetch err=%v", err)
	}
	if len(doc.Markdown) != 12_000 || fastNaive.calls != 1 {
		t.Fatalf("expected fastNaiveChain live fetch 12000 chars (no 8000 truncation), len=%d calls=%d", len(doc.Markdown), fastNaive.calls)
	}
	docCached, err := chainFetcher.Fetch(context.Background(), liveURL)
	if err != nil || len(docCached.Markdown) != 12_000 || naive.calls != 0 || tavily.calls != 0 {
		t.Fatalf("expected chainFetcher shared cache hit with 12000 chars: err=%v len=%d naive=%d tavily=%d", err, len(docCached.Markdown), naive.calls, tavily.calls)
	}

	// 2. tavilyFallback is tavily-only (calls tavily directly on cache miss, never calls naive) and populates shared cache.
	fbURL := "https://93.184.216.34/anti-bot-page"
	doc2, err := tavilyFallback.Fetch(context.Background(), fbURL)
	if err != nil || len(doc2.Markdown) != 12_000 || naive.calls != 0 || fastNaive.calls != 1 || tavily.calls != 1 {
		t.Fatalf("tavilyFallback should call only tavily (never naive): err=%v len=%d naive=%d fastNaive=%d tavily=%d", err, len(doc2.Markdown), naive.calls, fastNaive.calls, tavily.calls)
	}
	// Subsequent fetch on chainFetcher hits the shared cache entry written by tavilyFallback.
	doc3, err := chainFetcher.Fetch(context.Background(), fbURL)
	if err != nil || len(doc3.Markdown) != 12_000 || naive.calls != 0 || tavily.calls != 1 {
		t.Fatalf("expected chainFetcher cache hit after tavilyFallback write: err=%v len=%d naive=%d tavily=%d", err, len(doc3.Markdown), naive.calls, tavily.calls)
	}

	// 3. When "tavily" is not in CrawlerImpls or tavily fetcher is nil, tavilyFallback must be nil.
	_, _, fbNoImpl := buildAssistantWebFetchers(config.WebFetchConfig{Enabled: true, CrawlerImpls: []string{"naive"}, RawMaxChars: 50_000}, cache, naive, fastNaive, tavily)
	if fbNoImpl != nil {
		t.Fatal("expected nil tavilyFallback when CrawlerImpls omits tavily")
	}
	_, _, fbNoFetcher := buildAssistantWebFetchers(cfg, cache, naive, fastNaive, nil)
	if fbNoFetcher != nil {
		t.Fatal("expected nil tavilyFallback when tavily fetcher is nil")
	}
}
