package webfetch

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/red060324/XiaoLanHe/internal/platform/telemetry"
	"go.opentelemetry.io/otel/attribute"
)

const defaultSingleflightTimeout = 25 * time.Second

type PageContent struct {
	URL       string
	Title     string
	Markdown  string
	Provider  string
	Truncated bool
}

type Fetcher interface {
	Fetch(ctx context.Context, targetURL string) (PageContent, error)
}

type ChainConfig struct {
	Enabled              bool
	Impls                []string
	RawMaxChars          int
	Resolver             Resolver
	Cache                PageCache
	AllowLoopbackForTest bool
}

type inflightFetch struct {
	done chan struct{}
	doc  PageContent
	err  error
}

type ChainFetcher struct {
	enabled              bool
	rawMaxChars          int
	resolver             Resolver
	cache                PageCache
	allowLoopbackForTest bool
	stages               []namedStage
	flightMu             sync.Mutex
	flights              map[string]*inflightFetch
}

type namedStage struct {
	name    string
	fetcher Fetcher
}

func NewChainFetcher(cfg ChainConfig, naive Fetcher, tavily Fetcher) *ChainFetcher {
	rawMax := cfg.RawMaxChars
	if rawMax <= 0 {
		rawMax = 50_000
	}
	impls := cfg.Impls
	if len(impls) == 0 {
		impls = []string{"naive", "tavily"}
	}
	var stages []namedStage
	seen := map[string]bool{}
	for _, rawName := range impls {
		name := strings.ToLower(strings.TrimSpace(rawName))
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		switch name {
		case "naive":
			if naive != nil {
				stages = append(stages, namedStage{name: "naive", fetcher: naive})
			}
		case "tavily":
			if tavily != nil {
				stages = append(stages, namedStage{name: "tavily", fetcher: tavily})
			}
		}
	}
	return &ChainFetcher{
		enabled:              cfg.Enabled,
		rawMaxChars:          rawMax,
		resolver:             cfg.Resolver,
		cache:                cfg.Cache,
		allowLoopbackForTest: cfg.AllowLoopbackForTest,
		stages:               stages,
		flights:              make(map[string]*inflightFetch),
	}
}

func (c *ChainFetcher) Fetch(ctx context.Context, targetURL string) (doc PageContent, err error) {
	ctx, span := telemetry.StartSpan(ctx, "assistant.web_fetch")
	cacheHit := false
	defer func() {
		span.SetAttributes(
			attribute.String("fetch.provider", doc.Provider),
			attribute.Bool("fetch.truncated", doc.Truncated),
			attribute.Bool("fetch.cache_hit", cacheHit),
		)
		telemetry.RecordError(span, err)
		span.End()
	}()
	if c == nil || !c.enabled || len(c.stages) == 0 {
		return PageContent{}, ErrFetchUnavailable
	}
	// Pre-flight SSRF check once at chain entry: blocked URLs fail closed immediately
	// and are never sent to cache, singleflight, or any downstream baton.
	parsed, _, err := ValidatePublicURL(ctx, targetURL, c.resolver, c.allowLoopbackForTest)
	if err != nil {
		return PageContent{}, err
	}
	normalizedURL := parsed.String()

	if c.cache != nil {
		cached, ok, cacheErr := c.cache.Get(ctx, normalizedURL)
		if cacheErr != nil {
			slog.WarnContext(ctx, "webfetch cache get failed; falling back to live fetch",
				"event", "assistant.web_fetch.cache",
				"error", cacheErr.Error(),
			)
		} else if ok {
			cacheHit = true
			return cached, nil
		}
	}

	c.flightMu.Lock()
	if flight, exists := c.flights[normalizedURL]; exists {
		c.flightMu.Unlock()
		select {
		case <-flight.done:
			return flight.doc, flight.err
		case <-ctx.Done():
			return PageContent{}, ctx.Err()
		}
	}
	flight := &inflightFetch{done: make(chan struct{})}
	c.flights[normalizedURL] = flight
	c.flightMu.Unlock()

	go func() {
		defer func() {
			c.flightMu.Lock()
			delete(c.flights, normalizedURL)
			c.flightMu.Unlock()
			close(flight.done)
		}()
		liveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), defaultSingleflightTimeout)
		defer cancel()
		liveDoc, liveErr := c.fetchLive(liveCtx, normalizedURL)
		if liveErr == nil && c.cache != nil {
			if setErr := c.cache.Set(liveCtx, normalizedURL, liveDoc); setErr != nil {
				slog.WarnContext(liveCtx, "webfetch cache set failed",
					"event", "assistant.web_fetch.cache",
					"error", setErr.Error(),
				)
			}
		}
		flight.doc = liveDoc
		flight.err = liveErr
	}()

	select {
	case <-flight.done:
		return flight.doc, flight.err
	case <-ctx.Done():
		return PageContent{}, ctx.Err()
	}
}

func (c *ChainFetcher) fetchLive(ctx context.Context, normalizedURL string) (PageContent, error) {
	var lastErr error = ErrFetchUnavailable
	for _, stage := range c.stages {
		if ctx.Err() != nil {
			return PageContent{}, ctx.Err()
		}
		content, fetchErr := stage.fetcher.Fetch(ctx, normalizedURL)
		if fetchErr == nil {
			if utf8.RuneCountInString(content.Markdown) > c.rawMaxChars {
				runes := []rune(content.Markdown)
				content.Markdown = strings.TrimSpace(string(runes[:c.rawMaxChars]))
				content.Truncated = true
			}
			if content.Provider == "" {
				content.Provider = stage.name
			}
			return content, nil
		}
		if errors.Is(fetchErr, ErrBlockedURL) {
			return PageContent{}, fetchErr
		}
		lastErr = fetchErr
	}
	return PageContent{}, lastErr
}
