package usecase

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/red060324/XiaoLanHe/internal/knowledge/entity"
	"github.com/red060324/XiaoLanHe/internal/platform/auth"
)

func TestServiceAuthorizationAndValidation(t *testing.T) {
	provider := &providerFake{}
	service := NewService(provider)
	draft := entity.DocumentDraft{SourceType: "guide", Title: "Guide", ContentText: "body"}
	if _, err := service.Create(context.Background(), auth.Principal{}, draft); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("err=%v", err)
	}
	if _, err := service.Create(context.Background(), auth.Principal{UserID: 1, Role: auth.RoleUser}, draft); !errors.Is(err, ErrForbidden) {
		t.Fatalf("err=%v", err)
	}
	created, err := service.Create(context.Background(), auth.Principal{UserID: 1, Role: auth.RoleAdmin}, draft)
	if err != nil || created.SourceKey == "" || !strings.Contains(provider.text, "Title: Guide") {
		t.Fatalf("created=%+v text=%q err=%v", created, provider.text, err)
	}
	if _, err := service.Search(context.Background(), entity.SearchInput{Query: strings.Repeat("x", 101)}); !errors.Is(err, entity.ErrInvalidInput) || provider.searchCalls != 0 {
		t.Fatalf("err=%v calls=%d", err, provider.searchCalls)
	}
	if _, err := service.Delete(context.Background(), auth.Principal{UserID: 1, Role: auth.RoleAdmin}, "../bad"); !errors.Is(err, entity.ErrInvalidInput) {
		t.Fatalf("err=%v", err)
	}
	if _, err := service.Search(context.Background(), entity.SearchInput{Query: "guide", GameCode: "game\ninjected"}); !errors.Is(err, entity.ErrInvalidInput) {
		t.Fatalf("unsafe filter err=%v", err)
	}
	if _, err := service.List(context.Background(), auth.Principal{UserID: 1, Role: auth.RoleAdmin}, entity.ListInput{Status: "unknown"}); !errors.Is(err, entity.ErrInvalidInput) {
		t.Fatalf("unknown status err=%v", err)
	}
	if _, err := service.List(context.Background(), auth.Principal{UserID: 1, Role: auth.RoleAdmin}, entity.ListInput{Page: 10_001}); !errors.Is(err, entity.ErrInvalidInput) {
		t.Fatalf("excessive page err=%v", err)
	}
}

func TestCreatePreservesSafeSourceKeyOnProviderFailure(t *testing.T) {
	provider := &providerFake{createErr: entity.ErrUnavailable}
	service := NewService(provider)
	created, err := service.Create(context.Background(), auth.Principal{UserID: 1, Role: auth.RoleAdmin}, entity.DocumentDraft{SourceType: "guide", Title: "Guide", ContentText: "body"})
	if !errors.Is(err, entity.ErrUnavailable) || !entity.IsManagedSource(created.SourceKey) {
		t.Fatalf("created=%+v err=%v", created, err)
	}
}

func TestServiceGraphBoundsAndDefaults(t *testing.T) {
	provider := &graphProviderFake{}
	service := NewService(provider)
	admin := auth.Principal{UserID: 1, Role: auth.RoleAdmin}

	if _, _, err := service.GraphLabels(context.Background(), auth.Principal{}, "", 10); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("unauthenticated graph labels err=%v", err)
	}
	if _, err := service.Graph(context.Background(), auth.Principal{UserID: 2, Role: auth.RoleUser}, entity.GraphInput{}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("non-admin graph err=%v", err)
	}

	if _, err := service.Graph(context.Background(), admin, entity.GraphInput{}); err != nil {
		t.Fatalf("default global graph err=%v", err)
	}
	if provider.lastGraphIn.Label != "*" || provider.lastGraphIn.MaxDepth != 2 || provider.lastGraphIn.MaxNodes != 200 {
		t.Fatalf("global defaults=%+v", provider.lastGraphIn)
	}

	if _, err := service.Graph(context.Background(), admin, entity.GraphInput{Label: "黑神话：悟空"}); err != nil {
		t.Fatalf("named label default err=%v", err)
	}
	if provider.lastGraphIn.MaxNodes != 80 {
		t.Fatalf("named label default max_nodes=%d, want 80", provider.lastGraphIn.MaxNodes)
	}

	if _, err := service.Graph(context.Background(), admin, entity.GraphInput{Label: "赛博朋克 2077"}); err != nil {
		t.Fatalf("normalized label fallback err=%v", err)
	}
	if provider.lastGraphIn.Label != "赛博朋克2077" {
		t.Fatalf("normalized label=%q, want 赛博朋克2077", provider.lastGraphIn.Label)
	}

	if _, err := service.Graph(context.Background(), admin, entity.GraphInput{Label: "*", MaxDepth: 2, MaxNodes: 1000}); err != nil {
		t.Fatalf("max_nodes=1000 err=%v", err)
	}
	if provider.lastGraphIn.MaxNodes != 1000 {
		t.Fatalf("max_nodes=%d, want 1000", provider.lastGraphIn.MaxNodes)
	}

	if _, err := service.Graph(context.Background(), admin, entity.GraphInput{Label: "*", MaxDepth: 2, MaxNodes: 1001}); !errors.Is(err, entity.ErrInvalidInput) {
		t.Fatalf("max_nodes=1001 err=%v, want ErrInvalidInput", err)
	}
}

type providerFake struct {
	text         string
	searchCalls  int
	lastSearchIn entity.SearchInput
	searchRes    *entity.SearchResult
	createErr    error
}

type graphProviderFake struct {
	providerFake
	lastGraphIn entity.GraphInput
}

func (g *graphProviderFake) GraphLabels(context.Context) ([]string, error) {
	return []string{"黑神话：悟空", "赛博朋克2077"}, nil
}

func (g *graphProviderFake) Graph(_ context.Context, in entity.GraphInput) (entity.GraphSnapshot, error) {
	g.lastGraphIn = in
	if in.Label == "赛博朋克2077" {
		return entity.GraphSnapshot{Label: in.Label, Nodes: []entity.GraphNode{{ID: "1", Label: "赛博朋克2077"}}}, nil
	}
	return entity.GraphSnapshot{Label: in.Label}, nil
}

func (*providerFake) Health(context.Context) (entity.Health, error) { return entity.Health{}, nil }
func (p *providerFake) Search(_ context.Context, in entity.SearchInput) (entity.SearchResult, error) {
	p.searchCalls++
	p.lastSearchIn = in
	if p.searchRes != nil {
		out := *p.searchRes
		out.Query = in.Query
		out.Mode = in.Mode
		return out, nil
	}
	return entity.SearchResult{Query: in.Query, Provider: "lightrag", Mode: in.Mode}, nil
}
func (p *providerFake) Create(_ context.Context, key, text string) (entity.AcceptedDocument, error) {
	p.text = text
	return entity.AcceptedDocument{TrackID: "track-1", SourceKey: key}, p.createErr
}
func (*providerFake) Track(context.Context, string) (entity.Track, error) { return entity.Track{}, nil }
func (*providerFake) List(context.Context, entity.ListInput) (entity.DocumentList, error) {
	return entity.DocumentList{}, nil
}
func (*providerFake) Delete(context.Context, string) (entity.DeleteResult, error) {
	return entity.DeleteResult{}, nil
}

func TestServiceSearchGameCodeFilterAndExpansion(t *testing.T) {
	t.Run("expands limit to min(limit*2,10), drops conflicting game chunks/continuations/entities/relationships, keeps exact & neutral", func(t *testing.T) {
		provider := &providerFake{
			searchRes: &entity.SearchResult{
				Provider: "lightrag",
				Items: []entity.Evidence{
					{Kind: "chunk", SourceKey: "kb-sekiro.txt", Text: "Title: 只狼攻略\nGame-Code: sekiro\n\n弹反机制"},
					{Kind: "chunk", SourceKey: "kb-sekiro.txt", Text: "这是没有头部的续块，依然属于只狼"},
					{Kind: "entity", SourceKey: "kb-sekiro.txt", Text: "苇名一心：只狼最终Boss"},
					{Kind: "relationship", SourceKey: "kb-sekiro.txt", Text: "只狼 -> 弹反：只狼核心战斗关系"},
					{Kind: "relationship", SourceKey: "kb-global-graph.txt", Text: "动作游戏 -> 体力槽：动作游戏通用关系（无冲突 Game-Code）"},
					{Kind: "chunk", SourceKey: "kb-wukong.txt", Text: "Title: 黑神话悟空攻略\nGame-Code: black-myth-wukong\n\n棍法与变身机制"},
					{Kind: "chunk", SourceKey: "kb-wukong.txt", Text: "黑神话悟空第二段续块（无 header，共享匹配 SourceKey）"},
					{Kind: "chunk", SourceKey: "kb-hades.txt", Text: "Title: Hades\nGame-Code: hades\n\n肉鸽祝福机制"},
				},
			},
		}
		svc := NewService(provider)
		res, err := svc.Search(context.Background(), entity.SearchInput{
			Query:    "黑神话悟空 战斗机制",
			GameCode: "black-myth-wukong",
			Mode:     "mix",
			Limit:    5,
		})
		if err != nil {
			t.Fatalf("Search err=%v", err)
		}
		if provider.lastSearchIn.Limit != 10 {
			t.Fatalf("expected provider limit expanded to 10 (min(5*2,10)), got %d", provider.lastSearchIn.Limit)
		}
		if len(res.Items) != 3 {
			t.Fatalf("expected 3 kept items (2 wukong + 1 neutral relationship), got %d: %+v", len(res.Items), res.Items)
		}
		// Exact game-code match should come before neutral items.
		if res.Items[0].SourceKey != "kb-wukong.txt" {
			t.Fatalf("expected exact-match wukong chunk prioritized first, got %+v", res.Items[0])
		}
		for _, ev := range res.Items {
			if ev.SourceKey == "kb-sekiro.txt" || ev.SourceKey == "kb-hades.txt" {
				t.Fatalf("conflicting game evidence leaked through filter: %+v", ev)
			}
		}
	})

	t.Run("gameCode empty keeps original limit and skips filtering", func(t *testing.T) {
		provider := &providerFake{
			searchRes: &entity.SearchResult{
				Provider: "lightrag",
				Items: []entity.Evidence{
					{Kind: "chunk", SourceKey: "kb-sekiro.txt", Text: "Game-Code: sekiro\n\n只狼"},
					{Kind: "chunk", SourceKey: "kb-wukong.txt", Text: "Game-Code: black-myth-wukong\n\n悟空"},
				},
			},
		}
		svc := NewService(provider)
		res, err := svc.Search(context.Background(), entity.SearchInput{
			Query: "动作游戏",
			Limit: 5,
		})
		if err != nil {
			t.Fatalf("Search err=%v", err)
		}
		if provider.lastSearchIn.Limit != 5 {
			t.Fatalf("expected original limit 5 when GameCode empty, got %d", provider.lastSearchIn.Limit)
		}
		if len(res.Items) != 2 {
			t.Fatalf("expected unfiltered 2 items when GameCode empty, got %d", len(res.Items))
		}
	})

	t.Run("global mode drops game-scoped entity/relationship without accompanying chunk via SourceKey", func(t *testing.T) {
		eldenKey := "xlh-g-elden-ring-" + strings.Repeat("a", 64) + ".txt"
		cpKey := "xlh-g-cyberpunk-2077-" + strings.Repeat("b", 64) + ".txt"
		cpKey2 := "xlh-g-cyberpunk-2077-" + strings.Repeat("c", 64) + ".txt"
		provider := &providerFake{
			searchRes: &entity.SearchResult{
				Provider: "lightrag",
				Items: []entity.Evidence{
					{Kind: "entity", SourceKey: eldenKey, Text: "玛莲妮亚是艾尔登法环Boss（无伴随chunk）"},
					{Kind: "relationship", SourceKey: eldenKey, Text: "玛莲妮亚 -> 猩红腐败"},
					{Kind: "relationship", SourceKey: cpKey + "<SEP>" + eldenKey, Text: "跨游戏合并边，必须拦截"},
					{Kind: "entity", SourceKey: cpKey + "<SEP>" + cpKey2, Text: "黑客（Netrunner）同游戏跨文档合并实体，必须保留"},
					{Kind: "chunk", SourceKey: cpKey, Text: "赛博朋克 2077 义体系统"},
				},
			},
		}
		svc := NewService(provider)
		res, err := svc.Search(context.Background(), entity.SearchInput{
			Query:    "赛博朋克2077 义体",
			GameCode: "cyberpunk-2077",
			Mode:     entity.ModeGlobal,
			Limit:    5,
		})
		if err != nil {
			t.Fatalf("Search err=%v", err)
		}
		if len(res.Items) != 2 {
			t.Fatalf("expected 2 cyberpunk items and 0 elden-ring leaks, got %d: %+v", len(res.Items), res.Items)
		}
		for _, ev := range res.Items {
			if strings.Contains(ev.SourceKey, "elden-ring") {
				t.Fatalf("elden-ring entity/relation leaked in global mode: %+v", ev)
			}
		}
	})
}
