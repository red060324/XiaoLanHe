package eino

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	communityentity "github.com/red060324/XiaoLanHe/internal/community/entity"
	community "github.com/red060324/XiaoLanHe/internal/community/usecase"
)

func loadDirectPromptForTest(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "prompts", "main-agent-direct.md"))
	if err != nil {
		t.Fatalf("read prompts/main-agent-direct.md: %v", err)
	}
	return string(raw)
}

type fakeForumStore struct {
	community.Store
	queries []string
	listFn  func(ctx context.Context, filter community.PostFilter) ([]communityentity.Post, error)
}

func (f *fakeForumStore) ListPosts(ctx context.Context, filter community.PostFilter) ([]communityentity.Post, error) {
	f.queries = append(f.queries, filter.Query)
	if f.listFn != nil {
		return f.listFn(ctx, filter)
	}
	return nil, nil
}

func TestForumAdapterSearchForumBoundedFallbackAndDedup(t *testing.T) {
	t.Run("empty query makes zero store calls", func(t *testing.T) {
		store := &fakeForumStore{}
		adapter := NewForumAdapter(community.NewService(store, nil))
		got, err := adapter.SearchForum(context.Background(), "   ", 5)
		if err != nil || len(got) != 0 || len(store.queries) != 0 {
			t.Fatalf("got=%+v queries=%v err=%v", got, store.queries, err)
		}
	})

	t.Run("stopword-only query triggers zero fallback calls", func(t *testing.T) {
		store := &fakeForumStore{}
		adapter := NewForumAdapter(community.NewService(store, nil))
		got, err := adapter.SearchForum(context.Background(), "社区 玩家 评价 口碑 推荐", 5)
		if err != nil || len(got) != 0 || len(store.queries) != 1 {
			t.Fatalf("expected exactly 1 call (no fallbacks for stopwords), got queries=%v err=%v", store.queries, err)
		}
	})

	t.Run("long natural Chinese query extracts book-title term, caps calls<=3, deduplicates by post ID, and truncates content", func(t *testing.T) {
		longBody := strings.Repeat("空洞骑士地图探索非常精彩，", 150) // > 1200 runes
		store := &fakeForumStore{
			listFn: func(_ context.Context, filter community.PostFilter) ([]communityentity.Post, error) {
				if filter.Query == "空洞骑士" {
					return []communityentity.Post{
						{ID: 101, Title: "空洞骑士 200 小时实测好评", Content: longBody},
						{ID: 101, Title: "空洞骑士 重复条目", Content: "duplicate"},
						{ID: 102, Title: "空洞骑士 优缺点总结", Content: "手感丝滑，前期指路偏弱"},
					}, nil
				}
				return nil, nil
			},
		}
		adapter := NewForumAdapter(community.NewService(store, nil))
		got, err := adapter.SearchForum(context.Background(), "《空洞骑士》社区玩家真实评价与口碑，值不值得买？", 5)
		if err != nil {
			t.Fatalf("SearchForum err=%v", err)
		}
		if len(store.queries) > 3 {
			t.Fatalf("expected <=3 bounded store calls, got %d: %v", len(store.queries), store.queries)
		}
		if len(got) != 2 {
			t.Fatalf("expected 2 deduplicated forum hits, got %d: %+v", len(got), got)
		}
		if utf8.RuneCountInString(got[0].Content) > 1200 {
			t.Fatalf("expected forum content capped at 1200 runes, got %d", utf8.RuneCountInString(got[0].Content))
		}
		if got[0].URL != "/api/community/posts/101" || got[1].URL != "/api/community/posts/102" {
			t.Fatalf("unexpected forum URLs: %+v", got)
		}
	})

	t.Run("timeout on second fallback returns already-collected partial hits", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		call := 0
		store := &fakeForumStore{
			listFn: func(_ context.Context, filter community.PostFilter) ([]communityentity.Post, error) {
				call++
				if call == 2 {
					cancel() // simulate timeout before fallback #2
					return []communityentity.Post{{ID: 201, Title: "黑神话悟空评测", Content: "美术与Boss战出色"}}, nil
				}
				return nil, nil
			},
		}
		adapter := NewForumAdapter(community.NewService(store, nil))
		got, err := adapter.SearchForum(ctx, "《黑神话：悟空》和《艾尔登法环》社区玩家口碑对比", 5)
		if err != nil {
			t.Fatalf("expected partial hits without error on timeout, got err=%v", err)
		}
		if len(got) != 1 || got[0].URL != "/api/community/posts/201" {
			t.Fatalf("expected 1 partial hit, got %+v", got)
		}
	})
}
