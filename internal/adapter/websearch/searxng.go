package websearch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/red060324/XiaoLanHe/internal/usecase"
)

type SearXNG struct {
	enabled    bool
	endpoint   string
	maxResults int
	client     *http.Client
}

const providerName = "searxng"
const maxResponseBytes = 1 << 20

const defaultSearXNGMaxResults = 8

func NewSearXNG(enabled bool, endpoint string, timeout time.Duration) *SearXNG {
	return NewSearXNGWithLimit(enabled, endpoint, timeout, defaultSearXNGMaxResults)
}

func NewSearXNGWithLimit(enabled bool, endpoint string, timeout time.Duration, maxResults int) *SearXNG {
	if maxResults <= 0 {
		maxResults = defaultSearXNGMaxResults
	}
	return &SearXNG{
		enabled:    enabled,
		endpoint:   strings.TrimRight(strings.TrimSpace(endpoint), "/"),
		maxResults: maxResults,
		client:     &http.Client{Timeout: timeout},
	}
}

func (s *SearXNG) Search(ctx context.Context, query string) (usecase.WebSearchResult, error) {
	return s.SearchWithOptions(ctx, query, usecase.WebSearchOptions{Limit: s.maxResults})
}

func (s *SearXNG) SearchWithLimit(ctx context.Context, query string, limit int) (usecase.WebSearchResult, error) {
	return s.SearchWithOptions(ctx, query, usecase.WebSearchOptions{Limit: limit})
}

func (s *SearXNG) SearchWithOptions(ctx context.Context, query string, opts usecase.WebSearchOptions) (usecase.WebSearchResult, error) {
	if !s.enabled {
		return usecase.WebSearchResult{Provider: providerName, Query: query, Note: "Web search is disabled in the current profile."}, nil
	}
	if s.endpoint == "" {
		return usecase.WebSearchResult{Enabled: true, Provider: providerName, Query: query, Note: "SearXNG endpoint is not configured."}, nil
	}
	limit := opts.Limit
	if limit <= 0 {
		limit = s.maxResults
	}
	freshness := usecase.NormalizeSearchFreshness(opts.Freshness)
	if freshness != "recent" {
		return s.searchOnce(ctx, query, limit, "")
	}
	res, err := s.searchOnce(ctx, query, limit, "month")
	if err != nil {
		return usecase.WebSearchResult{}, err
	}
	if errors.Is(ctx.Err(), context.Canceled) {
		return usecase.WebSearchResult{}, ctx.Err()
	}
	if len(res.Items) >= 2 || ctx.Err() != nil {
		return res, nil
	}
	widened, widenErr := s.searchOnce(ctx, query, limit, "year")
	if widenErr != nil {
		if errors.Is(ctx.Err(), context.Canceled) {
			return usecase.WebSearchResult{}, ctx.Err()
		}
		return res, nil
	}
	res.Items = mergeWebSearchItems(res.Items, widened.Items, limit)
	if len(res.Items) == 0 {
		res.Note = "SearXNG returned no results."
	} else {
		res.Note = fmt.Sprintf("SearXNG returned %d results.", len(res.Items))
	}
	return res, nil
}

func (s *SearXNG) searchOnce(ctx context.Context, query string, limit int, timeRange string) (usecase.WebSearchResult, error) {
	requestURL := s.endpoint + "/search?q=" + url.QueryEscape(query) + "&format=json&language=zh-CN"
	if timeRange != "" {
		requestURL += "&time_range=" + url.QueryEscape(timeRange)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, requestURL, nil)
	if err != nil {
		return usecase.WebSearchResult{}, err
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return usecase.WebSearchResult{}, fmt.Errorf("search with %s: %w", providerName, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return usecase.WebSearchResult{}, fmt.Errorf("search with %s: HTTP %d", providerName, resp.StatusCode)
	}
	var payload struct {
		Results []struct {
			Title         string `json:"title"`
			URL           string `json:"url"`
			Content       string `json:"content"`
			Engine        string `json:"engine"`
			PublishedDate string `json:"publishedDate"`
		} `json:"results"`
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return usecase.WebSearchResult{}, fmt.Errorf("read %s response: %w", providerName, err)
	}
	if len(body) > maxResponseBytes {
		return usecase.WebSearchResult{}, fmt.Errorf("%s response exceeds %d bytes", providerName, maxResponseBytes)
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return usecase.WebSearchResult{}, fmt.Errorf("decode %s response: %w", providerName, err)
	}
	items := make([]usecase.WebSearchItem, 0, limit)
	seen := make(map[string]bool, limit)
	for _, item := range payload.Results {
		cleanURL := strings.TrimSpace(item.URL)
		if cleanURL == "" || seen[cleanURL] {
			continue
		}
		parsed, parseErr := url.Parse(cleanURL)
		if parseErr != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			continue
		}
		seen[cleanURL] = true
		items = append(items, usecase.WebSearchItem{
			Title:       strings.TrimSpace(item.Title),
			URL:         cleanURL,
			Snippet:     strings.TrimSpace(item.Content),
			SiteName:    strings.TrimPrefix(strings.ToLower(parsed.Hostname()), "www."),
			PublishedAt: strings.TrimSpace(item.PublishedDate),
			Source:      firstText(item.Engine, providerName),
		})
		if len(items) >= limit {
			break
		}
	}
	note := fmt.Sprintf("SearXNG returned %d results.", len(items))
	if len(items) == 0 {
		note = "SearXNG returned no results."
	}
	return usecase.WebSearchResult{Enabled: true, Provider: providerName, Query: query, Items: items, Note: note}, nil
}

func firstText(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}
