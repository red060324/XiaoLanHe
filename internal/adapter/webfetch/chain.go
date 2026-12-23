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

const (
	defaultSingleflightTimeout = 25 * time.Second
	maxChainBatchURLs          = 2
	batchCacheWriteTimeout     = 2 * time.Second
)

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

type BatchFetcher interface {
	FetchBatch(ctx context.Context, targetURLs []string) (map[string]PageContent, error)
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

// FetchBatch resolves up to 2 validated URLs using the shared PageCache (keyed
// by parsed.String() so entries are shared with Fetch) and sends deduplicated
// cache misses through configured stages (using BatchFetcher when supported and
// falling back to per-URL Fetch otherwise). Returned map keys preserve caller
// rawURLs; partial success returns non-empty results with nil error.
func (c *ChainFetcher) FetchBatch(ctx context.Context, targetURLs []string) (docs map[string]PageContent, err error) {
	ctx, span := telemetry.StartSpan(ctx, "assistant.web_fetch")
	cacheHit := false
	truncated := false
	provider := ""
	defer func() {
		span.SetAttributes(
			attribute.String("fetch.provider", provider),
			attribute.Bool("fetch.truncated", truncated),
			attribute.Bool("fetch.cache_hit", cacheHit),
		)
		telemetry.RecordError(span, err)
		span.End()
	}()
	if c == nil || !c.enabled || len(c.stages) == 0 {
		return nil, ErrFetchUnavailable
	}
	if len(targetURLs) == 0 {
		return nil, ErrInsufficientContent
	}

	type validatedItem struct {
		rawURL        string
		normalizedURL string
	}
	validated := make([]validatedItem, 0, len(targetURLs))
	blockedCount := 0
	for _, rawURL := range targetURLs {
		parsed, _, validateErr := ValidatePublicURL(ctx, rawURL, c.resolver, c.allowLoopbackForTest)
		if validateErr != nil {
			blockedCount++
			continue
		}
		validated = append(validated, validatedItem{
			rawURL:        rawURL,
			normalizedURL: parsed.String(),
		})
	}
	if len(validated) == 0 {
		if blockedCount > 0 {
			return nil, ErrBlockedURL
		}
		return nil, ErrInsufficientContent
	}

	docs = make(map[string]PageContent, len(validated))
	missOrder := make([]string, 0, min(len(validated), maxChainBatchURLs))
	missOrigURLs := make(map[string][]string, min(len(validated), maxChainBatchURLs))

	for _, item := range validated {
		if c.cache != nil {
			cached, ok, cacheErr := c.cache.Get(ctx, item.normalizedURL)
			if cacheErr != nil {
				slog.WarnContext(ctx, "webfetch batch cache get failed; falling back to live fetch",
					"event", "assistant.web_fetch.cache",
					"error", cacheErr.Error(),
				)
			} else if ok {
				cacheHit = true
				if provider == "" {
					provider = cached.Provider
				}
				if cached.Truncated {
					truncated = true
				}
				docs[item.rawURL] = cached
				continue
			}
		}
		if _, exists := missOrigURLs[item.normalizedURL]; exists {
			missOrigURLs[item.normalizedURL] = append(missOrigURLs[item.normalizedURL], item.rawURL)
			continue
		}
		if len(missOrder) >= maxChainBatchURLs {
			continue
		}
		missOrder = append(missOrder, item.normalizedURL)
		missOrigURLs[item.normalizedURL] = []string{item.rawURL}
	}

	if len(missOrder) > 0 {
		// Batch misses are already collapsed into a single <=2 URL request; skip
		// per-URL singleflight and immediately populate the shared PageCache on hits.
		remaining := append([]string(nil), missOrder...)
		var lastErr error = ErrInsufficientContent
		for _, stage := range c.stages {
			if len(remaining) == 0 {
				break
			}
			if ctx.Err() != nil {
				lastErr = ctx.Err()
				break
			}
			var (
				stageHits map[string]PageContent
				stageErr  error
			)
			if bf, ok := stage.fetcher.(BatchFetcher); ok {
				stageHits, stageErr = bf.FetchBatch(ctx, remaining)
			} else {
				stageHits = make(map[string]PageContent, len(remaining))
				for _, normURL := range remaining {
					if ctx.Err() != nil {
						stageErr = ctx.Err()
						break
					}
					doc, fetchErr := stage.fetcher.Fetch(ctx, normURL)
					if fetchErr == nil {
						stageHits[normURL] = doc
					} else {
						stageErr = fetchErr
					}
				}
			}
			if stageErr != nil {
				lastErr = stageErr
			}

			nextRemaining := make([]string, 0, len(remaining))
			for _, normURL := range remaining {
				content, ok := stageHits[normURL]
				if !ok || strings.TrimSpace(content.Markdown) == "" {
					nextRemaining = append(nextRemaining, normURL)
					continue
				}
				if utf8.RuneCountInString(content.Markdown) > c.rawMaxChars {
					runes := []rune(content.Markdown)
					content.Markdown = strings.TrimSpace(string(runes[:c.rawMaxChars]))
					content.Truncated = true
				}
				if content.Provider == "" {
					content.Provider = stage.name
				}
				if provider == "" {
					provider = content.Provider
				}
				if content.Truncated {
					truncated = true
				}
				if c.cache != nil {
					writeCtx, cancelWrite := context.WithTimeout(context.WithoutCancel(ctx), batchCacheWriteTimeout)
					if setErr := c.cache.Set(writeCtx, normURL, content); setErr != nil {
						slog.WarnContext(ctx, "webfetch batch cache set failed",
							"event", "assistant.web_fetch.cache",
							"error", setErr.Error(),
						)
					}
					cancelWrite()
				}
				for _, origRawURL := range missOrigURLs[normURL] {
					docs[origRawURL] = content
				}
			}
			remaining = nextRemaining
		}
		if len(docs) == 0 {
			if lastErr == nil {
				lastErr = ErrInsufficientContent
			}
			return nil, lastErr
		}
	}

	if len(docs) == 0 {
		return nil, ErrInsufficientContent
	}
	return docs, nil
}
