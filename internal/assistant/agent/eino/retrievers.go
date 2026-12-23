package eino

import (
	"context"
	"errors"
	"fmt"
	"strings"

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
	page, err := a.service.ListPosts(ctx, community.ListPostsInput{Query: query, Limit: limit})
	if err != nil {
		return nil, err
	}
	items := make([]legacy.Evidence, 0, len(page.Items))
	for _, post := range page.Items {
		items = append(items, legacy.Evidence{
			Source:  "forum",
			Title:   post.Title,
			Content: post.Content,
			URL:     fmt.Sprintf("/api/community/posts/%d", post.ID),
			Score:   0.7,
		})
	}
	return items, nil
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
