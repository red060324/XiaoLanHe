package websearch

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	platformmetrics "github.com/red060324/XiaoLanHe/internal/platform/metrics"
	"github.com/red060324/XiaoLanHe/internal/platform/telemetry"
	"github.com/red060324/XiaoLanHe/internal/usecase"
	"go.opentelemetry.io/otel/attribute"
)

const defaultFallbackTimeout = 4 * time.Second

type FallbackSearch struct {
	enabled         bool
	mode            string
	primary         usecase.WebSearchClient
	fallback        usecase.WebSearchClient
	fallbackTimeout time.Duration
}

func NewFallbackSearch(enabled bool, mode string, primary, fallback usecase.WebSearchClient) *FallbackSearch {
	return &FallbackSearch{
		enabled:         enabled,
		mode:            mode,
		primary:         primary,
		fallback:        fallback,
		fallbackTimeout: defaultFallbackTimeout,
	}
}

func (f *FallbackSearch) Search(ctx context.Context, query string) (usecase.WebSearchResult, error) {
	return f.SearchWithLimit(ctx, query, 0)
}

func (f *FallbackSearch) SearchWithLimit(ctx context.Context, query string, limit int) (res usecase.WebSearchResult, err error) {
	ctx, span := telemetry.StartSpan(ctx, "assistant.web_search", attribute.String("search.mode", f.mode))
	defer func() {
		span.SetAttributes(
			attribute.String("search.provider", res.Provider),
			attribute.Bool("search.degraded", res.Degraded),
			attribute.Int("search.results", len(res.Items)),
		)
		telemetry.RecordError(span, err)
		span.End()
	}()
	if !f.enabled {
		return usecase.WebSearchResult{Provider: f.mode, Query: query, Note: "Web search is disabled in the current profile."}, nil
	}
	if f.primary == nil && f.fallback != nil {
		return runClientWithLimit(ctx, f.fallback, query, limit)
	}
	if f.primary == nil {
		return usecase.WebSearchResult{Enabled: true, Provider: f.mode, Query: query, Note: "No web search provider is configured."}, nil
	}

	res, err = runClientWithLimit(ctx, f.primary, query, limit)
	if err == nil {
		platformmetrics.Default().RecordWebSearch(res.Provider, "ok")
		return res, nil
	}
	platformmetrics.Default().RecordWebSearch(f.mode, "primary_error")

	if f.mode != "auto" || f.fallback == nil || errors.Is(ctx.Err(), context.Canceled) {
		return usecase.WebSearchResult{}, err
	}

	timeout := f.fallbackTimeout
	if timeout <= 0 {
		timeout = defaultFallbackTimeout
	}
	// Primary search may have consumed most or all of the shared WebTimeout budget
	// before failing. Give the fallback provider an independent timeout window
	// while preserving trace/log context values (still respecting explicit cancel above).
	fbCtx, fbCancel := context.WithTimeout(context.WithoutCancel(ctx), timeout)
	defer fbCancel()

	slog.WarnContext(ctx, "primary web search failed; falling back to secondary provider",
		"event", "assistant.web_search",
		"mode", f.mode,
		"outcome", "fallback",
		"fallback_timeout_ms", timeout.Milliseconds(),
		"error_summary", sanitizeSearchErr(err),
	)
	fbRes, fbErr := runClientWithLimit(fbCtx, f.fallback, query, limit)
	if fbErr != nil {
		platformmetrics.Default().RecordWebSearch("searxng", "fallback_error")
		return usecase.WebSearchResult{}, err
	}
	fbRes.Degraded = true
	platformmetrics.Default().RecordWebSearch(fbRes.Provider, "fallback_ok")
	return fbRes, nil
}

func sanitizeSearchErr(err error) string {
	if err == nil {
		return ""
	}
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	case errors.Is(err, context.Canceled):
		return "canceled"
	}
	msg := strings.Join(strings.Fields(err.Error()), " ")
	if idx := strings.Index(msg, "Bearer "); idx >= 0 {
		msg = msg[:idx] + "Bearer [REDACTED]"
	}
	if len(msg) > 180 {
		return msg[:180] + "..."
	}
	return msg
}

func runClientWithLimit(ctx context.Context, client usecase.WebSearchClient, query string, limit int) (usecase.WebSearchResult, error) {
	if limit > 0 {
		if lc, ok := client.(usecase.WebSearchLimitClient); ok {
			return lc.SearchWithLimit(ctx, query, limit)
		}
	}
	res, err := client.Search(ctx, query)
	if err == nil && limit > 0 && len(res.Items) > limit {
		res.Items = res.Items[:limit]
	}
	return res, err
}
