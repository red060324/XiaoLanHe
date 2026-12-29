package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	catalogentity "github.com/red060324/XiaoLanHe/internal/catalog/entity"
	catalog "github.com/red060324/XiaoLanHe/internal/catalog/usecase"
	communityentity "github.com/red060324/XiaoLanHe/internal/community/entity"
	community "github.com/red060324/XiaoLanHe/internal/community/usecase"
	"github.com/red060324/XiaoLanHe/internal/config"
	"github.com/red060324/XiaoLanHe/internal/ingestion/steam"
	"github.com/red060324/XiaoLanHe/internal/platform/auth"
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
	refs     map[string]bool
	nextID   int64
}

func (f *fakeCommunityStore) Channels(_ context.Context, _ community.ChannelFilter) ([]communityentity.Channel, error) {
	return f.channels, nil
}

func (f *fakeCommunityStore) ListImportDedupKeys(_ context.Context, gameID int64) (map[string]bool, map[string]bool, error) {
	refs := make(map[string]bool)
	for ref := range f.refs {
		refs[ref] = true
	}
	titles := make(map[string]bool)
	for _, p := range f.posts {
		if p.Status != communityentity.StatusDeleted && p.Game != nil && p.Game.ID == gameID {
			titles[strings.ToLower(strings.TrimSpace(p.Title))] = true
		}
	}
	return refs, titles, nil
}

func (f *fakeCommunityStore) CreateImportedPost(_ context.Context, authorID int64, draft communityentity.PostDraft, meta communityentity.ImportPostMeta) (communityentity.Post, error) {
	if len(draft.ChannelKeys) > 2 {
		return communityentity.Post{}, communityentity.ErrInvalid
	}
	if f.refs == nil {
		f.refs = map[string]bool{}
	}
	if meta.SourceRef != "" && f.refs[meta.SourceRef] {
		return communityentity.Post{}, community.ErrConflict
	}
	f.nextID++
	post := communityentity.Post{
		ID:                f.nextID,
		Author:            communityentity.Author{ID: authorID},
		Game:              &communityentity.Game{ID: draft.GameID},
		Title:             draft.Title,
		Summary:           meta.Summary,
		Content:           draft.Content,
		Topics:            draft.Topics,
		ContentOrigin:     meta.Attribution.ContentOrigin,
		SourceName:        meta.Attribution.SourceName,
		SourceURL:         meta.Attribution.SourceURL,
		SourcePublishedAt: meta.Attribution.SourcePublishedAt,
		Status:            meta.Status,
		CreatedAt:         time.Now().UTC(),
	}
	f.posts = append(f.posts, post)
	if meta.SourceRef != "" {
		f.refs[meta.SourceRef] = true
	}
	return post, nil
}

func TestCLIRejectsInvalidStatusWithExitCode2(t *testing.T) {
	tmpPath := filepath.Join(t.TempDir(), "bundle.json")
	_ = os.WriteFile(tmpPath, []byte(`{"posts":[]}`), 0o600)

	for _, bad := range []string{"deleted", "bad", "draft", ""} {
		var out bytes.Buffer
		code := runCLI([]string{"--import", tmpPath, "--status", bad}, strings.NewReader(""), &out)
		if code != 2 {
			t.Fatalf("--status=%q expected exit code 2, got %d", bad, code)
		}
	}
}

func TestExportWriteAndImportStdinRoundTripAndIdempotency(t *testing.T) {
	bundle := steam.CommunityExportBundle{
		ExportedAt: time.Now().UTC().Format(time.RFC3339),
		GamesCount: 1,
		Posts: []steam.CommunityPostSeed{
			{
				GameSlug:          "black-myth-wukong",
				GameName:          "黑神话：悟空",
				AppID:             2358720,
				Title:             "《黑神话：悟空》玩家评测（推荐 · 58.7h）：国产单机里程碑",
				Content:           "美术和战斗演出非常优秀。\n\n---\n> 来源：Steam 社区精选玩家评测 · 推荐",
				Topics:            []string{"游戏评测"},
				AuthorHandle:      "demo_player_k",
				OfficialChannel:   "Steam",
				SourceKind:        "review",
				SourceRef:         "steam:review:2358720:profiles:10001",
				ContentOrigin:     "repost",
				SourceName:        "Steam 玩家原评",
				SourceURL:         "https://steamcommunity.com/profiles/10001/recommended/2358720/",
				SourcePublishedAt: "2024-08-20",
			},
			{
				GameSlug:          "black-myth-wukong",
				GameName:          "黑神话：悟空",
				AppID:             2358720,
				Title:             "《黑神话：悟空》游戏方公告：Patch 1.0.12",
				Content:           "新增挑战模式与地图。\n\n---\n> 来源：Steam 游戏方公告（https://store.steampowered.com/news/app/2358720）",
				Topics:            []string{"游戏资讯"},
				AuthorHandle:      "demo_steam_news",
				OfficialChannel:   "PC 游戏",
				SourceKind:        "news",
				SourceRef:         "steam:news:2358720:999",
				ContentOrigin:     "official_notice",
				SourceName:        "Steam 游戏方公告",
				SourceURL:         "https://store.steampowered.com/news/app/2358720/view/999",
				SourcePublishedAt: "2024-12-12",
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

	s1, err := importCommunityBundle(context.Background(), users, cat, comm, decoded, communityentity.StatusHidden)
	if err != nil || s1.Imported != 2 || s1.Skipped != 0 || s1.Failed != 0 {
		t.Fatalf("first import unexpected: %+v err=%v", s1, err)
	}
	for _, p := range comm.posts {
		if p.Status != communityentity.StatusHidden {
			t.Fatalf("expected default hidden status, got %q", p.Status)
		}
	}
	s2, err := importCommunityBundle(context.Background(), users, cat, comm, decoded, communityentity.StatusHidden)
	if err != nil || s2.Imported != 0 || s2.Skipped != 2 || len(comm.posts) != 2 {
		t.Fatalf("second import must be idempotent: stats=%+v totalPosts=%d err=%v", s2, len(comm.posts), err)
	}
}

func openIsolatedIngestDSN(t *testing.T) string {
	t.Helper()
	baseDSN := strings.TrimSpace(os.Getenv("XLH_POSTGRES_TEST_DSN"))
	if baseDSN == "" {
		t.Skip("XLH_POSTGRES_TEST_DSN is not set")
	}
	u, err := url.Parse(baseDSN)
	if err != nil {
		t.Fatalf("parse XLH_POSTGRES_TEST_DSN: %v", err)
	}
	var rnd [6]byte
	_, _ = rand.Read(rnd[:])
	dbName := "xlh_ingest_" + hex.EncodeToString(rnd[:])

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	adminPool, err := pgxpool.New(ctx, baseDSN)
	if err != nil {
		t.Fatalf("open admin pool: %v", err)
	}
	if _, err := adminPool.Exec(ctx, `CREATE DATABASE `+dbName); err != nil {
		adminPool.Close()
		t.Fatalf("create db %s: %v", dbName, err)
	}
	t.Cleanup(func() {
		dropCtx, dropCancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer dropCancel()
		_, _ = adminPool.Exec(dropCtx, `DROP DATABASE IF EXISTS `+dbName+` WITH (FORCE)`)
		adminPool.Close()
	})
	u.Path = "/" + dbName
	return u.String()
}

func TestIngestCommunityIntegration(t *testing.T) {
	dsn := openIsolatedIngestDSN(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	dbCfg := config.DatabaseConfig{
		AllowInsecure:        true,
		MaxOpenConnections:   8,
		MaxIdleConnections:   4,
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

	// Verify CLI rejects invalid --status with exit code 2 and zero DB writes.
	badFile := filepath.Join(t.TempDir(), "bad.json")
	_ = os.WriteFile(badFile, []byte(`{"posts":[{"gameSlug":"black-myth-wukong","title":"不应该入库","content":"正文超过十个字"}]}`), 0o600)
	t.Setenv("XLH_DATABASE_URL", dsn)
	t.Setenv("XLH_DB_ALLOW_INSECURE", "true")
	var cliOut bytes.Buffer
	if code := runCLI([]string{"--import", badFile, "--status", "deleted"}, strings.NewReader(""), &cliOut); code != 2 {
		t.Fatalf("expected exit code 2 on --status=deleted, got %d", code)
	}

	bundle := steam.CommunityExportBundle{
		ExportedAt: time.Now().UTC().Format(time.RFC3339),
		GamesCount: 1,
		Posts: []steam.CommunityPostSeed{
			{
				GameSlug:          "black-myth-wukong",
				GameName:          "黑神话：悟空",
				AppID:             2358720,
				Title:             "《黑神话：悟空》玩家评测（推荐 · 1283.9h）：战斗演出很惊艳",
				Content:           "整体动作手感和美术表现非常出色，值得一试。\n\n---\n> 来源：Steam 社区精选玩家评测 · 推荐",
				Topics:            []string{"游戏评测"},
				AuthorHandle:      "demo_player_k",
				OfficialChannel:   "Steam",
				SourceKind:        "review",
				SourceRef:         "steam:review:2358720:profiles:76561198000000010",
				ContentOrigin:     "repost",
				SourceName:        "Steam 玩家原评",
				SourceURL:         "https://steamcommunity.com/profiles/76561198000000010/recommended/2358720/",
				SourcePublishedAt: "2024-08-20",
			},
			{
				GameSlug:          "black-myth-wukong",
				GameName:          "黑神话：悟空",
				AppID:             2358720,
				Title:             "《黑神话：悟空》游戏方公告：冬季特卖与更新",
				Content:           "冬季特卖开启并修复多项已知问题。\n\n---\n> 来源：Steam 游戏方公告（https://store.steampowered.com/news/app/2358720）",
				Topics:            []string{"游戏资讯"},
				AuthorHandle:      "demo_steam_news",
				OfficialChannel:   "PC 游戏",
				SourceKind:        "news",
				SourceRef:         "steam:news:2358720:gid1",
				ContentOrigin:     "official_notice",
				SourceName:        "Steam 游戏方公告",
				SourceURL:         "https://store.steampowered.com/news/app/2358720/view/gid1",
				SourcePublishedAt: "2024-12-12",
			},
		},
	}

	raw, _ := json.Marshal(bundle)
	parsed, err := readImportBundle("-", bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("readImportBundle: %v", err)
	}

	fastHash := func(secret string) (string, error) { return "$2a$04$test-" + secret[:16], nil }
	// 1. First hidden import uses real bcrypt via importCommunityBundle.
	s1, err := importCommunityBundle(ctx, stores, stores.Catalog, stores.Community, parsed, communityentity.StatusHidden)
	if err != nil || s1.Imported != 2 || s1.Failed != 0 {
		t.Fatalf("first hidden import failed: %+v err=%v", s1, err)
	}
	publicPosts, err := stores.Community.ListPosts(ctx, community.PostFilter{
		ChannelKey: communityentity.GameKey(gameID),
		GameID:     gameID,
		Limit:      20,
	})
	if err != nil || len(publicPosts) != 0 {
		t.Fatalf("expected 0 public posts after hidden import, got %d err=%v", len(publicPosts), err)
	}
	svc := community.NewService(stores.Community, nil)
	admin := auth.Principal{UserID: 1, Role: auth.RoleAdmin}
	adminHidden, err := svc.AdminListPosts(ctx, admin, community.AdminListPostsInput{Status: "hidden", Limit: 20})
	if err != nil || len(adminHidden.Items) != 2 {
		t.Fatalf("expected 2 hidden posts in admin list, got %d err=%v", len(adminHidden.Items), err)
	}
	for _, p := range adminHidden.Items {
		if len(p.Channels) != 2 || p.SourceName == "" || p.SourceURL == "" || p.SourcePublishedAt == nil {
			t.Fatalf("imported post missing channels or attribution: %+v", p)
		}
	}

	// 2. Even after admin edits the title of a hidden imported post, re-import skips via source_ref.
	editedID := adminHidden.Items[0].ID
	if _, err := svc.AdminUpdatePost(ctx, admin, editedID, communityentity.AdminPostUpdate{
		Title:   "编辑修改后的新标题",
		Summary: "新摘要",
		Topics:  []string{"游戏评测"},
		Attribution: communityentity.PostAttribution{
			ContentOrigin: adminHidden.Items[0].ContentOrigin,
			SourceName:    adminHidden.Items[0].SourceName,
			SourceURL:     adminHidden.Items[0].SourceURL,
		},
		Status: communityentity.StatusHidden,
	}); err != nil {
		t.Fatalf("admin edit title: %v", err)
	}
	s2, err := importCommunityBundleWithHasher(ctx, stores, stores.Catalog, stores.Community, parsed, communityentity.StatusHidden, fastHash)
	if err != nil || s2.Imported != 0 || s2.Skipped != 2 || s2.Failed != 0 {
		t.Fatalf("re-import after edit must skip via source_ref: %+v err=%v", s2, err)
	}

	// 3. Legacy hidden post with empty source_ref is deduplicated via (game_id, lower(title)) fallback.
	legacyDraft, err := (communityentity.PostDraft{
		GameID:        gameID,
		GameSpecified: true,
		ChannelKeys:   []string{communityentity.GameKey(gameID)},
		Title:         "存量空source_ref隐藏帖",
		Content:       "旧版本导入未写 source_ref 的正文内容。",
		Topics:        []string{"游戏评测"},
	}).Normalize()
	if err != nil {
		t.Fatalf("normalize legacyDraft: %v", err)
	}
	legacyPost, err := stores.Community.CreatePost(ctx, adminHidden.Items[0].Author.ID, legacyDraft)
	if err != nil {
		t.Fatalf("create legacyPost: %v", err)
	}
	if _, err := svc.ModeratePost(ctx, admin, legacyPost.ID, "hidden"); err != nil {
		t.Fatalf("hide legacyPost: %v", err)
	}
	legacyBundle := steam.CommunityExportBundle{
		Posts: []steam.CommunityPostSeed{{
			GameSlug:     "black-myth-wukong",
			Title:        "存量空source_ref隐藏帖",
			Content:      "重复导入尝试正文。",
			Topics:       []string{"游戏评测"},
			AuthorHandle: "demo_player_k",
			SourceKind:   "review",
			SourceRef:    "steam:review:2358720:hash:abcdef0123456789",
		}},
	}
	sLegacy, err := importCommunityBundleWithHasher(ctx, stores, stores.Catalog, stores.Community, legacyBundle, communityentity.StatusHidden, fastHash)
	if err != nil || sLegacy.Imported != 0 || sLegacy.Skipped != 1 {
		t.Fatalf("expected legacy hidden title fallback to skip, got %+v err=%v", sLegacy, err)
	}

	// 4. Soft-deleting an imported post allows re-importing the same source_ref with --status=published.
	if err := stores.Community.DeletePost(ctx, editedID); err != nil {
		t.Fatalf("delete editedID: %v", err)
	}
	sReimport, err := importCommunityBundleWithHasher(ctx, stores, stores.Catalog, stores.Community, parsed, communityentity.StatusPublished, fastHash)
	if err != nil || sReimport.Imported != 1 || sReimport.Skipped != 1 || sReimport.Failed != 0 {
		t.Fatalf("expected 1 re-imported as published after delete, got %+v err=%v", sReimport, err)
	}
	publishedAfter, err := stores.Community.ListPosts(ctx, community.PostFilter{
		ChannelKey: communityentity.GameKey(gameID),
		GameID:     gameID,
		Limit:      20,
	})
	if err != nil || len(publishedAfter) != 1 {
		t.Fatalf("expected 1 published post after --status=published re-import, got %d err=%v", len(publishedAfter), err)
	}

	// 5. Concurrent goroutines importing the same source_ref race -> Imported=1, Skipped=N-1, Failed=0.
	const workers = 5
	raceBundle := steam.CommunityExportBundle{
		Posts: []steam.CommunityPostSeed{{
			GameSlug:          "black-myth-wukong",
			Title:             "并发竞态导入评测",
			Content:           "并发导入同一稳定 source_ref，只能成功一条，其余归跳过。",
			Topics:            []string{"游戏评测"},
			AuthorHandle:      "demo_player_k",
			OfficialChannel:   "Steam",
			SourceKind:        "review",
			SourceRef:         "steam:review:2358720:profiles:concurrent-race-99",
			ContentOrigin:     "repost",
			SourceName:        "Steam 玩家原评",
			SourcePublishedAt: "2024-09-01",
		}},
	}
	var wg sync.WaitGroup
	statsCh := make(chan importStats, workers)
	errCh := make(chan error, workers)
	start := make(chan struct{})
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			st, impErr := importCommunityBundleWithHasher(ctx, stores, stores.Catalog, stores.Community, raceBundle, communityentity.StatusHidden, fastHash)
			if impErr != nil {
				errCh <- impErr
				return
			}
			statsCh <- st
		}()
	}
	close(start)
	wg.Wait()
	close(statsCh)
	close(errCh)
	for impErr := range errCh {
		t.Fatalf("concurrent import returned error: %v", impErr)
	}
	totalImp, totalSkip, totalFail := 0, 0, 0
	for st := range statsCh {
		totalImp += st.Imported
		totalSkip += st.Skipped
		totalFail += st.Failed
	}
	if totalImp != 1 || totalSkip != workers-1 || totalFail != 0 {
		t.Fatalf("concurrent import race expected Imported=1 Skipped=%d Failed=0, got Imported=%d Skipped=%d Failed=%d",
			workers-1, totalImp, totalSkip, totalFail)
	}
	_ = fmt.Sprintf("verified concurrent race")
}
