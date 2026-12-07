package eino

import (
	"context"
	"fmt"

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
	if a.search == nil {
		return nil, nil
	}
	resp, err := a.search.Run(ctx, query)
	if err != nil {
		return nil, err
	}
	items := make([]legacy.Evidence, 0, len(resp.Items))
	for _, item := range resp.Items {
		src := item.Source
		if src == "" {
			src = "web"
		}
		items = append(items, legacy.Evidence{
			Source:  src,
			Title:   item.Title,
			Content: item.Snippet,
			URL:     item.URL,
			Score:   0.5,
		})
	}
	return items, nil
}

var _ assistant.ForumRetriever = (*ForumAdapter)(nil)
var _ assistant.WebRetriever = (*WebAdapter)(nil)
