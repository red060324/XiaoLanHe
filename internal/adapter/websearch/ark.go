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
	arkProviderName     = "ark"
	defaultArkBaseURL   = "https://ark.cn-beijing.volces.com/api/v3"
	defaultArkModel     = "doubao-seed-2-1-lite-260915"
	maxArkResponseBytes = 2 << 20
)

type ArkConfig struct {
	Enabled    bool
	BaseURL    string
	APIKey     string
	Model      string
	Timeout    time.Duration
	MaxResults int
}

type ArkSearch struct {
	enabled    bool
	baseURL    string
	apiKey     string
	model      string
	maxResults int
	client     *http.Client
}

func NewArkSearch(cfg ArkConfig) *ArkSearch {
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
		timeout = 5 * time.Second
	}
	maxResults := cfg.MaxResults
	if maxResults <= 0 {
		maxResults = 5
	}
	return &ArkSearch{
		enabled:    cfg.Enabled,
		baseURL:    baseURL,
		apiKey:     strings.TrimSpace(cfg.APIKey),
		model:      model,
		maxResults: maxResults,
		client:     &http.Client{Timeout: timeout},
	}
}

func (a *ArkSearch) Search(ctx context.Context, query string) (usecase.WebSearchResult, error) {
	return a.SearchWithLimit(ctx, query, a.maxResults)
}

func (a *ArkSearch) SearchWithLimit(ctx context.Context, query string, limit int) (usecase.WebSearchResult, error) {
	if !a.enabled {
		return usecase.WebSearchResult{Provider: arkProviderName, Query: query, Note: "Web search is disabled in the current profile."}, nil
	}
	if a.apiKey == "" {
		return usecase.WebSearchResult{}, errors.New("ark api key is not configured")
	}
	if limit <= 0 {
		limit = a.maxResults
	}

	prompt := fmt.Sprintf(
		"请使用联网搜索查询：%s\n要求：\n1. 仅基于真实检索到的网页，最多返回 %d 条高相关权威结果（优先官方商店、官网、Wiki 与主流媒体）；\n2. summary 需保留具体数字、价格币种、版本号与日期（150-350字），且 summary 与 title 内部如需使用引号请一律改用中文书名号或直角引号「」，避免未转义英文双引号破坏 JSON；\n3. 仅输出严格 JSON 对象，不要输出代码块或解释：{\"results\":[{\"title\":\"网页标题\",\"url\":\"网页完整URL\",\"summary\":\"核心事实与数据摘要\",\"publishedAt\":\"发布时间或空字符串\"}]}",
		query,
		limit,
	)

	reqBody := map[string]any{
		"model": a.model,
		"store": false,
		"reasoning": map[string]any{
			"effort": "minimal",
		},
		"tools": []map[string]any{
			{
				"type":        "web_search",
				"max_keyword": 2,
			},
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
	encoded, err := json.Marshal(reqBody)
	if err != nil {
		return usecase.WebSearchResult{}, fmt.Errorf("encode ark request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.baseURL+"/responses", bytes.NewReader(encoded))
	if err != nil {
		return usecase.WebSearchResult{}, err
	}
	req.Header.Set("Authorization", "Bearer "+a.apiKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := a.client.Do(req)
	if err != nil {
		return usecase.WebSearchResult{}, fmt.Errorf("search with %s: %w", arkProviderName, err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxArkResponseBytes+1))
	if err != nil {
		return usecase.WebSearchResult{}, fmt.Errorf("read %s response: %w", arkProviderName, err)
	}
	if len(body) > maxArkResponseBytes {
		return usecase.WebSearchResult{}, fmt.Errorf("%s response exceeds %d bytes", arkProviderName, maxArkResponseBytes)
	}

	var raw struct {
		Error *struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
		Output []struct {
			Type    string `json:"type"`
			Content []struct {
				Type        string `json:"type"`
				Text        string `json:"text"`
				Annotations []struct {
					Type  string `json:"type"`
					Title string `json:"title"`
					URL   string `json:"url"`
				} `json:"annotations"`
			} `json:"content"`
		} `json:"output"`
	}
	if err := json.Unmarshal(body, &raw); err == nil && raw.Error != nil && (raw.Error.Code != "" || raw.Error.Message != "") {
		return usecase.WebSearchResult{}, fmt.Errorf("ark search api error (%s): %s", raw.Error.Code, raw.Error.Message)
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return usecase.WebSearchResult{}, fmt.Errorf("search with %s: HTTP %d", arkProviderName, resp.StatusCode)
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return usecase.WebSearchResult{}, fmt.Errorf("decode %s response: %w", arkProviderName, err)
	}

	type annotationMeta struct {
		Title string
		URL   string
	}
	var annotations []annotationMeta
	annotationSet := make(map[string]annotationMeta)
	var textParts []string

	for _, out := range raw.Output {
		for _, c := range out.Content {
			if strings.TrimSpace(c.Text) != "" {
				textParts = append(textParts, c.Text)
			}
			for _, ann := range c.Annotations {
				if ann.Type != "" && ann.Type != "url_citation" {
					continue
				}
				cleanURL := normalizeHTTPURL(ann.URL)
				if cleanURL == "" {
					continue
				}
				meta := annotationMeta{Title: strings.TrimSpace(ann.Title), URL: cleanURL}
				if _, exists := annotationSet[cleanURL]; !exists {
					annotationSet[cleanURL] = meta
					annotations = append(annotations, meta)
				}
			}
		}
	}

	fullText := strings.TrimSpace(strings.Join(textParts, "\n"))
	structuredByURL, structuredOrder := parseStructuredArkItems(fullText)

	items := make([]usecase.WebSearchItem, 0, limit)
	seen := make(map[string]bool, limit)

	addItem := func(title, rawURL, summary, publishedAt string) {
		if len(items) >= limit {
			return
		}
		cleanURL := normalizeHTTPURL(rawURL)
		if cleanURL == "" || seen[cleanURL] {
			return
		}
		// When official url_citation annotations exist, strictly ground URLs to them
		// so the model cannot fabricate unretrieved URLs.
		if len(annotationSet) > 0 {
			ann, ok := annotationSet[cleanURL]
			if !ok {
				return
			}
			if title == "" {
				title = ann.Title
			}
		}
		parsed, _ := url.Parse(cleanURL)
		siteName := strings.TrimPrefix(strings.ToLower(parsed.Hostname()), "www.")
		if title == "" {
			title = siteName
		}
		summary = strings.TrimSpace(summary)
		snippet := truncateRunes(summary, 240)
		seen[cleanURL] = true
		items = append(items, usecase.WebSearchItem{
			Title:       title,
			URL:         cleanURL,
			Snippet:     snippet,
			Summary:     summary,
			SiteName:    siteName,
			PublishedAt: strings.TrimSpace(publishedAt),
			Source:      arkProviderName,
		})
	}

	for _, item := range structuredOrder {
		addItem(item.Title, item.URL, item.Summary, item.PublishedAt)
	}
	fallbackExcerpt := truncateRunes(stripJSONBlock(fullText), 600)
	for _, ann := range annotations {
		if existing, ok := structuredByURL[ann.URL]; ok {
			addItem(firstText(existing.Title, ann.Title), ann.URL, existing.Summary, existing.PublishedAt)
		} else {
			addItem(ann.Title, ann.URL, fallbackExcerpt, "")
		}
	}

	note := fmt.Sprintf("Volcengine Ark returned %d results.", len(items))
	if len(items) == 0 {
		note = "Volcengine Ark returned no results."
	}
	return usecase.WebSearchResult{
		Enabled:  true,
		Provider: arkProviderName,
		Query:    query,
		Items:    items,
		Note:     note,
	}, nil
}

type structuredArkResult struct {
	Title       string `json:"title"`
	URL         string `json:"url"`
	Summary     string `json:"summary"`
	Snippet     string `json:"snippet"`
	PublishedAt string `json:"publishedAt"`
}

func parseStructuredArkItems(text string) (map[string]structuredArkResult, []structuredArkResult) {
	byURL := make(map[string]structuredArkResult)
	if text == "" {
		return byURL, nil
	}
	candidate := extractFirstJSONObject(text)
	if candidate == "" {
		return byURL, nil
	}
	var wrapper struct {
		Results []structuredArkResult `json:"results"`
	}
	if err := json.Unmarshal([]byte(candidate), &wrapper); err != nil {
		return byURL, nil
	}
	order := make([]structuredArkResult, 0, len(wrapper.Results))
	for _, r := range wrapper.Results {
		cleanURL := normalizeHTTPURL(r.URL)
		if cleanURL == "" {
			continue
		}
		r.URL = cleanURL
		if strings.TrimSpace(r.Summary) == "" {
			r.Summary = strings.TrimSpace(r.Snippet)
		}
		byURL[cleanURL] = r
		order = append(order, r)
	}
	return byURL, order
}

func extractFirstJSONObject(text string) string {
	start := strings.IndexByte(text, '{')
	end := strings.LastIndexByte(text, '}')
	if start >= 0 && end > start {
		return text[start : end+1]
	}
	return ""
}

func stripJSONBlock(text string) string {
	trimmed := strings.TrimSpace(text)
	if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "{") {
		return ""
	}
	return trimmed
}

func normalizeHTTPURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	parsed, err := url.Parse(raw)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.User != nil {
		return ""
	}
	return parsed.String()
}

func truncateRunes(value string, maxRunes int) string {
	value = strings.TrimSpace(value)
	if maxRunes <= 0 || utf8.RuneCountInString(value) <= maxRunes {
		return value
	}
	runes := []rune(value)
	return strings.TrimSpace(string(runes[:maxRunes])) + "..."
}
