package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	catalogentity "github.com/red060324/XiaoLanHe/internal/catalog/entity"
	catalog "github.com/red060324/XiaoLanHe/internal/catalog/usecase"
	communityentity "github.com/red060324/XiaoLanHe/internal/community/entity"
	community "github.com/red060324/XiaoLanHe/internal/community/usecase"
	"github.com/red060324/XiaoLanHe/internal/config"
	"github.com/red060324/XiaoLanHe/internal/ingestion/steam"
	"github.com/red060324/XiaoLanHe/internal/storage"
)

type fakeDemoUsers struct {
	nextID int64
	ids    map[string]int64
}

func (f *fakeDemoUsers) EnsureDemoUser(_ context.Context, username, _, _ string) (int64, error) {
	if f.ids == nil {
		f.ids = map[string]int64{}
	}
	if id, ok := f.ids[username]; ok {
		return id, nil
	}
	f.nextID++
	f.ids[username] = f.nextID
	return f.nextID, nil
}

type fakeCatalogStore struct {
	catalog.Store
	games []catalogentity.Game
}

func (f *fakeCatalogStore) ListSearchMetadata(_ context.Context, _ int64, _ int) ([]catalogentity.Game, error) {
	return f.games, nil
}

type fakeCommunityStore struct {
	community.Store
	channels []communityentity.Channel
	posts    []communityentity.Post
	nextID   int64
}

func (f *fakeCommunityStore) Channels(_ context.Context, _ community.ChannelFilter) ([]communityentity.Channel, error) {
	return f.channels, nil
}

func (f *fakeCommunityStore) ListPosts(_ context.Context, filter community.PostFilter) ([]communityentity.Post, error) {
	var matching []communityentity.Post
	for _, p := range f.posts {
		if p.Game != nil && p.Game.ID == filter.GameID {
			if filter.Cursor.ID > 0 && p.ID >= filter.Cursor.ID {
				continue
			}
			matching = append(matching, p)
		}
	}
	if len(matching) > filter.Limit && filter.Limit > 0 {
		matching = matching[:filter.Limit]
	}
	return matching, nil
}

func (f *fakeCommunityStore) CreatePost(_ context.Context, authorID int64, draft communityentity.PostDraft) (communityentity.Post, error) {
	if len(draft.ChannelKeys) > 2 {
		return communityentity.Post{}, communityentity.ErrInvalid
	}
	f.nextID++
	post := communityentity.Post{
		ID:        f.nextID,
		Author:    communityentity.Author{ID: authorID},
		Game:      &communityentity.Game{ID: draft.GameID},
		Title:     draft.Title,
		Content:   draft.Content,
		Topics:    draft.Topics,
		Status:    communityentity.StatusPublished,
		CreatedAt: time.Now().UTC(),
	}
	f.posts = append(f.posts, post)
	return post, nil
}

func TestExportWriteAndImportStdinRoundTripAndIdempotency(t *testing.T) {
	bundle := steam.CommunityExportBundle{
		ExportedAt: time.Now().UTC().Format(time.RFC3339),
		GamesCount: 1,
		Posts: []steam.CommunityPostSeed{
			{
				GameSlug:        "black-myth-wukong",
				GameName:        "黑神话：悟空",
				AppID:           2358720,
				Title:           "《黑神话：悟空》玩家评测（推荐 · 58.7h）：国产单机里程碑",
				Content:         "美术和战斗演出非常优秀。\n\n---\n> 来源：Steam 社区精选玩家评测 · 推荐",
				Topics:          []string{"游戏评测", "攻略心得"},
				AuthorHandle:    "demo_player_k",
				OfficialChannel: "Steam",
				SourceKind:      "review",
				SourceRef:       "steam:review:2358720:1",
			},
			{
				GameSlug:        "black-myth-wukong",
				GameName:        "黑神话：悟空",
				AppID:           2358720,
				Title:           "《黑神话：悟空》官方公告：Patch 1.0.12",
				Content:         "新增挑战模式与地图。\n\n---\n> 来源：Steam 官方公告（https://store.steampowered.com/news/app/2358720）",
				Topics:          []string{"游戏资讯", "版本更新"},
				AuthorHandle:    "demo_steam_news",
				OfficialChannel: "PC 游戏",
				SourceKind:      "news",
				SourceRef:       "steam:news:2358720:999",
			},
		},
	}

	tmpPath := filepath.Join(t.TempDir(), "bundle.json")
	if err := writeExportBundle(tmpPath, bundle); err != nil {
		t.Fatalf("writeExportBundle: %v", err)
	}
	raw, err := os.ReadFile(tmpPath)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	decoded, err := readImportBundle("-", bytes.NewReader(raw))
	if err != nil || len(decoded.Posts) != 2 {
		t.Fatalf("readImportBundle stdin failed: len=%d err=%v", len(decoded.Posts), err)
	}

	users := &fakeDemoUsers{}
	cat := &fakeCatalogStore{games: []catalogentity.Game{{ID: 1, Slug: "black-myth-wukong", Name: "黑神话：悟空"}}}
	comm := &fakeCommunityStore{
		channels: []communityentity.Channel{
			{Key: "official:2", Kind: "official", Name: "Steam", Enabled: true},
			{Key: "official:3", Kind: "official", Name: "PC 游戏", Enabled: true},
		},
	}

	s1, err := importCommunityBundle(context.Background(), users, cat, comm, decoded)
	if err != nil || s1.Imported != 2 || s1.Skipped != 0 || s1.Failed != 0 {
		t.Fatalf("first import unexpected: %+v err=%v", s1, err)
	}
	s2, err := importCommunityBundle(context.Background(), users, cat, comm, decoded)
	if err != nil || s2.Imported != 0 || s2.Skipped != 2 || len(comm.posts) != 2 {
		t.Fatalf("second import must be idempotent: stats=%+v totalPosts=%d err=%v", s2, len(comm.posts), err)
	}
}

func TestIngestCommunityIntegration(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("XLH_POSTGRES_TEST_DSN"))
	if dsn == "" {
		t.Skip("XLH_POSTGRES_TEST_DSN is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	dbCfg := config.DatabaseConfig{
		AllowInsecure:        true,
		MaxOpenConnections:   4,
		MaxIdleConnections:   2,
		MigrationLockTimeout: 5 * time.Second,
	}

	stores, err := storage.Open(ctx, dsn, dbCfg)
	if err != nil {
		t.Fatalf("storage.Open: %v", err)
	}
	defer stores.Close()
	if err := stores.Migrate(ctx); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	// Ensure a catalog game exists via UpsertCatalogGame.
	gameID, err := stores.UpsertCatalogGame(ctx, storage.CatalogSeedGame{
		Slug:        "black-myth-wukong",
		Name:        "黑神话：悟空",
		Summary:     "国产动作 RPG",
		Description: "西游题材单机动作游戏",
		Platforms:   []string{"pc"},
		Aliases:     []string{"黑神话"},
		EditionCode: "standard",
		EditionName: "标准版",
		Prices:      []storage.CatalogSeedPrice{{RegionCode: "CN", Currency: "CNY", AmountMinor: 26800}},
	})
	if err != nil || gameID <= 0 {
		t.Fatalf("UpsertCatalogGame: id=%d err=%v", gameID, err)
	}

	bundle := steam.CommunityExportBundle{
		ExportedAt: time.Now().UTC().Format(time.RFC3339),
		GamesCount: 1,
		Posts: []steam.CommunityPostSeed{
			{
				GameSlug:        "black-myth-wukong",
				GameName:        "黑神话：悟空",
				AppID:           2358720,
				Title:           "《黑神话：悟空》玩家评测（推荐 · 52.3h）：战斗演出很惊艳",
				Content:         "整体动作手感和美术表现非常出色，值得一试。\n\n---\n> 来源：Steam 社区精选玩家评测 · 推荐",
				Topics:          []string{"游戏评测", "攻略心得"},
				AuthorHandle:    "demo_player_k",
				OfficialChannel: "Steam",
				SourceKind:      "review",
				SourceRef:       "steam:review:2358720:1",
			},
			{
				GameSlug:        "black-myth-wukong",
				GameName:        "黑神话：悟空",
				AppID:           2358720,
				Title:           "《黑神话：悟空》官方公告：冬季特卖与更新",
				Content:         "冬季特卖开启并修复多项已知问题。\n\n---\n> 来源：Steam 官方公告（https://store.steampowered.com/news/app/2358720）",
				Topics:          []string{"游戏资讯", "版本更新"},
				AuthorHandle:    "demo_steam_news",
				OfficialChannel: "PC 游戏",
				SourceKind:      "news",
				SourceRef:       "steam:news:2358720:1",
			},
		},
	}

	raw, _ := json.Marshal(bundle)
	parsed, err := readImportBundle("-", bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("readImportBundle: %v", err)
	}

	s1, err := importCommunityBundle(ctx, stores, stores.Catalog, stores.Community, parsed)
	if err != nil || s1.Imported != 2 || s1.Failed != 0 {
		t.Fatalf("first live import failed: %+v err=%v", s1, err)
	}
	s2, err := importCommunityBundle(ctx, stores, stores.Catalog, stores.Community, parsed)
	if err != nil || s2.Imported != 0 || s2.Skipped != 2 || s2.Failed != 0 {
		t.Fatalf("second live import must be 100%% idempotent: %+v err=%v", s2, err)
	}

	posts, err := stores.Community.ListPosts(ctx, community.PostFilter{
		ChannelKey: communityentity.GameKey(gameID),
		GameID:     gameID,
		Limit:      20,
	})
	if err != nil || len(posts) != 2 {
		t.Fatalf("expected 2 persisted posts in game channel, got %d err=%v", len(posts), err)
	}
	for _, p := range posts {
		if len(p.Channels) != 2 {
			t.Fatalf("expected game + official channel (2), got %d for %q", len(p.Channels), p.Title)
		}
	}
}
