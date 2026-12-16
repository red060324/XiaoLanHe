package webfetch

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	platformmetrics "github.com/red060324/XiaoLanHe/internal/platform/metrics"
)

const (
	arkFetchProviderName = "ark"
	defaultArkBaseURL    = "https://ark.cn-beijing.volces.com/api/v3"
	defaultArkModel      = "doubao-seed-2-1-lite-260915"
	maxArkFetchBytes     = 4 << 20
)

type ArkFetchConfig struct {
	BaseURL              string
	APIKey               string
	Model                string
	Timeout              time.Duration
	MinValidChars        int
	Resolver             Resolver
	AllowLoopbackForTest bool
}

type ArkFetcher struct {
	baseURL              string
	apiKey               string
	model                string
	minValidChars        int
	resolver             Resolver
	allowLoopbackForTest bool
	client               *http.Client
}

func NewArkFetcher(cfg ArkFetchConfig) *ArkFetcher {
	baseURL := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if baseURL == "" {
		baseURL = defaultArkBaseURL
	}
	model := strings.TrimSpace(cfg.Model)
	if model == "" {
		model = defaultArkModel
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 8 * time.Second
	}
	minChars := cfg.MinValidChars
	if minChars <= 0 {
		minChars = 120
	}
	return &ArkFetcher{
		baseURL:              baseURL,
		apiKey:               strings.TrimSpace(cfg.APIKey),
		model:                model,
		minValidChars:        minChars,
		resolver:             cfg.Resolver,
		allowLoopbackForTest: cfg.AllowLoopbackForTest,
		client:               &http.Client{Timeout: timeout},
	}
}

func (a *ArkFetcher) Fetch(ctx context.Context, targetURL string) (PageContent, error) {
	parsed, _, err := ValidatePublicURL(ctx, targetURL, a.resolver, a.allowLoopbackForTest)
	if err != nil {
		return PageContent{}, err
	}
	if a.apiKey == "" {
		return PageContent{}, fmt.Errorf("%w: ark api key not configured", ErrFetchUnavailable)
	}

	prompt := fmt.Sprintf(
		"请抓取并读取以下网页的正文内容，保留原始章节标题、关键事实、步骤与 Markdown 表格，剔除导航和广告，直接输出干净的 Markdown 正文（不要编造任何未出现在该网页的内容）：\n%s",
		parsed.String(),
	)
	payload := map[string]any{
		"model": a.model,
		"store": false,
		"reasoning": map[string]any{
			"effort": "minimal",
		},
		"tools": []map[string]any{
			{"type": "web_fetch"},
		},
		"input": []map[string]any{
			{
				"role": "user",
				"content": []map[string]any{
					{
						"type": "input_text",
						"text": prompt,
					},
				},
			},
		},
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return PageContent{}, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.baseURL+"/responses", bytes.NewReader(encoded))
	if err != nil {
		return PageContent{}, err
	}
	req.Header.Set("Authorization", "Bearer "+a.apiKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := a.client.Do(req)
	if err != nil {
		platformmetrics.Default().RecordWebFetch(arkFetchProviderName, "error")
		return PageContent{}, fmt.Errorf("%w: %v", ErrFetchUnavailable, err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxArkFetchBytes+1))
	if err != nil || len(body) > maxArkFetchBytes {
		platformmetrics.Default().RecordWebFetch(arkFetchProviderName, "error")
		return PageContent{}, ErrFetchUnavailable
	}

	var raw struct {
		Error *struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
		Output []struct {
			Type    string `json:"type"`
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		} `json:"output"`
	}
	if err := json.Unmarshal(body, &raw); err == nil && raw.Error != nil && (raw.Error.Code != "" || raw.Error.Message != "") {
		platformmetrics.Default().RecordWebFetch(arkFetchProviderName, "error")
		return PageContent{}, fmt.Errorf("%w: ark (%s) %s", ErrFetchUnavailable, raw.Error.Code, raw.Error.Message)
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		platformmetrics.Default().RecordWebFetch(arkFetchProviderName, "error")
		return PageContent{}, fmt.Errorf("%w: HTTP %d", ErrFetchUnavailable, resp.StatusCode)
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		platformmetrics.Default().RecordWebFetch(arkFetchProviderName, "error")
		return PageContent{}, ErrFetchUnavailable
	}

	var parts []string
	for _, out := range raw.Output {
		if out.Type != "" && out.Type != "message" {
			continue
		}
		for _, c := range out.Content {
			if c.Type != "" && c.Type != "output_text" {
				continue
			}
			if strings.TrimSpace(c.Text) != "" {
				parts = append(parts, strings.TrimSpace(c.Text))
			}
		}
	}
	markdown := normalizeMarkdownWhitespace(strings.Join(parts, "\n\n"))
	if utf8.RuneCountInString(markdown) < a.minValidChars || isAntiBotOrJSShell("", markdown) {
		platformmetrics.Default().RecordWebFetch(arkFetchProviderName, "empty_shell")
		return PageContent{}, ErrInsufficientContent
	}

	platformmetrics.Default().RecordWebFetch(arkFetchProviderName, "ok")
	return PageContent{
		URL:      parsed.String(),
		Markdown: markdown,
		Provider: arkFetchProviderName,
	}, nil
}
