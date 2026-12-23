package webfetch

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

	platformmetrics "github.com/red060324/XiaoLanHe/internal/platform/metrics"
)

const (
	defaultTavilyFetchBaseURL = "https://api.tavily.com"
	defaultTavilyFetchTimeout = 12 * time.Second
	maxTavilyExtractRespBytes = 4 << 20
	maxTavilyBatchURLs        = 2
)

type TavilyFetchConfig struct {
	BaseURL              string
	APIKey               string
	Timeout              time.Duration
	MinValidChars        int
	AllowLoopbackForTest bool
}

type TavilyFetcher struct {
	baseURL       string
	apiKey        string
	minValidChars int
	allowLoopback bool
	client        *http.Client
}

func NewTavilyFetcher(cfg TavilyFetchConfig) *TavilyFetcher {
	baseURL := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if baseURL == "" {
		baseURL = defaultTavilyFetchBaseURL
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = defaultTavilyFetchTimeout
	}
	minValid := cfg.MinValidChars
	if minValid <= 0 {
		minValid = 120
	}
	return &TavilyFetcher{
		baseURL:       baseURL,
		apiKey:        strings.TrimSpace(cfg.APIKey),
		minValidChars: minValid,
		allowLoopback: cfg.AllowLoopbackForTest,
		client:        &http.Client{Timeout: timeout},
	}
}

func (f *TavilyFetcher) Name() string { return "tavily" }

func (f *TavilyFetcher) Fetch(ctx context.Context, rawURL string) (page PageContent, err error) {
	defer func() {
		outcome := "ok"
		if err != nil {
			switch {
			case errors.Is(err, ErrBlockedURL):
				outcome = "ssrf_blocked"
			case errors.Is(err, ErrInsufficientContent):
				outcome = "empty_shell"
			default:
				outcome = "error"
			}
		}
		platformmetrics.Default().RecordWebFetch(f.Name(), outcome)
	}()
	if f.apiKey == "" {
		return PageContent{}, errors.New("tavily extract API key is not configured")
	}
	parsed, _, err := ValidatePublicURL(ctx, rawURL, nil, f.allowLoopback)
	if err != nil {
		return PageContent{}, err
	}
	cleanURL := parsed.String()

	encoded, err := json.Marshal(map[string]any{
		"urls":   []string{cleanURL},
		"format": "markdown",
	})
	if err != nil {
		return PageContent{}, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, f.baseURL+"/extract", bytes.NewReader(encoded))
	if err != nil {
		return PageContent{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+f.apiKey)

	resp, err := f.client.Do(req)
	if err != nil {
		return PageContent{}, fmt.Errorf("tavily extract request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxTavilyExtractRespBytes+1))
	if err != nil {
		return PageContent{}, fmt.Errorf("read tavily extract response: %w", err)
	}
	if len(body) > maxTavilyExtractRespBytes {
		return PageContent{}, fmt.Errorf("tavily extract response exceeds %d bytes", maxTavilyExtractRespBytes)
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return PageContent{}, fmt.Errorf("tavily extract HTTP %d", resp.StatusCode)
	}

	var payload struct {
		Results []struct {
			URL        string `json:"url"`
			RawContent string `json:"raw_content"`
		} `json:"results"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return PageContent{}, fmt.Errorf("decode tavily extract response: %w", err)
	}
	if len(payload.Results) == 0 {
		return PageContent{}, ErrInsufficientContent
	}
	markdown := normalizeMarkdownWhitespace(payload.Results[0].RawContent)
	title := firstHeadingOrHost(markdown, parsed.Hostname())
	if isAntiBotOrJSShell(title, markdown) || utf8.RuneCountInString(markdown) < f.minValidChars {
		return PageContent{}, ErrInsufficientContent
	}
	return PageContent{
		URL:      cleanURL,
		Title:    title,
		Markdown: markdown,
		Provider: f.Name(),
	}, nil
}

// FetchBatch extracts up to 2 validated public URLs in a single Tavily /extract
// request. Each URL is independently SSRF-validated (fail-closed per URL); valid
// results are matched back to caller URLs across normalization and same-host 301
// redirects, supporting partial success while rejecting anti-bot/empty shells.
func (f *TavilyFetcher) FetchBatch(ctx context.Context, rawURLs []string) (map[string]PageContent, error) {
	if f.apiKey == "" {
		platformmetrics.Default().RecordWebFetch(f.Name(), "error")
		return nil, errors.New("tavily extract API key is not configured")
	}
	if len(rawURLs) == 0 {
		platformmetrics.Default().RecordWebFetch(f.Name(), "empty_shell")
		return nil, ErrInsufficientContent
	}

	type batchEntry struct {
		cleanURL     string
		host         string
		normKey      string
		normNoWWWKey string
		strippedHost string
		origURLs     []string
	}

	entries := make([]batchEntry, 0, min(len(rawURLs), maxTavilyBatchURLs))
	entryByClean := make(map[string]int, min(len(rawURLs), maxTavilyBatchURLs))
	blockedCount := 0
	for _, raw := range rawURLs {
		parsed, _, err := ValidatePublicURL(ctx, raw, nil, f.allowLoopback)
		if err != nil {
			blockedCount++
			platformmetrics.Default().RecordWebFetch(f.Name(), "ssrf_blocked")
			continue
		}
		cleanURL := parsed.String()
		if idx, exists := entryByClean[cleanURL]; exists {
			entries[idx].origURLs = append(entries[idx].origURLs, raw)
			continue
		}
		if len(entries) >= maxTavilyBatchURLs {
			continue
		}
		normKey, normNoWWW, strippedHost := normalizeExtractMatchKeys(parsed)
		entryByClean[cleanURL] = len(entries)
		entries = append(entries, batchEntry{
			cleanURL:     cleanURL,
			host:         parsed.Hostname(),
			normKey:      normKey,
			normNoWWWKey: normNoWWW,
			strippedHost: strippedHost,
			origURLs:     []string{raw},
		})
	}
	if len(entries) == 0 {
		if blockedCount > 0 {
			return nil, ErrBlockedURL
		}
		platformmetrics.Default().RecordWebFetch(f.Name(), "empty_shell")
		return nil, ErrInsufficientContent
	}

	reqURLs := make([]string, len(entries))
	for i, e := range entries {
		reqURLs[i] = e.cleanURL
	}
	encoded, err := json.Marshal(map[string]any{
		"urls":   reqURLs,
		"format": "markdown",
	})
	if err != nil {
		platformmetrics.Default().RecordWebFetch(f.Name(), "error")
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, f.baseURL+"/extract", bytes.NewReader(encoded))
	if err != nil {
		platformmetrics.Default().RecordWebFetch(f.Name(), "error")
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+f.apiKey)

	resp, err := f.client.Do(req)
	if err != nil {
		platformmetrics.Default().RecordWebFetch(f.Name(), "error")
		return nil, fmt.Errorf("tavily extract batch request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxTavilyExtractRespBytes+1))
	if err != nil {
		platformmetrics.Default().RecordWebFetch(f.Name(), "error")
		return nil, fmt.Errorf("read tavily extract batch response: %w", err)
	}
	if len(body) > maxTavilyExtractRespBytes {
		platformmetrics.Default().RecordWebFetch(f.Name(), "error")
		return nil, fmt.Errorf("tavily extract batch response exceeds %d bytes", maxTavilyExtractRespBytes)
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		platformmetrics.Default().RecordWebFetch(f.Name(), "error")
		return nil, fmt.Errorf("tavily extract batch HTTP %d", resp.StatusCode)
	}

	var payload struct {
		Results []struct {
			URL        string `json:"url"`
			RawContent string `json:"raw_content"`
		} `json:"results"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		platformmetrics.Default().RecordWebFetch(f.Name(), "error")
		return nil, fmt.Errorf("decode tavily extract batch response: %w", err)
	}

	type extractedItem struct {
		rawURL       string
		host         string
		normKey      string
		normNoWWWKey string
		strippedHost string
		markdown     string
		matched      bool
	}
	validItems := make([]extractedItem, 0, len(payload.Results))
	for _, r := range payload.Results {
		markdown := normalizeMarkdownWhitespace(r.RawContent)
		parsedRes, _ := url.Parse(strings.TrimSpace(r.URL))
		resHost := ""
		normKey, normNoWWW, strippedHost := "", "", ""
		if parsedRes != nil {
			resHost = parsedRes.Hostname()
			normKey, normNoWWW, strippedHost = normalizeExtractMatchKeys(parsedRes)
		}
		title := firstHeadingOrHost(markdown, resHost)
		if isAntiBotOrJSShell(title, markdown) || utf8.RuneCountInString(markdown) < f.minValidChars {
			continue
		}
		validItems = append(validItems, extractedItem{
			rawURL:       strings.TrimSpace(r.URL),
			host:         resHost,
			normKey:      normKey,
			normNoWWWKey: normNoWWW,
			strippedHost: strippedHost,
			markdown:     markdown,
		})
	}

	matchedEntry := make([]int, len(entries))
	for i := range matchedEntry {
		matchedEntry[i] = -1
	}

	// Tier 1: exact normalized scheme + lowercase host + trimmed path + query.
	for ei, e := range entries {
		for ri := range validItems {
			if validItems[ri].matched {
				continue
			}
			if e.normKey != "" && e.normKey == validItems[ri].normKey {
				matchedEntry[ei] = ri
				validItems[ri].matched = true
				break
			}
		}
	}

	// Tier 2: same normalized key with www. prefix stripped.
	for ei, e := range entries {
		if matchedEntry[ei] >= 0 {
			continue
		}
		for ri := range validItems {
			if validItems[ri].matched {
				continue
			}
			if e.normNoWWWKey != "" && e.normNoWWWKey == validItems[ri].normNoWWWKey {
				matchedEntry[ei] = ri
				validItems[ri].matched = true
				break
			}
		}
	}

	// Tier 3: safe same-host redirect fallback (handles HTTP 301 locale/path
	// redirects such as ea.com/games/... -> ea.com/en-us/games/...) plus
	// single-request single-result fallback.
	for ei, e := range entries {
		if matchedEntry[ei] >= 0 || e.strippedHost == "" {
			continue
		}
		candidateIdx := -1
		ambiguous := false
		for ri := range validItems {
			if validItems[ri].matched {
				continue
			}
			if sameExtractHost(e.strippedHost, validItems[ri].strippedHost) {
				if candidateIdx >= 0 {
					ambiguous = true
					break
				}
				candidateIdx = ri
			}
		}
		if candidateIdx >= 0 && !ambiguous {
			// Ensure no other unmatched entry shares the same host.
			otherEntrySameHost := false
			for ej, other := range entries {
				if ej == ei || matchedEntry[ej] >= 0 {
					continue
				}
				if sameExtractHost(e.strippedHost, other.strippedHost) {
					otherEntrySameHost = true
					break
				}
			}
			if !otherEntrySameHost {
				matchedEntry[ei] = candidateIdx
				validItems[candidateIdx].matched = true
			}
		}
	}
	if len(entries) == 1 && matchedEntry[0] < 0 && len(validItems) == 1 && !validItems[0].matched {
		matchedEntry[0] = 0
		validItems[0].matched = true
	}

	out := make(map[string]PageContent, len(entries))
	for ei, e := range entries {
		ri := matchedEntry[ei]
		if ri < 0 {
			continue
		}
		item := validItems[ri]
		page := PageContent{
			URL:      e.cleanURL,
			Title:    firstHeadingOrHost(item.markdown, e.host),
			Markdown: item.markdown,
			Provider: f.Name(),
		}
		for _, orig := range e.origURLs {
			out[orig] = page
		}
	}

	if len(out) == 0 {
		platformmetrics.Default().RecordWebFetch(f.Name(), "empty_shell")
		return nil, ErrInsufficientContent
	}
	platformmetrics.Default().RecordWebFetch(f.Name(), "ok")
	return out, nil
}

func normalizeExtractMatchKeys(parsed *url.URL) (normKey, normNoWWWKey, strippedHost string) {
	if parsed == nil {
		return "", "", ""
	}
	scheme := strings.ToLower(strings.TrimSpace(parsed.Scheme))
	host := strings.ToLower(strings.TrimSpace(parsed.Hostname()))
	strippedHost = strings.TrimPrefix(host, "www.")
	port := parsed.Port()
	if (scheme == "http" && port == "80") || (scheme == "https" && port == "443") {
		port = ""
	}
	hostPart := host
	noWWWHostPart := strippedHost
	if port != "" {
		hostPart += ":" + port
		noWWWHostPart += ":" + port
	}
	path := strings.TrimRight(parsed.Path, "/")
	query := parsed.RawQuery
	if query != "" {
		query = "?" + query
	}
	normKey = scheme + "://" + hostPart + path + query
	normNoWWWKey = scheme + "://" + noWWWHostPart + path + query
	return normKey, normNoWWWKey, noWWWHostPart
}

func sameExtractHost(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	return a == b || strings.HasSuffix(a, "."+b) || strings.HasSuffix(b, "."+a)
}

func firstHeadingOrHost(markdown, host string) string {
	for _, line := range strings.Split(markdown, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "#") {
			title := strings.TrimSpace(strings.TrimLeft(trimmed, "#"))
			if title != "" {
				return title
			}
		}
	}
	return strings.TrimPrefix(strings.ToLower(strings.TrimSpace(host)), "www.")
}
