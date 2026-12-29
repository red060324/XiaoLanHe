package eino

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	pg "github.com/red060324/XiaoLanHe/internal/adapter/postgres"
	"github.com/red060324/XiaoLanHe/internal/community/entity"
	communitypg "github.com/red060324/XiaoLanHe/internal/community/repository/postgres"
	community "github.com/red060324/XiaoLanHe/internal/community/usecase"
	"github.com/red060324/XiaoLanHe/internal/platform/auth"
	mig "github.com/red060324/XiaoLanHe/migrations/postgres"
)

func TestForumAdapterAliasSearchAndHiddenIsolationPostgres(t *testing.T) {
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
	dbName := "xlh_forum_" + hex.EncodeToString(rnd[:])

	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	adminPool, err := pgxpool.New(ctx, baseDSN)
	if err != nil {
		t.Fatalf("open admin pool: %v", err)
	}
	if _, err := adminPool.Exec(ctx, `CREATE DATABASE `+dbName); err != nil {
		adminPool.Close()
		t.Fatalf("create database: %v", err)
	}
	u.Path = "/" + dbName
	pool, err := pgxpool.New(ctx, u.String())
	if err != nil {
		_, _ = adminPool.Exec(context.Background(), `DROP DATABASE IF EXISTS `+dbName+` WITH (FORCE)`)
		adminPool.Close()
		t.Fatalf("open isolated pool: %v", err)
	}
	t.Cleanup(func() {
		pool.Close()
		dropCtx, dropCancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer dropCancel()
		_, _ = adminPool.Exec(dropCtx, `DROP DATABASE IF EXISTS `+dbName+` WITH (FORCE)`)
		adminPool.Close()
	})

	if err := pg.Migrate(ctx, pool, mig.Files, pg.MigrationOptions{LockTimeout: 5 * time.Second}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		insert into user_account(id, user_name, display_name) values (1, 'reviewer', '评测玩家');
		insert into game(id, slug, name, aliases) values
			(1, 'stardew-valley', 'Stardew Valley', '["星露谷物语","星露谷"]'::jsonb),
			(2, 'helldivers-2', 'HELLDIVERS 2', '["绝地潜兵2"]'::jsonb);
	`); err != nil {
		t.Fatalf("seed games: %v", err)
	}

	store := communitypg.NewStore(pool)
	svc := community.NewService(store, nil)
	adapter := NewForumAdapter(svc)
	admin := auth.Principal{UserID: 1, Role: auth.RoleAdmin}

	svDraft, err := (entity.PostDraft{
		GameID: 1, GameSpecified: true, ChannelKeys: []string{"game:1"},
		Title:   "Relaxing Valley Life Review",
		Content: "Spending evenings farming, fishing, and befriending townsfolk feels genuinely calming.",
		Topics:  []string{"游戏评测"},
	}).Normalize()
	if err != nil {
		t.Fatalf("normalize svDraft: %v", err)
	}
	svPost, err := store.CreatePost(ctx, 1, svDraft)
	if err != nil {
		t.Fatalf("create svPost: %v", err)
	}

	hdDraft, err := (entity.PostDraft{
		GameID: 2, GameSpecified: true, ChannelKeys: []string{"game:2"},
		Title:   "虫潮高难配装",
		Content: "平时打累了星露谷物语就来绝地潜兵2刷虫子。",
		Topics:  []string{"攻略心得"},
	}).Normalize()
	if err != nil {
		t.Fatalf("normalize hdDraft: %v", err)
	}
	hdPost, err := store.CreatePost(ctx, 1, hdDraft)
	if err != nil {
		t.Fatalf("create hdPost: %v", err)
	}
	if _, err := pool.Exec(ctx, `update community_post set is_featured=true, hot_score=50000 where id=$1`, hdPost.ID); err != nil {
		t.Fatalf("boost hdPost: %v", err)
	}

	hiddenPost, err := store.CreateImportedPost(ctx, 1,
		entity.PostDraft{
			GameID: 1, GameSpecified: true, ChannelKeys: []string{"game:1"},
			Title:   "星露谷物语待审帖",
			Content: "待审状态绝不能被助手检索返回。",
			Topics:  []string{"游戏评测"},
		},
		entity.ImportPostMeta{
			Status:      entity.StatusHidden,
			SourceRef:   "steam:review:413150:profiles:forum_hidden",
			Attribution: entity.PostAttribution{ContentOrigin: entity.OriginRepost, SourceName: "Steam 玩家原评"},
		},
	)
	if err != nil {
		t.Fatalf("create hiddenPost: %v", err)
	}

	evidence, err := adapter.SearchForum(ctx, "《星露谷物语》社区玩家口碑怎么样", 5)
	if err != nil {
		t.Fatalf("SearchForum: %v", err)
	}
	if len(evidence) < 2 {
		t.Fatalf("expected >=2 evidence items, got %+v", evidence)
	}
	wantFirstURL := fmt.Sprintf("/api/community/posts/%d", svPost.ID)
	if evidence[0].URL != wantFirstURL {
		t.Fatalf("expected Stardew Valley primary hit (%s) first, got %+v", wantFirstURL, evidence)
	}
	hiddenURL := fmt.Sprintf("/api/community/posts/%d", hiddenPost.ID)
	for _, ev := range evidence {
		if ev.URL == hiddenURL {
			t.Fatalf("hidden post leaked into ForumAdapter.SearchForum: %+v", ev)
		}
	}

	// Hide svPost and verify immediate isolation in ForumAdapter.
	if _, err := svc.ModeratePost(ctx, admin, svPost.ID, "hidden"); err != nil {
		t.Fatalf("hide svPost: %v", err)
	}
	afterHide, err := adapter.SearchForum(ctx, "《星露谷物语》社区玩家口碑怎么样", 5)
	if err != nil {
		t.Fatalf("SearchForum after hide: %v", err)
	}
	for _, ev := range afterHide {
		if ev.URL == wantFirstURL || ev.URL == hiddenURL {
			t.Fatalf("hidden post #%d still returned by ForumAdapter: %+v", svPost.ID, ev)
		}
	}
}
