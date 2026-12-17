package websearch

import (
	"bytes"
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

const (
	tavilyProviderName       = "tavily"
	defaultTavilyBaseURL     = "https://api.tavily.com"
	defaultTavilySearchDepth = "basic"
	defaultTavilyTimeout     = 10 * time.Second
	maxTavilyResponseBytes   = 2 << 20
)

type TavilyConfig struct {
	Enabled     bool
	BaseURL     string
	APIKey      string
	SearchDepth string
	Timeout     time.Duration
	MaxResults  int
}

type TavilySearch struct {
	enabled     bool
	baseURL     string
	apiKey      string
	searchDepth string
	maxResults  int
	client      *http.Client
}

func NewTavilySearch(cfg TavilyConfig) *TavilySearch {
	baseURL := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if baseURL == "" {
		baseURL = defaultTavilyBaseURL
	}
	depth := strings.ToLower(strings.TrimSpace(cfg.SearchDepth))
	if depth != "basic" && depth != "advanced" && depth != "fast" && depth != "ultra-fast" {
		depth = defaultTavilySearchDepth
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = defaultTavilyTimeout
	}
	maxResults := cfg.MaxResults
	if maxResults <= 0 {
		maxResults = 5
	}
	return &TavilySearch{
		enabled:     cfg.Enabled,
		baseURL:     baseURL,
		apiKey:      strings.TrimSpace(cfg.APIKey),
		searchDepth: depth,
		maxResults:  maxResults,
		client:      &http.Client{Timeout: timeout},
	}
}

func (t *TavilySearch) Search(ctx context.Context, query string) (usecase.WebSearchResult, error) {
	return t.SearchWithLimit(ctx, query, t.maxResults)
}

func (t *TavilySearch) SearchWithLimit(ctx context.Context, query string, limit int) (usecase.WebSearchResult, error) {
	if !t.enabled {
		return usecase.WebSearchResult{Provider: tavilyProviderName, Query: query, Note: "Web search is disabled in the current profile."}, nil
	}
	if t.apiKey == "" {
		return usecase.WebSearchResult{}, errors.New("tavily search API key is not configured")
	}
	if limit <= 0 {
		limit = t.maxResults
	}
	if limit > 20 {
		limit = 20
	}

	reqPayload := map[string]any{
		"query":        strings.TrimSpace(query),
		"search_depth": t.searchDepth,
		"max_results":  limit,
	}
	encoded, err := json.Marshal(reqPayload)
	if err != nil {
		return usecase.WebSearchResult{}, fmt.Errorf("encode %s search request: %w", tavilyProviderName, err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.baseURL+"/search", bytes.NewReader(encoded))
	if err != nil {
		return usecase.WebSearchResult{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+t.apiKey)

	resp, err := t.client.Do(req)
	if err != nil {
		return usecase.WebSearchResult{}, fmt.Errorf("search with %s: %w", tavilyProviderName, err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxTavilyResponseBytes+1))
	if err != nil {
		return usecase.WebSearchResult{}, fmt.Errorf("read %s response: %w", tavilyProviderName, err)
	}
	if len(body) > maxTavilyResponseBytes {
		return usecase.WebSearchResult{}, fmt.Errorf("%s response exceeds %d bytes", tavilyProviderName, maxTavilyResponseBytes)
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return usecase.WebSearchResult{}, fmt.Errorf("search with %s: HTTP %d", tavilyProviderName, resp.StatusCode)
	}

	var payload struct {
		Results []struct {
			Title         string  `json:"title"`
			URL           string  `json:"url"`
			Content       string  `json:"content"`
			Score         float64 `json:"score"`
			PublishedDate string  `json:"published_date"`
		} `json:"results"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return usecase.WebSearchResult{}, fmt.Errorf("decode %s response: %w", tavilyProviderName, err)
	}

	items := make([]usecase.WebSearchItem, 0, min(limit, len(payload.Results)))
	seen := make(map[string]bool, limit)
	for _, r := range payload.Results {
		cleanURL := strings.TrimSpace(r.URL)
		if cleanURL == "" || seen[cleanURL] {
			continue
		}
		parsed, parseErr := url.Parse(cleanURL)
		if parseErr != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			continue
		}
		seen[cleanURL] = true
		host := strings.TrimPrefix(strings.ToLower(parsed.Hostname()), "www.")
		title := strings.TrimSpace(r.Title)
		if title == "" {
			title = host
		}
		items = append(items, usecase.WebSearchItem{
			Title:       title,
			URL:         cleanURL,
			Snippet:     strings.TrimSpace(r.Content),
			SiteName:    host,
			PublishedAt: strings.TrimSpace(r.PublishedDate),
			Source:      tavilyProviderName,
		})
		if len(items) >= limit {
			break
		}
	}

	note := fmt.Sprintf("Tavily returned %d results.", len(items))
	if len(items) == 0 {
		note = "Tavily returned no results."
	}
	return usecase.WebSearchResult{
		Enabled:  true,
		Provider: tavilyProviderName,
		Query:    query,
		Items:    items,
		Note:     note,
	}, nil
}
