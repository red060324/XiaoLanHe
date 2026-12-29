package usecase

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

var ErrInvalidSearchQuery = errors.New("invalid search query")

const maxSearchQueryRunes = 100

type WebSearchItem struct {
	Title       string
	URL         string
	Snippet     string
	Summary     string
	RawContent  string
	SiteName    string
	PublishedAt string
	Source      string
	Score       float64
}

type WebSearchOptions struct {
	Limit             int
	Freshness         string
	IncludeRawContent bool
}

func NormalizeSearchFreshness(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "recent":
		return "recent"
	case "stable":
		return "stable"
	default:
		return ""
	}
}

func (i WebSearchItem) EffectiveExcerpt() string {
	if s := strings.TrimSpace(i.Summary); s != "" {
		return s
	}
	return strings.TrimSpace(i.Snippet)
}

type WebSearchResult struct {
	Enabled               bool
	Degraded              bool
	Provider, Query, Note string
	Items                 []WebSearchItem
}

type WebSearchClient interface {
	Search(context.Context, string) (WebSearchResult, error)
}

type WebSearchLimitClient interface {
	WebSearchClient
	SearchWithLimit(ctx context.Context, query string, limit int) (WebSearchResult, error)
}

type WebSearchOptionsClient interface {
	WebSearchClient
	SearchWithOptions(ctx context.Context, query string, opts WebSearchOptions) (WebSearchResult, error)
}

type WebSearch struct{ client WebSearchClient }

func NewWebSearch(client WebSearchClient) *WebSearch { return &WebSearch{client: client} }

func (s *WebSearch) Run(ctx context.Context, query string) (WebSearchResult, error) {
	return s.RunWithOptions(ctx, query, WebSearchOptions{})
}

func (s *WebSearch) RunWithLimit(ctx context.Context, query string, limit int) (WebSearchResult, error) {
	return s.RunWithOptions(ctx, query, WebSearchOptions{Limit: limit})
}

func (s *WebSearch) RunWithOptions(ctx context.Context, query string, opts WebSearchOptions) (WebSearchResult, error) {
	query, err := NormalizeSearchQuery(query)
	if err != nil {
		return WebSearchResult{}, err
	}
	if s == nil || s.client == nil {
		return WebSearchResult{Query: query, Note: "Web search is not configured."}, nil
	}
	opts.Freshness = NormalizeSearchFreshness(opts.Freshness)
	var result WebSearchResult
	if oc, ok := s.client.(WebSearchOptionsClient); ok {
		result, err = oc.SearchWithOptions(ctx, query, opts)
	} else if opts.Limit > 0 {
		if lc, ok := s.client.(WebSearchLimitClient); ok {
			result, err = lc.SearchWithLimit(ctx, query, opts.Limit)
		} else {
			result, err = s.client.Search(ctx, query)
			if err == nil && len(result.Items) > opts.Limit {
				result.Items = result.Items[:opts.Limit]
			}
		}
	} else {
		result, err = s.client.Search(ctx, query)
	}
	if err != nil {
		return WebSearchResult{}, fmt.Errorf("web search: %w", err)
	}
	return result, nil
}

// NormalizeSearchQuery lets public routes validate before consuming quota.
func NormalizeSearchQuery(query string) (string, error) {
	query = strings.TrimSpace(query)
	if query == "" || utf8.RuneCountInString(query) > maxSearchQueryRunes {
		return "", ErrInvalidSearchQuery
	}
	return query, nil
}
