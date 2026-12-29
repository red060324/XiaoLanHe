package postgres

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/ut"
	"github.com/jackc/pgx/v5/pgxpool"

	pg "github.com/red060324/XiaoLanHe/internal/adapter/postgres"
	"github.com/red060324/XiaoLanHe/internal/community/entity"
	communityentry "github.com/red060324/XiaoLanHe/internal/community/entry"
	community "github.com/red060324/XiaoLanHe/internal/community/usecase"
	"github.com/red060324/XiaoLanHe/internal/platform/auth"
	mig "github.com/red060324/XiaoLanHe/migrations/postgres"
)

func openIsolatedTestDB(t *testing.T, prefix string) (*pgxpool.Pool, string) {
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
	if _, err := rand.Read(rnd[:]); err != nil {
		t.Fatalf("rand: %v", err)
	}
	dbName := fmt.Sprintf("xlh_%s_%s", prefix, hex.EncodeToString(rnd[:]))

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	adminPool, err := pgxpool.New(ctx, baseDSN)
	if err != nil {
		t.Fatalf("open admin pool: %v", err)
	}
	if _, err := adminPool.Exec(ctx, `CREATE DATABASE `+dbName); err != nil {
		adminPool.Close()
		t.Fatalf("create isolated database %s: %v", dbName, err)
	}

	u.Path = "/" + dbName
	isolatedDSN := u.String()
	pool, err := pgxpool.New(ctx, isolatedDSN)
	if err != nil {
		_, _ = adminPool.Exec(context.Background(), `DROP DATABASE IF EXISTS `+dbName+` WITH (FORCE)`)
		adminPool.Close()
		t.Fatalf("open isolated pool %s: %v", dbName, err)
	}

	t.Cleanup(func() {
		pool.Close()
		dropCtx, dropCancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer dropCancel()
		_, _ = adminPool.Exec(dropCtx, `DROP DATABASE IF EXISTS `+dbName+` WITH (FORCE)`)
		adminPool.Close()
	})
	return pool, isolatedDSN
}

func migrationsUpTo(t *testing.T, maxPrefix string) fstest.MapFS {
	t.Helper()
	out := fstest.MapFS{}
	entries, err := mig.Files.ReadDir(".")
	if err != nil {
		t.Fatalf("read migrations: %v", err)
	}
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".sql") && entry.Name() <= maxPrefix {
			b, readErr := mig.Files.ReadFile(entry.Name())
			if readErr != nil {
				t.Fatalf("read migration %s: %v", entry.Name(), readErr)
			}
			out[entry.Name()] = &fstest.MapFile{Data: b}
		}
	}
	return out
}

func TestCommunityGovernanceMigrationAndConstraints(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	t.Run("fresh empty db migrates 001 to 009 idempotently", func(t *testing.T) {
		pool, _ := openIsolatedTestDB(t, "v1_fresh")
		if err := pg.Migrate(ctx, pool, mig.Files, pg.MigrationOptions{LockTimeout: 5 * time.Second}); err != nil {
			t.Fatalf("first migrate: %v", err)
		}
		if err := pg.Migrate(ctx, pool, mig.Files, pg.MigrationOptions{LockTimeout: 5 * time.Second}); err != nil {
			t.Fatalf("idempotent migrate: %v", err)
		}
		var count int
		if err := pool.QueryRow(ctx, `select count(*) from schema_migration where version='009_community_governance.sql'`).Scan(&count); err != nil || count != 1 {
			t.Fatalf("expected 009 recorded once, got count=%d err=%v", count, err)
		}
	})

	t.Run("upgrade 001-008 to 009 preserves rows enforces constraints and keeps old-binary compatibility", func(t *testing.T) {
		pool, _ := openIsolatedTestDB(t, "v1_upgrade")
		if err := pg.Migrate(ctx, pool, migrationsUpTo(t, "008_zzzz.sql"), pg.MigrationOptions{LockTimeout: 5 * time.Second}); err != nil {
			t.Fatalf("migrate 001-008: %v", err)
		}

		// Seed legacy rows before 009 exists.
		if _, err := pool.Exec(ctx, `
			insert into user_account(id, user_name, display_name) values (1, 'legacy_user', '老用户');
			insert into game(id, slug, name, aliases) values (1, 'stardew-valley', 'Stardew Valley', '["星露谷物语"]'::jsonb);
			insert into community_post(id, author_id, game_id, title, content, status) values
				(101, 1, 1, '存量已发布帖', '存量正文一', 'published'),
				(102, 1, 1, '存量隐藏帖', '存量正文二', 'hidden');
			select setval(pg_get_serial_sequence('community_post','id'), 200);
		`); err != nil {
			t.Fatalf("seed 001-008 rows: %v", err)
		}

		// Upgrade to 009 and rerun idempotently.
		if err := pg.Migrate(ctx, pool, mig.Files, pg.MigrationOptions{LockTimeout: 5 * time.Second}); err != nil {
			t.Fatalf("upgrade to 009: %v", err)
		}
		if err := pg.Migrate(ctx, pool, mig.Files, pg.MigrationOptions{LockTimeout: 5 * time.Second}); err != nil {
			t.Fatalf("rerun 009 idempotently: %v", err)
		}

		// Existing rows must be untouched with safe default values.
		rows, err := pool.Query(ctx, `
			select id, author_id, status, title, content, content_origin, source_name, source_url, source_published_at, summary, source_ref
			from community_post order by id asc`)
		if err != nil {
			t.Fatalf("query legacy rows: %v", err)
		}
		defer rows.Close()
		type snap struct {
			id, authorID                                                              int64
			status, title, content, origin, sourceName, sourceURL, summary, sourceRef string
			pubAt                                                                     *time.Time
		}
		var snaps []snap
		for rows.Next() {
			var s snap
			if err := rows.Scan(&s.id, &s.authorID, &s.status, &s.title, &s.content, &s.origin, &s.sourceName, &s.sourceURL, &s.pubAt, &s.summary, &s.sourceRef); err != nil {
				t.Fatalf("scan legacy row: %v", err)
			}
			snaps = append(snaps, s)
		}
		if len(snaps) != 2 ||
			snaps[0].id != 101 || snaps[0].status != "published" || snaps[0].title != "存量已发布帖" || snaps[0].content != "存量正文一" || snaps[0].origin != "original" || snaps[0].pubAt != nil ||
			snaps[1].id != 102 || snaps[1].status != "hidden" || snaps[1].title != "存量隐藏帖" || snaps[1].content != "存量正文二" || snaps[1].origin != "original" || snaps[1].pubAt != nil {
			t.Fatalf("existing rows mutated unexpectedly: %+v", snaps)
		}

		// Verify all 6 CHECK constraints reject invalid rows.
		badInserts := []struct {
			name string
			sql  string
			args []any
		}{
			{
				name: "ck_community_post_origin",
				sql:  `insert into community_post(author_id,title,content,content_origin) values (1,'t','c','ai_generated')`,
			},
			{
				name: "ck_community_post_source_name",
				sql:  `insert into community_post(author_id,title,content,content_origin,source_name) values (1,'t','c','repost',$1)`,
				args: []any{strings.Repeat("源", 81)},
			},
			{
				name: "ck_community_post_source_url_http",
				sql:  `insert into community_post(author_id,title,content,content_origin,source_name,source_url) values (1,'t','c','repost','Steam','http://steamcommunity.com/id/a')`,
			},
			{
				name: "ck_community_post_source_url_js",
				sql:  `insert into community_post(author_id,title,content,content_origin,source_name,source_url) values (1,'t','c','repost','Steam','javascript:alert(1)')`,
			},
			{
				name: "ck_community_post_source_url_too_long",
				sql:  `insert into community_post(author_id,title,content,content_origin,source_name,source_url) values (1,'t','c','repost','Steam',$1)`,
				args: []any{"https://steamcommunity.com/" + strings.Repeat("a", 2040)},
			},
			{
				name: "ck_community_post_summary",
				sql:  `insert into community_post(author_id,title,content,summary) values (1,'t','c',$1)`,
				args: []any{strings.Repeat("摘", 301)},
			},
			{
				name: "ck_community_post_source_ref",
				sql:  `insert into community_post(author_id,title,content,source_ref) values (1,'t','c',$1)`,
				args: []any{strings.Repeat("r", 161)},
			},
			{
				name: "ck_consistency_original_with_source_name",
				sql:  `insert into community_post(author_id,title,content,content_origin,source_name) values (1,'t','c','original','Steam')`,
			},
			{
				name: "ck_consistency_original_with_source_date",
				sql:  `insert into community_post(author_id,title,content,content_origin,source_published_at) values (1,'t','c','original','2024-08-20')`,
			},
			{
				name: "ck_consistency_repost_blank_source_name",
				sql:  `insert into community_post(author_id,title,content,content_origin,source_name) values (1,'t','c','repost','   ')`,
			},
		}
		for _, tc := range badInserts {
			if _, err := pool.Exec(ctx, tc.sql, tc.args...); err == nil {
				t.Fatalf("constraint %s failed to reject invalid insert", tc.name)
			}
		}

		// Two ordinary posts with empty source_ref must coexist.
		store := NewStore(pool)
		d1, err := (entity.PostDraft{GameID: 1, Title: "普通帖1", Content: "正文1", ChannelKeys: []string{"game:1"}}).Normalize()
		if err != nil {
			t.Fatalf("normalize d1: %v", err)
		}
		d2, err := (entity.PostDraft{GameID: 1, Title: "普通帖2", Content: "正文2", ChannelKeys: []string{"game:1"}}).Normalize()
		if err != nil {
			t.Fatalf("normalize d2: %v", err)
		}
		if _, err := store.CreatePost(ctx, 1, d1); err != nil {
			t.Fatalf("create empty source_ref post 1: %v", err)
		}
		if _, err := store.CreatePost(ctx, 1, d2); err != nil {
			t.Fatalf("create empty source_ref post 2: %v", err)
		}

		// Concurrent CreateImportedPost with identical non-empty source_ref: exactly 1 succeeds, rest ErrConflict, zero orphan channel rows.
		const workers = 6
		const ref = "steam:review:413150:profiles:76561198000000001"
		pubDate := "2024-05-01"
		impDraft := entity.PostDraft{GameID: 1, GameSpecified: true, ChannelKeys: []string{"game:1"}, Title: "并发导入测试", Content: "测试内容超过十个字", Topics: []string{"游戏评测"}}
		impMeta := entity.ImportPostMeta{
			Status:    entity.StatusHidden,
			SourceRef: ref,
			Attribution: entity.PostAttribution{
				ContentOrigin:     entity.OriginRepost,
				SourceName:        "Steam 玩家原评",
				SourceURL:         "https://steamcommunity.com/profiles/76561198000000001/recommended/413150/",
				SourcePublishedAt: &pubDate,
			},
		}
		var wg sync.WaitGroup
		results := make(chan error, workers)
		var winnerID int64
		var mu sync.Mutex
		for i := 0; i < workers; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				p, createErr := store.CreateImportedPost(ctx, 1, impDraft, impMeta)
				if createErr == nil {
					mu.Lock()
					winnerID = p.ID
					mu.Unlock()
				}
				results <- createErr
			}()
		}
		wg.Wait()
		close(results)
		succeeded, conflicts := 0, 0
		for rErr := range results {
			switch {
			case rErr == nil:
				succeeded++
			case errors.Is(rErr, community.ErrConflict):
				conflicts++
			default:
				t.Fatalf("unexpected concurrent import error: %v", rErr)
			}
		}
		if succeeded != 1 || conflicts != workers-1 || winnerID <= 0 {
			t.Fatalf("expected 1 success and %d conflicts, got succeeded=%d conflicts=%d winnerID=%d", workers-1, succeeded, conflicts, winnerID)
		}
		var channelCount int
		if err := pool.QueryRow(ctx, `select count(*) from community_post_channel where post_id in (select id from community_post where source_ref=$1)`, ref).Scan(&channelCount); err != nil || channelCount != 1 {
			t.Fatalf("expected exactly 1 channel row for winner (no orphan rows), got %d err=%v", channelCount, err)
		}

		// Soft-deleting the imported post allows re-importing the same source_ref.
		if err := store.DeletePost(ctx, winnerID); err != nil {
			t.Fatalf("soft-delete winner: %v", err)
		}
		reimported, err := store.CreateImportedPost(ctx, 1, impDraft, impMeta)
		if err != nil || reimported.ID == winnerID {
			t.Fatalf("expected deleted post to allow re-import, got id=%d err=%v", reimported.ID, err)
		}

		// Rollback compatibility: old binary queries/inserts/updates using only 001-008 columns succeed cleanly.
		var oldID int64
		if err := pool.QueryRow(ctx, `
			insert into community_post(author_id, game_id, title, content, topics, hot_score)
			values (1, 1, '旧镜像写入', '旧镜像正文', '["游戏杂谈"]'::jsonb, 1.0)
			returning id`).Scan(&oldID); err != nil {
			t.Fatalf("old-binary INSERT failed: %v", err)
		}
		if _, err := pool.Exec(ctx, `update community_post set title='旧镜像更新' where id=$1`, oldID); err != nil {
			t.Fatalf("old-binary UPDATE failed: %v", err)
		}
		var oldTitle, oldStatus string
		if err := pool.QueryRow(ctx, `select title, status from community_post where id=$1`, oldID).Scan(&oldTitle, &oldStatus); err != nil || oldTitle != "旧镜像更新" || oldStatus != "published" {
			t.Fatalf("old-binary SELECT failed: title=%q status=%q err=%v", oldTitle, oldStatus, err)
		}
	})
}

type spyEmbeddingEnqueuer struct {
	mu  sync.Mutex
	ids []int64
}

func (s *spyEmbeddingEnqueuer) Enqueue(postID int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ids = append(s.ids, postID)
}

func (s *spyEmbeddingEnqueuer) snapshot() []int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]int64, len(s.ids))
	copy(out, s.ids)
	return out
}

func TestCommunityGovernanceAdminAndIsolation(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	pool, _ := openIsolatedTestDB(t, "v2_v3")
	if err := pg.Migrate(ctx, pool, mig.Files, pg.MigrationOptions{LockTimeout: 5 * time.Second}); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	if _, err := pool.Exec(ctx, `
		insert into user_account(id, user_name, display_name, role) values
			(1, 'author1', '玩家一', 'user'),
			(2, 'admin1', '管理员', 'admin');
		insert into game(id, slug, name, aliases) values
			(1, 'stardew-valley', 'Stardew Valley', '["星露谷物语","星露谷"]'::jsonb),
			(2, 'slay-the-spire', 'Slay the Spire', '["杀戮尖塔"]'::jsonb);
	`); err != nil {
		t.Fatalf("seed users/games: %v", err)
	}

	store := NewStore(pool)
	spy := &spyEmbeddingEnqueuer{}
	svc := community.NewService(store, nil).WithEmbeddingEnqueuer(spy)
	admin := auth.Principal{UserID: 2, Role: auth.RoleAdmin}

	// Create posts: 1 original published, 1 repost published (with L1+L2 comments & embedding), 1 official_notice hidden, 1 deleted.
	origPost, err := store.CreatePost(ctx, 1, mustNormalizeDraft(t, entity.PostDraft{
		GameID: 2, GameSpecified: true, ChannelKeys: []string{"game:2", "official:1"},
		Title: "杀戮尖塔原创心得", Content: "铁甲战士无限流构筑思路分享。", Topics: []string{"攻略心得"},
	}))
	if err != nil {
		t.Fatalf("create origPost: %v", err)
	}

	pubDate := "2024-06-15"
	repostPost, err := store.CreateImportedPost(ctx, 1,
		entity.PostDraft{
			GameID: 1, GameSpecified: true, ChannelKeys: []string{"game:1", "official:2"},
			Title: "Stardew Review", Content: "放松种田和钓鱼的治愈体验。", Topics: []string{"游戏评测"},
		},
		entity.ImportPostMeta{
			Status:    entity.StatusPublished,
			Summary:   "原始简介",
			SourceRef: "steam:review:413150:profiles:1001",
			Attribution: entity.PostAttribution{
				ContentOrigin:     entity.OriginRepost,
				SourceName:        "Steam 玩家原评",
				SourceURL:         "https://steamcommunity.com/profiles/1001/recommended/413150/",
				SourcePublishedAt: &pubDate,
			},
		},
	)
	if err != nil {
		t.Fatalf("create repostPost: %v", err)
	}
	if _, err := pool.Exec(ctx, `update community_post set is_pinned=true, is_featured=true, embedding=$2::vector where id=$1`,
		repostPost.ID, "[1"+strings.Repeat(",0", 1023)+"]"); err != nil {
		t.Fatalf("set flags & embedding: %v", err)
	}
	if err := store.Follow(ctx, 1, "game:1", true); err != nil {
		t.Fatalf("follow game:1: %v", err)
	}

	hiddenNotice, err := store.CreateImportedPost(ctx, 1,
		entity.PostDraft{
			GameID: 1, GameSpecified: true, ChannelKeys: []string{"game:1"},
			Title: "Stardew Update Hidden", Content: "隐藏公告完整正文内容，仅管理员可见。", Topics: []string{"游戏资讯"},
		},
		entity.ImportPostMeta{
			Status:    entity.StatusHidden,
			SourceRef: "steam:news:413150:gid99",
			Attribution: entity.PostAttribution{
				ContentOrigin: entity.OriginOfficialNotice,
				SourceName:    "Steam 游戏方公告",
			},
		},
	)
	if err != nil {
		t.Fatalf("create hiddenNotice: %v", err)
	}

	deletedPost, err := store.CreatePost(ctx, 1, mustNormalizeDraft(t, entity.PostDraft{
		GameID: 1, GameSpecified: true, ChannelKeys: []string{"game:1"},
		Title: "已删除帖", Content: "不该在后台列表出现", Topics: []string{"日常分享"},
	}))
	if err != nil {
		t.Fatalf("create deletedPost: %v", err)
	}
	if err := store.DeletePost(ctx, deletedPost.ID); err != nil {
		t.Fatalf("soft delete: %v", err)
	}

	// Comments: L1 published + L2 reply on repostPost; L1 hidden on origPost; L1 published on origPost (for cross-post mismatch).
	rootPublished, err := store.CreateComment(ctx, repostPost.ID, 1, "一级公开评论")
	if err != nil {
		t.Fatalf("create rootPublished: %v", err)
	}
	replyL2, err := store.CreateReply(ctx, repostPost.ID, 2, rootPublished.ID, rootPublished.ID, 1, "二级公开回复")
	if err != nil || replyL2.RootID != rootPublished.ID {
		t.Fatalf("create replyL2: %+v err=%v", replyL2, err)
	}
	rootOnOrig, err := store.CreateComment(ctx, origPost.ID, 1, "另一帖公开根评")
	if err != nil {
		t.Fatalf("create rootOnOrig: %v", err)
	}
	rootHiddenOnOrig, err := store.CreateComment(ctx, origPost.ID, 1, "另一帖隐藏根评")
	if err != nil {
		t.Fatalf("create rootHiddenOnOrig: %v", err)
	}
	if _, err := store.CreateReply(ctx, origPost.ID, 2, rootHiddenOnOrig.ID, rootHiddenOnOrig.ID, 1, "隐藏根评下的回复"); err != nil {
		t.Fatalf("create reply under hidden root: %v", err)
	}
	if _, err := store.ModerateComment(ctx, rootHiddenOnOrig.ID, entity.StatusHidden); err != nil {
		t.Fatalf("hide rootHiddenOnOrig: %v", err)
	}

	// --- V2 Real PG AdminListPosts & AdminUpdatePost ---
	allPage, err := svc.AdminListPosts(ctx, admin, community.AdminListPostsInput{Limit: 10})
	if err != nil || len(allPage.Items) != 3 {
		t.Fatalf("expected 3 non-deleted admin posts, got %d err=%v", len(allPage.Items), err)
	}
	for _, it := range allPage.Items {
		if it.ID == deletedPost.ID {
			t.Fatalf("deleted post leaked into AdminListPosts")
		}
	}

	// Filter by status=hidden + channelKey=game:1
	hiddenPage, err := svc.AdminListPosts(ctx, admin, community.AdminListPostsInput{Status: "hidden", ChannelKey: "game:1", Limit: 10})
	if err != nil || len(hiddenPage.Items) != 1 || hiddenPage.Items[0].ID != hiddenNotice.ID {
		t.Fatalf("hidden+channel filter mismatch: %+v err=%v", hiddenPage.Items, err)
	}

	// Filter by contentOrigin=repost
	repostPage, err := svc.AdminListPosts(ctx, admin, community.AdminListPostsInput{ContentOrigin: "repost", Limit: 10})
	if err != nil || len(repostPage.Items) != 1 || repostPage.Items[0].ID != repostPost.ID {
		t.Fatalf("origin filter mismatch: %+v err=%v", repostPage.Items, err)
	}

	// Search by #ID and pure digits
	for _, q := range []string{fmt.Sprintf("#%d", hiddenNotice.ID), fmt.Sprintf("%d", hiddenNotice.ID)} {
		byID, err := svc.AdminListPosts(ctx, admin, community.AdminListPostsInput{Query: q, Limit: 10})
		if err != nil || len(byID.Items) == 0 || byID.Items[0].ID != hiddenNotice.ID {
			t.Fatalf("query %q did not return #%d first: %+v err=%v", q, hiddenNotice.ID, byID.Items, err)
		}
	}
	// Search by Chinese alias & source_name
	byAlias, err := svc.AdminListPosts(ctx, admin, community.AdminListPostsInput{Query: "星露谷物语", Limit: 10})
	if err != nil || len(byAlias.Items) != 2 {
		t.Fatalf("admin alias search expected 2 posts, got %d err=%v", len(byAlias.Items), err)
	}
	bySource, err := svc.AdminListPosts(ctx, admin, community.AdminListPostsInput{Query: "Steam 游戏方公告", Limit: 10})
	if err != nil || len(bySource.Items) != 1 || bySource.Items[0].ID != hiddenNotice.ID {
		t.Fatalf("admin source_name search mismatch: %+v err=%v", bySource.Items, err)
	}

	// Pagination across admin posts with limit=1
	var collected []int64
	cursor := ""
	for i := 0; i < 5; i++ {
		p, pErr := svc.AdminListPosts(ctx, admin, community.AdminListPostsInput{Limit: 1, Cursor: cursor})
		if pErr != nil {
			t.Fatalf("admin page %d: %v", i, pErr)
		}
		for _, item := range p.Items {
			collected = append(collected, item.ID)
		}
		if p.NextCursor == "" {
			break
		}
		cursor = p.NextCursor
	}
	if len(collected) != 3 {
		t.Fatalf("admin pagination expected 3 unique posts, got %v", collected)
	}

	// AdminUpdatePost: update U6 fields on repostPost (omitting optional sourceUrl & sourcePublishedAt), verify protected columns untouched.
	origCreatedAt := repostPost.CreatedAt
	origContent := repostPost.Content
	updated, err := svc.AdminUpdatePost(ctx, admin, repostPost.ID, entity.AdminPostUpdate{
		Title:   "《星露谷物语》编辑润色标题",
		Summary: "适合放松的种田小评",
		Topics:  []string{"游戏评测", "日常分享"},
		Attribution: entity.PostAttribution{
			ContentOrigin: entity.OriginRepost,
			SourceName:    "Steam 社区玩家",
			// SourceURL and SourcePublishedAt intentionally omitted
		},
		Status: entity.StatusPublished,
	})
	if err != nil {
		t.Fatalf("AdminUpdatePost: %v", err)
	}
	if updated.Title != "《星露谷物语》编辑润色标题" || updated.Summary != "适合放松的种田小评" ||
		updated.ContentOrigin != entity.OriginRepost || updated.SourceName != "Steam 社区玩家" ||
		updated.SourceURL != "" || updated.SourcePublishedAt != nil {
		t.Fatalf("AdminUpdatePost fields mismatch: %+v", updated)
	}
	if updated.Author.ID != 1 || !updated.CreatedAt.Equal(origCreatedAt) || updated.Content != origContent ||
		updated.Game == nil || updated.Game.ID != 1 || len(updated.Channels) != 2 || !updated.IsPinned || !updated.IsFeatured {
		t.Fatalf("AdminUpdatePost mutated protected fields: %+v", updated)
	}
	var dbSourceRef string
	if err := pool.QueryRow(ctx, `select source_ref from community_post where id=$1`, repostPost.ID).Scan(&dbSourceRef); err != nil || dbSourceRef != "steam:review:413150:profiles:1001" {
		t.Fatalf("AdminUpdatePost mutated source_ref: %q err=%v", dbSourceRef, err)
	}
	// Editing a published post must enqueue embedding once.
	if got := spy.snapshot(); len(got) != 1 || got[0] != repostPost.ID {
		t.Fatalf("expected 1 enqueue on editing published post, got %v", got)
	}
	// Updating deleted post must return ErrNotFound.
	if _, err := svc.AdminUpdatePost(ctx, admin, deletedPost.ID, entity.AdminPostUpdate{
		Title: "不可改", Attribution: entity.PostAttribution{ContentOrigin: entity.OriginOriginal}, Status: entity.StatusPublished,
	}); !errors.Is(err, community.ErrNotFound) {
		t.Fatalf("expected ErrNotFound updating deleted post, got %v", err)
	}

	// --- V3 Hidden Isolation, ListReplies Counterexamples (Store + HTTP), and Single-Post Enqueue ---
	// Transition repostPost published -> hidden: enqueue must NOT fire.
	if _, err := svc.ModeratePost(ctx, admin, repostPost.ID, "hidden"); err != nil {
		t.Fatalf("hide repostPost: %v", err)
	}
	if got := spy.snapshot(); len(got) != 1 {
		t.Fatalf("published->hidden must not enqueue embedding, got %v", got)
	}

	// hidden -> hidden edit must NOT enqueue.
	if _, err := svc.AdminUpdatePost(ctx, admin, hiddenNotice.ID, entity.AdminPostUpdate{
		Title:       "隐藏公告微调",
		Attribution: entity.PostAttribution{ContentOrigin: entity.OriginOfficialNotice, SourceName: "Steam 游戏方公告"},
		Status:      entity.StatusHidden,
	}); err != nil {
		t.Fatalf("hidden->hidden update: %v", err)
	}
	if got := spy.snapshot(); len(got) != 1 {
		t.Fatalf("hidden->hidden must not enqueue embedding, got %v", got)
	}

	// Verify complete public isolation of hidden repostPost across ListPosts, GetPost, 3 recall channels, topics, ListComments, ListReplies.
	for _, sortMode := range []string{"latest", "hot", "featured", "recommend"} {
		page, err := svc.ListPosts(ctx, community.ListPostsInput{ViewerID: 1, Sort: sortMode, Limit: 20})
		if err != nil {
			t.Fatalf("public ListPosts(%s): %v", sortMode, err)
		}
		for _, it := range page.Items {
			if it.ID == repostPost.ID || it.ID == hiddenNotice.ID {
				t.Fatalf("hidden post #%d leaked into public ListPosts(%s)", it.ID, sortMode)
			}
		}
	}
	if _, err := svc.GetPost(ctx, repostPost.ID, 1); !errors.Is(err, community.ErrNotFound) {
		t.Fatalf("public GetPost on hidden post expected ErrNotFound, got %v", err)
	}
	vec := make([]float32, 1024)
	vec[0] = 1
	sem, err := store.RecallSemanticPosts(ctx, 1, vec, community.PostFilter{}, 10)
	if err != nil || len(sem) != 0 {
		t.Fatalf("hidden post leaked into RecallSemanticPosts: %+v err=%v", sem, err)
	}
	aff, err := store.RecallAffinityPosts(ctx, 1, []int64{1}, []string{"游戏评测"}, community.PostFilter{}, 10)
	if err != nil || len(aff) != 0 {
		t.Fatalf("hidden post leaked into RecallAffinityPosts: %+v err=%v", aff, err)
	}
	exp, err := store.RecallExplorePosts(ctx, 1, community.PostFilter{ChannelKey: "game:1"}, 10)
	if err != nil || len(exp) != 0 {
		t.Fatalf("hidden post leaked into RecallExplorePosts: %+v err=%v", exp, err)
	}
	topics, err := store.Topics(ctx, "game:1", "游戏评测", 10)
	if err != nil {
		t.Fatalf("Topics: %v", err)
	}
	for _, tc := range topics {
		if tc.Name == "游戏评测" && tc.Count != 0 {
			t.Fatalf("hidden post leaked into topic count: %+v", tc)
		}
	}
	if _, err := store.ListComments(ctx, community.CommentFilter{PostID: repostPost.ID, Limit: 10}); !errors.Is(err, community.ErrNotFound) {
		t.Fatalf("ListComments on hidden post expected ErrNotFound, got %v", err)
	}
	if _, err := store.ListReplies(ctx, repostPost.ID, rootPublished.ID, community.Cursor{}, 10); !errors.Is(err, community.ErrNotFound) {
		t.Fatalf("ListReplies on hidden parent post expected ErrNotFound, got %v", err)
	}
	if _, err := store.ListReplies(ctx, origPost.ID, rootHiddenOnOrig.ID, community.Cursor{}, 10); !errors.Is(err, community.ErrNotFound) {
		t.Fatalf("ListReplies on hidden root comment expected ErrNotFound, got %v", err)
	}
	if _, err := store.ListReplies(ctx, origPost.ID, rootPublished.ID, community.Cursor{}, 10); !errors.Is(err, community.ErrNotFound) {
		t.Fatalf("ListReplies on cross-post mismatch expected ErrNotFound, got %v", err)
	}

	// Verify HTTP 404 for all 3 ListReplies counterexamples via real entry router.
	router := server.Default()
	communityentry.NewHTTP(svc, nil, "https://play.example").Register(router)
	httpChecks := []struct {
		name string
		path string
	}{
		{"hidden parent post", fmt.Sprintf("/api/community/posts/%d/comments?rootId=%d", repostPost.ID, rootPublished.ID)},
		{"hidden root comment", fmt.Sprintf("/api/community/posts/%d/comments?rootId=%d", origPost.ID, rootHiddenOnOrig.ID)},
		{"cross-post root mismatch", fmt.Sprintf("/api/community/posts/%d/comments?rootId=%d", origPost.ID, rootPublished.ID)},
		{"cross-post reverse mismatch", fmt.Sprintf("/api/community/posts/%d/comments?rootId=%d", repostPost.ID, rootOnOrig.ID)},
	}
	for _, tc := range httpChecks {
		resp := ut.PerformRequest(router.Engine, "GET", tc.path, nil)
		if resp.Code != 404 {
			t.Fatalf("HTTP %s (%s) expected 404, got %d body=%s", tc.name, tc.path, resp.Code, resp.Body.String())
		}
	}

	// hidden -> published must enqueue once and restore visibility across public endpoints + replies.
	if _, err := svc.ModeratePost(ctx, admin, repostPost.ID, "published"); err != nil {
		t.Fatalf("re-publish repostPost: %v", err)
	}
	if got := spy.snapshot(); len(got) != 2 || got[1] != repostPost.ID {
		t.Fatalf("expected enqueue on hidden->published, got %v", got)
	}
	if gotPost, err := svc.GetPost(ctx, repostPost.ID, 1); err != nil || gotPost.ID != repostPost.ID {
		t.Fatalf("re-published post should be publicly visible: %+v err=%v", gotPost, err)
	}
	replies, err := store.ListReplies(ctx, repostPost.ID, rootPublished.ID, community.Cursor{}, 10)
	if err != nil || len(replies) != 1 || replies[0].ID != replyL2.ID {
		t.Fatalf("expected L2 reply restored after republish, got %+v err=%v", replies, err)
	}

	// Service with nil enqueuer must not panic on ModeratePost / AdminUpdatePost to published.
	nilEnqueuerSvc := community.NewService(store, nil)
	if _, err := nilEnqueuerSvc.ModeratePost(ctx, admin, hiddenNotice.ID, "published"); err != nil {
		t.Fatalf("nil enqueuer ModeratePost: %v", err)
	}
	if _, err := nilEnqueuerSvc.AdminUpdatePost(ctx, admin, hiddenNotice.ID, entity.AdminPostUpdate{
		Title:       "无向量入队器编辑",
		Attribution: entity.PostAttribution{ContentOrigin: entity.OriginOfficialNotice, SourceName: "Steam 游戏方公告"},
		Status:      entity.StatusPublished,
	}); err != nil {
		t.Fatalf("nil enqueuer AdminUpdatePost: %v", err)
	}
}

func TestCommunityGovernanceSearchRanking(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	pool, _ := openIsolatedTestDB(t, "v4_search")
	if err := pg.Migrate(ctx, pool, mig.Files, pg.MigrationOptions{LockTimeout: 5 * time.Second}); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	if _, err := pool.Exec(ctx, `
		insert into user_account(id, user_name, display_name) values (1, 'seeker', '搜索玩家');
		insert into game(id, slug, name, aliases) values
			(1, 'stardew-valley', 'Stardew Valley', '["星露谷物语","星露谷"]'::jsonb),
			(2, 'slay-the-spire', 'Slay the Spire', '["杀戮尖塔"]'::jsonb),
			(3, 'helldivers-2', 'HELLDIVERS 2', '["绝地潜兵2"]'::jsonb);
	`); err != nil {
		t.Fatalf("seed search games: %v", err)
	}

	store := NewStore(pool)
	svc := community.NewService(store, nil)

	// 3 Stardew Valley posts with English/plain titles so Chinese alias match comes strictly from game.aliases.
	var svIDs []int64
	for i := 1; i <= 3; i++ {
		p, err := store.CreatePost(ctx, 1, mustNormalizeDraft(t, entity.PostDraft{
			GameID: 1, GameSpecified: true, ChannelKeys: []string{"game:1"},
			Title:   fmt.Sprintf("Cozy Farm Log #%d", i),
			Content: fmt.Sprintf("Spring day %d watering crops and fishing by the lake.", i),
			Topics:  []string{"游戏评测"},
		}))
		if err != nil {
			t.Fatalf("create sv post %d: %v", i, err)
		}
		svIDs = append(svIDs, p.ID)
	}

	// Strong counterexample: Helldivers 2 featured + super high hot_score + followed channel + exact vector match,
	// mentioning 星露谷物语 ONLY in content.
	hdCounterexample, err := store.CreatePost(ctx, 1, mustNormalizeDraft(t, entity.PostDraft{
		GameID: 3, GameSpecified: true, ChannelKeys: []string{"game:3"},
		Title:   "虫族高难配装心得",
		Content: "刚玩完星露谷物语放松一下，回来继续打绝地潜兵高难虫潮，火力拉满。",
		Topics:  []string{"攻略心得"},
	}))
	if err != nil {
		t.Fatalf("create helldivers counterexample: %v", err)
	}

	// Slay the Spire post linked via channel.
	stsPost, err := store.CreatePost(ctx, 1, mustNormalizeDraft(t, entity.PostDraft{
		GameID: 2, GameSpecified: true, ChannelKeys: []string{"game:2"},
		Title:   "Ascension 20 Guide",
		Content: "Card draw engine notes.",
		Topics:  []string{"攻略心得"},
	}))
	if err != nil {
		t.Fatalf("create stsPost: %v", err)
	}

	// Summary-only match & literal '%' / '_' post.
	specialPost, err := store.CreateImportedPost(ctx, 1,
		entity.PostDraft{
			GameID: 2, GameSpecified: true, ChannelKeys: []string{"game:2"},
			Title:   "数值机制笔记",
			Content: "暴击概率提升 100% 且保留 under_score 标识符。",
			Topics:  []string{"攻略心得"},
		},
		entity.ImportPostMeta{
			Status:    entity.StatusPublished,
			Summary:   "独家像素农场指南摘要",
			SourceRef: "steam:review:646570:profiles:special",
			Attribution: entity.PostAttribution{
				ContentOrigin: entity.OriginRepost,
				SourceName:    "Steam 玩家原评",
			},
		},
	)
	if err != nil {
		t.Fatalf("create specialPost: %v", err)
	}

	// Hidden Stardew Valley post (must NEVER appear).
	hiddenSV, err := store.CreateImportedPost(ctx, 1,
		entity.PostDraft{
			GameID: 1, GameSpecified: true, ChannelKeys: []string{"game:1"},
			Title:   "星露谷物语隐藏评测",
			Content: "这是一篇隐藏的星露谷物语评测。",
			Topics:  []string{"游戏评测"},
		},
		entity.ImportPostMeta{
			Status:      entity.StatusHidden,
			SourceRef:   "steam:review:413150:profiles:hidden",
			Attribution: entity.PostAttribution{ContentOrigin: entity.OriginRepost, SourceName: "Steam 玩家原评"},
		},
	)
	if err != nil {
		t.Fatalf("create hiddenSV: %v", err)
	}

	// Give counterexample massive hot_score, is_featured=true, user follow & identical vector to user's recent event.
	vecStrong := "[1,0" + strings.Repeat(",0", 1022) + "]"
	vecMild := "[0.7,0.7" + strings.Repeat(",0", 1022) + "]"
	if _, err := pool.Exec(ctx, `update community_post set is_featured=true, hot_score=99999.0, embedding=$2::vector where id=$1`, hdCounterexample.ID, vecStrong); err != nil {
		t.Fatalf("configure counterexample hot_score & embedding: %v", err)
	}
	if _, err := pool.Exec(ctx, `update community_post set hot_score=1.0, embedding=$2::vector where id=any($1::bigint[])`, svIDs, vecMild); err != nil {
		t.Fatalf("configure sv hot_score & embeddings: %v", err)
	}
	if err := store.Follow(ctx, 1, "game:3", true); err != nil {
		t.Fatalf("follow game:3: %v", err)
	}
	// Ensure user 1 has a recent event with embedding pointing directly at hdCounterexample's vector.
	if _, err := pool.Exec(ctx, `insert into community_event(user_id, post_id, event_type, weight) values (1, $1, 'like', 5.0)`, hdCounterexample.ID); err != nil {
		t.Fatalf("insert user event: %v", err)
	}

	// Directly verify all 3 recommend recall channels execute and tag PrimaryMatch accurately.
	userVec := make([]float32, 1024)
	userVec[0] = 1
	qFilter := community.PostFilter{ViewerID: 1, Query: "星露谷物语"}
	semRes, err := store.RecallSemanticPosts(ctx, 1, userVec, qFilter, 10)
	if err != nil || len(semRes) != 4 || !semRes[0].PrimaryMatch || semRes[3].Post.ID != hdCounterexample.ID || semRes[3].PrimaryMatch {
		t.Fatalf("RecallSemanticPosts primary ordering mismatch: %+v err=%v", semRes, err)
	}
	affRes, err := store.RecallAffinityPosts(ctx, 1, []int64{1, 3}, []string{"游戏评测", "攻略心得"}, qFilter, 10)
	if err != nil || len(affRes) != 4 || !affRes[0].PrimaryMatch || affRes[3].Post.ID != hdCounterexample.ID || affRes[3].PrimaryMatch {
		t.Fatalf("RecallAffinityPosts primary ordering mismatch: %+v err=%v", affRes, err)
	}
	expRes, err := store.RecallExplorePosts(ctx, 1, qFilter, 10)
	if err != nil || len(expRes) != 4 || !expRes[0].PrimaryMatch || expRes[3].Post.ID != hdCounterexample.ID || expRes[3].PrimaryMatch {
		t.Fatalf("RecallExplorePosts primary ordering mismatch: %+v err=%v", expRes, err)
	}

	// Across latest, hot, and recommend: paginate with limit=1 across >=4 pages;
	// all 3 Stardew Valley posts must precede hdCounterexample, zero duplicates, zero missing, zero hidden.
	svSet := map[int64]bool{svIDs[0]: true, svIDs[1]: true, svIDs[2]: true}
	for _, mode := range []string{"latest", "hot", "recommend"} {
		var ids []int64
		seen := map[int64]bool{}
		cursor := ""
		for pageNum := 0; pageNum < 6; pageNum++ {
			page, err := svc.ListPosts(ctx, community.ListPostsInput{
				ViewerID: 1,
				Sort:     mode,
				Query:    "星露谷物语",
				Limit:    1,
				Cursor:   cursor,
			})
			if err != nil {
				t.Fatalf("ListPosts(%s, page=%d): %v", mode, pageNum, err)
			}
			for _, item := range page.Items {
				if item.ID == hiddenSV.ID {
					t.Fatalf("hidden post leaked in mode=%s", mode)
				}
				if seen[item.ID] {
					t.Fatalf("duplicate post #%d in mode=%s across pages", item.ID, mode)
				}
				seen[item.ID] = true
				ids = append(ids, item.ID)
			}
			if page.NextCursor == "" {
				break
			}
			cursor = page.NextCursor
		}
		if len(ids) != 4 {
			t.Fatalf("mode=%s expected 4 total hits, got %v", mode, ids)
		}
		for i := 0; i < 3; i++ {
			if !svSet[ids[i]] {
				t.Fatalf("mode=%s rank %d expected Stardew Valley primary hit, got order=%v (counterexample=%d)", mode, i, ids, hdCounterexample.ID)
			}
		}
		if ids[3] != hdCounterexample.ID {
			t.Fatalf("mode=%s expected counterexample #%d last, got %v", mode, hdCounterexample.ID, ids)
		}
	}

	// Case-insensitive English name, slug, alias, summary, literal '%' and literal '_'.
	cases := []struct {
		query   string
		wantIDs []int64
	}{
		{"stardew valley", svIDs},
		{"stardew-valley", svIDs},
		{"杀戮尖塔", []int64{stsPost.ID, specialPost.ID}},
		{"独家像素农场指南", []int64{specialPost.ID}},
		{"%", []int64{specialPost.ID}},
		{"_", []int64{specialPost.ID}},
	}
	for _, tc := range cases {
		page, err := svc.ListPosts(ctx, community.ListPostsInput{ViewerID: 1, Sort: "latest", Query: tc.query, Limit: 20})
		if err != nil {
			t.Fatalf("query %q: %v", tc.query, err)
		}
		gotSet := map[int64]bool{}
		for _, it := range page.Items {
			gotSet[it.ID] = true
		}
		for _, wantID := range tc.wantIDs {
			if !gotSet[wantID] {
				t.Fatalf("query %q missing expected post #%d, got %+v", tc.query, wantID, gotSet)
			}
		}
		if tc.query == "%" || tc.query == "_" {
			if len(page.Items) != 1 || page.Items[0].ID != specialPost.ID {
				t.Fatalf("literal wildcard query %q matched unexpected posts: %+v", tc.query, page.Items)
			}
		}
	}

	// Empty query keyset cursor works cleanly; cross-mode and malformed cursors return ErrInvalidInput.
	emptyPage1, err := svc.ListPosts(ctx, community.ListPostsInput{Sort: "latest", Limit: 2})
	if err != nil || emptyPage1.NextCursor == "" || strings.HasPrefix(emptyPage1.NextCursor, "o.") {
		t.Fatalf("expected keyset cursor for empty query latest, got %+v err=%v", emptyPage1, err)
	}
	emptyPage2, err := svc.ListPosts(ctx, community.ListPostsInput{Sort: "latest", Limit: 2, Cursor: emptyPage1.NextCursor})
	if err != nil || len(emptyPage2.Items) == 0 {
		t.Fatalf("keyset page 2 failed: %+v err=%v", emptyPage2, err)
	}
	if _, err := svc.ListPosts(ctx, community.ListPostsInput{Sort: "latest", Query: "星露谷物语", Limit: 2, Cursor: emptyPage1.NextCursor}); !errors.Is(err, community.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for keyset cursor passed to search mode, got %v", err)
	}
	if _, err := svc.ListPosts(ctx, community.ListPostsInput{Sort: "latest", Limit: 2, Cursor: "o.1"}); !errors.Is(err, community.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for offset cursor passed to empty-query latest, got %v", err)
	}
	if _, err := svc.ListPosts(ctx, community.ListPostsInput{Sort: "latest", Query: "星露谷物语", Limit: 2, Cursor: "malformed-cursor"}); !errors.Is(err, community.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for malformed cursor, got %v", err)
	}
}

func mustNormalizeDraft(t *testing.T, draft entity.PostDraft) entity.PostDraft {
	t.Helper()
	norm, err := draft.Normalize()
	if err != nil {
		t.Fatalf("normalize draft %q: %v", draft.Title, err)
	}
	return norm
}
