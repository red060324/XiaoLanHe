package webfetch

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	platformmetrics "github.com/red060324/XiaoLanHe/internal/platform/metrics"
)

const (
	defaultTavilyFetchBaseURL = "https://api.tavily.com"
	defaultTavilyFetchTimeout = 12 * time.Second
	maxTavilyExtractRespBytes = 2 << 20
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
	if utf8.RuneCountInString(markdown) < f.minValidChars {
		return PageContent{}, ErrInsufficientContent
	}
	return PageContent{
		URL:      cleanURL,
		Title:    firstHeadingOrHost(markdown, parsed.Hostname()),
		Markdown: markdown,
		Provider: f.Name(),
	}, nil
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
