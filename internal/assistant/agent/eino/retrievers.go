package eino

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/red060324/XiaoLanHe/internal/adapter/webfetch"
	assistant "github.com/red060324/XiaoLanHe/internal/assistant/usecase"
	community "github.com/red060324/XiaoLanHe/internal/community/usecase"
	legacy "github.com/red060324/XiaoLanHe/internal/usecase"
)

type ForumAdapter struct {
	service *community.Service
}

func NewForumAdapter(service *community.Service) *ForumAdapter {
	return &ForumAdapter{service: service}
}

func (a *ForumAdapter) SearchForum(ctx context.Context, query string, limit int) ([]legacy.Evidence, error) {
	if a.service == nil {
		return nil, nil
	}
	if limit <= 0 {
		limit = 5
	}
	trimmed := truncateRunes(strings.TrimSpace(query), 100)
	if trimmed == "" {
		return nil, nil
	}

	seen := make(map[int64]bool, limit)
	items := make([]legacy.Evidence, 0, limit)
	appendPage := func(page community.PostPage) {
		for _, post := range page.Items {
			if seen[post.ID] || len(items) >= limit {
				continue
			}
			seen[post.ID] = true
			items = append(items, legacy.Evidence{
				Source:  "forum",
				Title:   post.Title,
				Content: truncateRunes(strings.TrimSpace(post.Content), 1200),
				URL:     fmt.Sprintf("/api/community/posts/%d", post.ID),
				Score:   0.7,
			})
		}
	}

	page, err := a.service.ListPosts(ctx, community.ListPostsInput{Query: trimmed, Limit: limit})
	if err != nil {
		return nil, err
	}
	appendPage(page)
	if len(items) >= limit {
		return items, nil
	}

	// Bounded fallback (<= 2 extra calls, total <= 3): extract focused game-name /
	// core tokens so long natural-language Chinese queries still hit community posts.
	for _, term := range extractForumSearchTerms(trimmed, 2) {
		if len(items) >= limit {
			break
		}
		if ctx.Err() != nil {
			if len(items) > 0 {
				return items, nil
			}
			return nil, ctx.Err()
		}
		fbPage, fbErr := a.service.ListPosts(ctx, community.ListPostsInput{Query: term, Limit: limit})
		if fbErr != nil {
			if len(items) > 0 {
				return items, nil
			}
			return nil, fbErr
		}
		appendPage(fbPage)
	}
	return items, nil
}

var forumStopwords = map[string]bool{
	"评价": true, "真实评价": true, "口碑": true, "值不值得买": true, "值得买": true,
	"优缺点": true, "社区": true, "社区玩家": true, "玩家": true, "玩家评价": true,
	"评测": true, "反馈": true, "玩家反馈": true, "讨论": true, "攻略": true,
	"怎么": true, "怎么样": true, "怎么玩": true, "什么": true, "推荐": true,
	"游戏": true, "最新": true, "版本": true, "更新": true, "review": true,
	"reviews": true, "worth": true, "buying": true, "the": true, "and": true,
}

func extractForumSearchTerms(query string, maxTerms int) []string {
	if maxTerms <= 0 {
		return nil
	}
	origLower := strings.ToLower(strings.TrimSpace(query))
	seen := map[string]bool{origLower: true}
	var candidates []string
	add := func(raw string) {
		term := truncateRunes(strings.TrimSpace(raw), 100)
		lower := strings.ToLower(term)
		if len([]rune(term)) < 2 || seen[lower] || forumStopwords[lower] {
			return
		}
		seen[lower] = true
		candidates = append(candidates, term)
	}

	// 1. Prioritize titles explicitly enclosed in Chinese book-title marks 《...》.
	rest := query
	for {
		start := strings.Index(rest, "《")
		if start < 0 {
			break
		}
		rest = rest[start+len("《"):]
		end := strings.Index(rest, "》")
		if end < 0 {
			break
		}
		title := strings.TrimSpace(rest[:end])
		add(title)
		// Also add primary prefix before colon (e.g. "黑神话：悟空" -> "黑神话").
		for _, sep := range []string{"：", ":"} {
			if idx := strings.Index(title, sep); idx > 0 {
				add(title[:idx])
			}
		}
		rest = rest[end+len("》"):]
	}

	// 2. Split remaining text by whitespace and common punctuation, preferring longer tokens.
	splitter := func(r rune) bool {
		switch r {
		case ' ', '\t', '\n', '，', ',', '。', '.', '？', '?', '！', '!', '、', '/', '|', '（', '）', '(', ')', '《', '》', '“', '”', '"':
			return true
		default:
			return false
		}
	}
	parts := strings.FieldsFunc(query, splitter)
	var tokenCandidates []string
	tokenSeen := make(map[string]bool, len(parts))
	addToken := func(raw string) {
		term := truncateRunes(strings.TrimSpace(raw), 100)
		lower := strings.ToLower(term)
		if utf8.RuneCountInString(term) < 2 || seen[lower] || tokenSeen[lower] || forumStopwords[lower] {
			return
		}
		tokenSeen[lower] = true
		tokenCandidates = append(tokenCandidates, term)
	}
	// Strip leading/trailing filler phrases from tokens before evaluating.
	for _, p := range parts {
		clean := strings.TrimSpace(p)
		for _, noise := range []string{"社区玩家对", "玩家对", "关于", "请问", "大家对", "的真实评价", "的评价", "怎么样", "值不值得买", "优缺点", "是什么"} {
			clean = strings.TrimSpace(strings.ReplaceAll(clean, noise, " "))
		}
		for _, sub := range strings.Fields(clean) {
			addToken(sub)
			for _, sep := range []string{"：", ":"} {
				if idx := strings.Index(sub, sep); idx > 0 {
					addToken(sub[:idx])
				}
			}
		}
	}
	sort.SliceStable(tokenCandidates, func(i, j int) bool {
		return utf8.RuneCountInString(tokenCandidates[i]) > utf8.RuneCountInString(tokenCandidates[j])
	})
	for _, tok := range tokenCandidates {
		add(tok)
	}

	if len(candidates) > maxTerms {
		return candidates[:maxTerms]
	}
	return candidates
}

type WebAdapter struct {
	search *legacy.WebSearch
}

func NewWebAdapter(search *legacy.WebSearch) *WebAdapter {
	return &WebAdapter{search: search}
}

func (a *WebAdapter) SearchWeb(ctx context.Context, query string) ([]legacy.Evidence, error) {
	return a.SearchWebWithOptions(ctx, query, "")
}

func (a *WebAdapter) SearchWebWithOptions(ctx context.Context, query, freshness string) ([]legacy.Evidence, error) {
	if a.search == nil {
		return nil, nil
	}
	resp, err := a.search.RunWithOptions(ctx, query, legacy.WebSearchOptions{
		Freshness:         freshness,
		IncludeRawContent: true,
	})
	if err != nil {
		return nil, err
	}
	items := make([]legacy.Evidence, 0, len(resp.Items))
	for _, item := range resp.Items {
		src := item.Source
		if src == "" {
			src = "web"
		}
		score := item.Score
		if score <= 0 {
			score = 0.5
		}
		content := strings.TrimSpace(item.RawContent)
		if content == "" {
			content = item.EffectiveExcerpt()
		}
		items = append(items, legacy.Evidence{
			Source:      src,
			Title:       item.Title,
			Content:     content,
			URL:         item.URL,
			PublishedAt: item.PublishedAt,
			Score:       score,
		})
	}
	return items, nil
}

func (a *WebAdapter) SearchWebDetailed(ctx context.Context, query string, limit int) ([]assistant.DeepWebSearchItem, error) {
	if a.search == nil {
		return nil, nil
	}
	resp, err := a.search.RunWithLimit(ctx, query, limit)
	if err != nil {
		return nil, err
	}
	items := make([]assistant.DeepWebSearchItem, 0, len(resp.Items))
	for _, item := range resp.Items {
		src := item.Source
		if src == "" {
			src = "web"
		}
		items = append(items, assistant.DeepWebSearchItem{
			Title:       item.Title,
			URL:         item.URL,
			Excerpt:     item.EffectiveExcerpt(),
			SiteName:    item.SiteName,
			PublishedAt: item.PublishedAt,
			Source:      src,
		})
	}
	return items, nil
}

type WebPageFetchAdapter struct {
	fetcher webfetch.Fetcher
}

func NewWebPageFetchAdapter(fetcher webfetch.Fetcher) *WebPageFetchAdapter {
	return &WebPageFetchAdapter{fetcher: fetcher}
}

func (a *WebPageFetchAdapter) FetchPage(ctx context.Context, targetURL string) (assistant.WebPageDocument, error) {
	if a == nil || a.fetcher == nil {
		return assistant.WebPageDocument{}, webfetch.ErrFetchUnavailable
	}
	doc, err := a.fetcher.Fetch(ctx, targetURL)
	if err != nil {
		if errors.Is(err, webfetch.ErrBlockedURL) {
			return assistant.WebPageDocument{}, assistant.ErrBlockedWebPageURL
		}
		return assistant.WebPageDocument{}, err
	}
	return assistant.WebPageDocument{
		URL:       doc.URL,
		Title:     doc.Title,
		Markdown:  doc.Markdown,
		Provider:  doc.Provider,
		Truncated: doc.Truncated,
	}, nil
}

func (a *WebPageFetchAdapter) FetchPages(ctx context.Context, targetURLs []string) (map[string]assistant.WebPageDocument, error) {
	if a == nil || a.fetcher == nil {
		return nil, webfetch.ErrFetchUnavailable
	}
	if bf, ok := a.fetcher.(webfetch.BatchFetcher); ok {
		docs, err := bf.FetchBatch(ctx, targetURLs)
		if err != nil {
			if errors.Is(err, webfetch.ErrBlockedURL) {
				return nil, assistant.ErrBlockedWebPageURL
			}
			return nil, err
		}
		out := make(map[string]assistant.WebPageDocument, len(docs))
		for k, doc := range docs {
			out[k] = assistant.WebPageDocument{
				URL:       doc.URL,
				Title:     doc.Title,
				Markdown:  doc.Markdown,
				Provider:  doc.Provider,
				Truncated: doc.Truncated,
			}
		}
		return out, nil
	}
	out := make(map[string]assistant.WebPageDocument, len(targetURLs))
	var lastErr error
	for _, targetURL := range targetURLs {
		doc, err := a.FetchPage(ctx, targetURL)
		if err != nil {
			lastErr = err
			continue
		}
		out[targetURL] = doc
	}
	if len(out) == 0 {
		if lastErr == nil {
			lastErr = webfetch.ErrInsufficientContent
		}
		return nil, lastErr
	}
	return out, nil
}

var _ assistant.ForumRetriever = (*ForumAdapter)(nil)
var _ assistant.WebRetriever = (*WebAdapter)(nil)
var _ assistant.DeepWebSearcher = (*WebAdapter)(nil)
var _ assistant.WebPageFetcher = (*WebPageFetchAdapter)(nil)
var _ assistant.BatchWebPageFetcher = (*WebPageFetchAdapter)(nil)
