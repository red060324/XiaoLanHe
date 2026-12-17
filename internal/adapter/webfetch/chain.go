package webfetch

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/red060324/XiaoLanHe/internal/platform/telemetry"
	"go.opentelemetry.io/otel/attribute"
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

type ChainConfig struct {
	Enabled              bool
	Impls                []string
	RawMaxChars          int
	Resolver             Resolver
	AllowLoopbackForTest bool
}

type ChainFetcher struct {
	enabled              bool
	rawMaxChars          int
	resolver             Resolver
	allowLoopbackForTest bool
	stages               []namedStage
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
		allowLoopbackForTest: cfg.AllowLoopbackForTest,
		stages:               stages,
	}
}

func (c *ChainFetcher) Fetch(ctx context.Context, targetURL string) (doc PageContent, err error) {
	ctx, span := telemetry.StartSpan(ctx, "assistant.web_fetch")
	defer func() {
		span.SetAttributes(
			attribute.String("fetch.provider", doc.Provider),
			attribute.Bool("fetch.truncated", doc.Truncated),
		)
		telemetry.RecordError(span, err)
		span.End()
	}()
	if c == nil || !c.enabled || len(c.stages) == 0 {
		return PageContent{}, ErrFetchUnavailable
	}
	// Pre-flight SSRF check once at chain entry: blocked URLs fail closed immediately
	// and are never sent to any downstream baton (local or cloud).
	parsed, _, err := ValidatePublicURL(ctx, targetURL, c.resolver, c.allowLoopbackForTest)
	if err != nil {
		return PageContent{}, err
	}
	normalizedURL := parsed.String()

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
