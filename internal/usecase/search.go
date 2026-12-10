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
	SiteName    string
	PublishedAt string
	Source      string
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

type WebSearch struct{ client WebSearchClient }

func NewWebSearch(client WebSearchClient) *WebSearch { return &WebSearch{client: client} }

func (s *WebSearch) Run(ctx context.Context, query string) (WebSearchResult, error) {
	return s.RunWithLimit(ctx, query, 0)
}

func (s *WebSearch) RunWithLimit(ctx context.Context, query string, limit int) (WebSearchResult, error) {
	query, err := normalizeSearchQuery(query)
	if err != nil {
		return WebSearchResult{}, err
	}
	if s == nil || s.client == nil {
		return WebSearchResult{Query: query, Note: "Web search is not configured."}, nil
	}
	var result WebSearchResult
	if limit > 0 {
		if lc, ok := s.client.(WebSearchLimitClient); ok {
			result, err = lc.SearchWithLimit(ctx, query, limit)
		} else {
			result, err = s.client.Search(ctx, query)
			if err == nil && len(result.Items) > limit {
				result.Items = result.Items[:limit]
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

func normalizeSearchQuery(query string) (string, error) {
	query = strings.TrimSpace(query)
	if query == "" || utf8.RuneCountInString(query) > maxSearchQueryRunes {
		return "", ErrInvalidSearchQuery
	}
	return query, nil
}
