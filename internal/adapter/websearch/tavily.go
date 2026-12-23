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
	"unicode/utf8"

	"github.com/red060324/XiaoLanHe/internal/usecase"
)

const (
	tavilyProviderName         = "tavily"
	defaultTavilyBaseURL       = "https://api.tavily.com"
	defaultTavilySearchDepth   = "basic"
	defaultTavilyTimeout       = 10 * time.Second
	maxTavilyResponseBytes     = 4 << 20
	tavilyRawContentMinRunes   = 250
	tavilyRawContentMaxRunes   = 2500
	tavilyAntiBotCheckMaxRunes = 800
	defaultTavilyMaxResults    = 8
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
		maxResults = defaultTavilyMaxResults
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
	return t.SearchWithOptions(ctx, query, usecase.WebSearchOptions{Limit: t.maxResults})
}

func (t *TavilySearch) SearchWithLimit(ctx context.Context, query string, limit int) (usecase.WebSearchResult, error) {
	return t.SearchWithOptions(ctx, query, usecase.WebSearchOptions{Limit: limit})
}

func (t *TavilySearch) SearchWithOptions(ctx context.Context, query string, opts usecase.WebSearchOptions) (usecase.WebSearchResult, error) {
	if !t.enabled {
		return usecase.WebSearchResult{Provider: tavilyProviderName, Query: query, Note: "Web search is disabled in the current profile."}, nil
	}
	if t.apiKey == "" {
		return usecase.WebSearchResult{}, errors.New("tavily search API key is not configured")
	}
	limit := opts.Limit
	if limit <= 0 {
		limit = t.maxResults
	}
	if limit > 20 {
		limit = 20
	}
	freshness := usecase.NormalizeSearchFreshness(opts.Freshness)
	if freshness != "recent" {
		return t.searchOnce(ctx, query, limit, "", opts.IncludeRawContent)
	}

	res, err := t.searchOnce(ctx, query, limit, "month", opts.IncludeRawContent)
	if err != nil {
		return usecase.WebSearchResult{}, err
	}
	if errors.Is(ctx.Err(), context.Canceled) {
		return usecase.WebSearchResult{}, ctx.Err()
	}
	if len(res.Items) >= 2 || ctx.Err() != nil {
		return res, nil
	}
	// Sparse recent hits (< 2): widen once to "year" within the remaining ctx deadline.
	widened, widenErr := t.searchOnce(ctx, query, limit, "year", opts.IncludeRawContent)
	if widenErr != nil {
		if errors.Is(ctx.Err(), context.Canceled) {
			return usecase.WebSearchResult{}, ctx.Err()
		}
		// Preserve Call-1 HTTP 200 items and never trigger FallbackSearch failover.
		return res, nil
	}
	res.Items = mergeWebSearchItems(res.Items, widened.Items, limit)
	if len(res.Items) == 0 {
		res.Note = "Tavily returned no results."
	} else {
		res.Note = fmt.Sprintf("Tavily returned %d results.", len(res.Items))
	}
	return res, nil
}

func (t *TavilySearch) searchOnce(ctx context.Context, query string, limit int, timeRange string, includeRawContent bool) (usecase.WebSearchResult, error) {
	reqPayload := map[string]any{
		"query":        strings.TrimSpace(query),
		"search_depth": t.searchDepth,
		"max_results":  limit,
	}
	if timeRange != "" {
		reqPayload["time_range"] = timeRange
	}
	if includeRawContent {
		reqPayload["include_raw_content"] = "markdown"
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
		if includeRawContent && ctx.Err() == nil {
			// Oversized response with markdown raw_content: close body first and
			// retry once without include_raw_content instead of failing over to SearXNG.
			_ = resp.Body.Close()
			return t.searchOnce(ctx, query, limit, timeRange, false)
		}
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
			RawContent    string  `json:"raw_content"`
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
		rawContent := ""
		if includeRawContent {
			rawContent = sanitizeTavilyRawContent(title, r.RawContent)
		}
		items = append(items, usecase.WebSearchItem{
			Title:       title,
			URL:         cleanURL,
			Snippet:     strings.TrimSpace(r.Content),
			RawContent:  rawContent,
			SiteName:    host,
			PublishedAt: strings.TrimSpace(r.PublishedDate),
			Source:      tavilyProviderName,
			Score:       clampSearchScore(r.Score),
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

var tavilyAntiBotPhrases = []string{
	"enable javascript and cookies to continue",
	"just a moment...",
	"checking your browser before accessing",
	"attention required! | cloudflare",
	"please turn javascript on and reload the page",
	"verify you are human",
	"access denied - sucuri website firewall",
}

func sanitizeTavilyRawContent(title, raw string) string {
	normalized := normalizeSearchRawWhitespace(raw)
	runeCount := utf8.RuneCountInString(normalized)
	if runeCount < tavilyRawContentMinRunes {
		return ""
	}
	if runeCount < tavilyAntiBotCheckMaxRunes {
		combined := strings.ToLower(title + "\n" + normalized)
		for _, phrase := range tavilyAntiBotPhrases {
			if strings.Contains(combined, phrase) {
				return ""
			}
		}
	}
	if runeCount <= tavilyRawContentMaxRunes {
		return normalized
	}
	runes := []rune(normalized)
	cut := string(runes[:tavilyRawContentMaxRunes-2])
	if idx := strings.LastIndex(cut, "\n\n"); idx > len(cut)/2 {
		return strings.TrimSpace(cut[:idx]) + "\n…"
	}
	if idx := strings.LastIndexByte(cut, '\n'); idx > len(cut)/2 {
		return strings.TrimSpace(cut[:idx]) + "\n…"
	}
	return strings.TrimSpace(string(runes[:tavilyRawContentMaxRunes-1])) + "…"
}

func normalizeSearchRawWhitespace(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	lines := strings.Split(text, "\n")
	out := make([]string, 0, len(lines))
	blankRun := 0
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			blankRun++
			if blankRun <= 1 && len(out) > 0 {
				out = append(out, "")
			}
			continue
		}
		blankRun = 0
		out = append(out, strings.Join(strings.Fields(trimmed), " "))
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}

func clampSearchScore(score float64) float64 {
	if score < 0 {
		return 0
	}
	if score > 1 {
		return 1
	}
	return score
}

func mergeWebSearchItems(primary, extra []usecase.WebSearchItem, limit int) []usecase.WebSearchItem {
	if limit <= 0 {
		limit = len(primary) + len(extra)
	}
	out := make([]usecase.WebSearchItem, 0, min(limit, len(primary)+len(extra)))
	seen := make(map[string]bool, len(primary)+len(extra))
	appendUnique := func(src []usecase.WebSearchItem) {
		for _, item := range src {
			if len(out) >= limit {
				return
			}
			key := strings.TrimSpace(item.URL)
			if key == "" || seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, item)
		}
	}
	appendUnique(primary)
	appendUnique(extra)
	return out
}
