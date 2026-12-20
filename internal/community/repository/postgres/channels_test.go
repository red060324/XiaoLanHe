package postgres

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	pg "github.com/red060324/XiaoLanHe/internal/adapter/postgres"
	"github.com/red060324/XiaoLanHe/internal/community/entity"
	community "github.com/red060324/XiaoLanHe/internal/community/usecase"
	mig "github.com/red060324/XiaoLanHe/migrations/postgres"
)

func TestCommunityUpgrade(t *testing.T) {
	dsn := os.Getenv("XLH_COMMUNITY_EMPTY_TEST_DSN")
	if dsn == "" {
		t.Skip("requires an empty disposable database")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	var empty bool
	check(pool.QueryRow(ctx, "select to_regclass('user_account') is null").Scan(&empty))
	if !empty {
		t.Fatal("test database already populated")
	}
	old := fstest.MapFS{}
	entries, err := mig.Files.ReadDir(".")
	check(err)
	for _, e := range entries {
		if e.Name() < "004" {
			b, err := mig.Files.ReadFile(e.Name())
			check(err)
			old[e.Name()] = &fstest.MapFile{Data: b}
		}
	}
	check(pg.Migrate(ctx, pool, old, pg.MigrationOptions{}))
	_, err = pool.Exec(ctx, `insert into user_account(user_name) values('v3');
 insert into game(slug,name) select 'game-'||i,'Game '||i from generate_series(1,30)i;
 update game set aliases='["别名"]' where id=29;
 insert into community_post(author_id,game_id,title,content) values(1,1,'old','text'),(1,null,'chat','text');`)
	check(err)
	lock, err := pool.Begin(ctx)
	check(err)
	defer lock.Rollback(ctx)
	_, err = lock.Exec(ctx, "lock table community_post in row exclusive mode")
	check(err)
	short, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	err = pg.Migrate(short, pool, mig.Files, pg.MigrationOptions{})
	if err == nil || !errors.Is(short.Err(), context.DeadlineExceeded) {
		t.Fatalf("expected migration deadline under incompatible lock, got %v", err)
	}
	t.Log("lock failure", err)
	check(lock.Rollback(ctx))
	assertRollback := func() {
		t.Helper()
		observer, err := pgxpool.New(ctx, dsn)
		check(err)
		defer observer.Close()
		var intact bool
		check(observer.QueryRow(ctx, `select to_regclass('community_post_channel') is null
			and to_regclass('official_channel') is null and (select count(*)=3 from schema_migration)
			and (select count(*)=2 from community_post)
			and exists(select from community_post where title='old' and content='text' and game_id=1)
			and exists(select from community_post where title='chat' and content='text' and game_id is null)`).Scan(&intact))
		if !intact {
			t.Fatal("migration left partial data or changed old rows")
		}
	}
	assertRollback()

	// Inject a failure only in this in-memory copy after the real backfill.
	const name = "004_community_channels.sql"
	ddl, err := mig.Files.ReadFile(name)
	check(err)
	old[name] = &fstest.MapFile{Data: append(ddl, []byte(`
		DO $$ DECLARE n int; BEGIN
			SELECT count(*) INTO n FROM community_post_channel;
			RAISE EXCEPTION 'test backfilled % rows', n;
		END $$;`)...)}
	err = pg.Migrate(ctx, pool, old, pg.MigrationOptions{})
	if err == nil || !strings.Contains(err.Error(), "test backfilled 1 rows") {
		t.Fatalf("expected failure after backfill, got %v", err)
	}
	t.Log("backfill failure", err)
	assertRollback()
	start := time.Now()
	check(pg.Migrate(ctx, pool, mig.Files, pg.MigrationOptions{}))
	t.Log("upgrade", time.Since(start))
	check(pg.Migrate(ctx, pool, mig.Files, pg.MigrationOptions{}))
	s := NewStore(pool)
	for id, n := range map[int64]int{1: 1, 2: 0} {
		p, e := s.GetPost(ctx, id, 1, false)
		check(e)
		if len(p.Channels) != n {
			t.Fatal(p)
		}
	}
	list, e := s.Channels(ctx, community.ChannelFilter{View: "all", Query: "别名", Limit: 10})
	check(e)
	if len(list) != 1 || list[0].Key != "game:29" || list[0].PostCount != 0 {
		t.Fatal(list)
	}
	c, e := s.SaveChannel(ctx, 0, entity.Channel{Name: "测评", Enabled: true})
	check(e)
	errs := make(chan error, 4)
	for i := 0; i < 4; i++ {
		go func() { errs <- s.Follow(ctx, 1, c.Key, true) }()
	}
	for i := 0; i < 4; i++ {
		check(<-errs)
	}
	list, e = s.Channels(ctx, community.ChannelFilter{ViewerID: 1, View: "following", Limit: 10})
	check(e)
	if len(list) != 1 {
		t.Fatal(list)
	}
	d, e := (entity.PostDraft{Title: "标题", Content: "test #test", Topics: []string{"#Test"}, ChannelKeys: []string{c.Key, "game:29"}}).Normalize()
	check(e)
	p, e := s.CreatePost(ctx, 1, d)
	check(e)
	if p.Game.ID != 29 || len(p.Channels) != 2 || !p.Channels[0].Followed {
		t.Fatal(p)
	}
	_, e = pool.Exec(ctx, "update community_post set is_featured=true,embedding=$2::vector where id=$1", p.ID, "[1"+strings.Repeat(",0", 1023)+"]")
	check(e)
	_, e = s.SetBookmark(ctx, p.ID, 1, true)
	check(e)
	f := community.PostFilter{ViewerID: 1, Topic: "test", FeaturedOnly: true, Limit: 10}
	for _, k := range []string{"", c.Key, "game:29"} {
		f.ChannelKey = k
		for _, mode := range []entity.SortMode{entity.SortHot, entity.SortLatest, entity.SortFeatured} {
			f.Sort = mode
			for _, book := range []bool{true, false} {
				f.Bookmarked = book
				items, e := s.ListPosts(ctx, f)
				check(e)
				if len(items) != 1 || items[0].ID != p.ID {
					t.Fatalf("%+v %+v", f, items)
				}
			}
		}
		a, e := s.RecallAffinityPosts(ctx, 1, nil, nil, f, 10)
		check(e)
		b, e := s.RecallExplorePosts(ctx, 1, f, 10)
		check(e)
		v := make([]float32, 1024)
		v[0] = 1
		sem, e := s.RecallSemanticPosts(ctx, 1, v, f, 10)
		check(e)
		if len(a) != 1 || len(b) != 1 || len(sem) != 1 {
			t.Fatal(a, b, sem)
		}
	}
	check(s.SetPresets(ctx, []string{"Test", "攻略"}))
	topics, e := s.Topics(ctx, c.Key, "test", 10)
	check(e)
	if len(topics) != 1 || topics[0].Count != 1 || !topics[0].Official {
		t.Fatal(topics)
	}
	list, e = s.Channels(ctx, community.ChannelFilter{View: "hot", Limit: 10})
	check(e)
	if len(list) != 3 {
		t.Fatal(list)
	}
	d.ChannelKeys = nil
	d.GameID = 0
	updated, e := s.UpdatePost(ctx, p.ID, 1, d)
	check(e)
	if len(updated.Channels) != 2 {
		t.Fatal(updated)
	}
	d.GameSpecified = true
	d.GameID = 1
	if _, e = s.UpdatePost(ctx, p.ID, 1, d); !errors.Is(e, community.ErrConflict) {
		t.Fatal(e)
	}
	// Hidden rows cannot leak through directory, topic counts, or recall.
	_, e = pool.Exec(ctx, "update community_post set status='hidden' where id=$1", p.ID)
	check(e)
	hidden, e := s.Topics(ctx, c.Key, "Test", 10)
	check(e)
	if len(hidden) != 1 || hidden[0].Count != 0 {
		t.Fatal(hidden)
	}
	listed, e := s.Channels(ctx, community.ChannelFilter{View: "hot", Limit: 10})
	check(e)
	if len(listed) != 1 {
		t.Fatal(listed)
	}
	_, e = pool.Exec(ctx, "update community_post set status='published' where id=$1", p.ID)
	check(e)
	// Multiple releases of a follow are idempotent.
	for i := 0; i < 4; i++ {
		go func() { errs <- s.Follow(ctx, 1, c.Key, false) }()
	}
	for i := 0; i < 4; i++ {
		check(<-errs)
	}
	followed, e := s.Channels(ctx, community.ChannelFilter{View: "following", ViewerID: 1, Limit: 10})
	check(e)
	if len(followed) != 0 {
		t.Fatal(followed)
	}
	other, e := s.Channels(ctx, community.ChannelFilter{View: "all", Limit: 50})
	check(e)
	if len(other) != 35 {
		t.Fatal(len(other))
	}
	for offset := 0; offset < len(other); offset += 7 {
		page, e := s.Channels(ctx, community.ChannelFilter{View: "all", Limit: 7, Offset: offset})
		check(e)
		if len(page) != 7 {
			t.Fatal(len(page))
		}
		for i, v := range page {
			if v.Key != other[offset+i].Key {
				t.Fatal("unstable page")
			}
		}
	}
	canceled, stop := context.WithCancel(ctx)
	stop()
	if _, e = s.Channels(canceled, community.ChannelFilter{Limit: 10}); e == nil {
		t.Fatal("canceled query ran")
	}
	c.Enabled = false
	_, e = s.SaveChannel(ctx, 5, c)
	check(e)
	d.ChannelKeys = []string{c.Key, "game:29"}
	d.GameID = 29
	_, e = s.UpdatePost(ctx, p.ID, 1, d)
	check(e)
	d.GameID = 1
	d.ChannelKeys = []string{"game:1", c.Key}
	if _, e = s.UpdatePost(ctx, p.ID, 1, d); !errors.Is(e, community.ErrChannelUnavailable) {
		t.Fatal(e)
	}
	updated, e = s.GetPost(ctx, p.ID, 1, false)
	check(e)
	if len(updated.Channels) != 2 || updated.Game.ID != 29 {
		t.Fatal("partial edit")
	}
	d.ChannelKeys = []string{}
	d.GameID = 0
	updated, e = s.UpdatePost(ctx, p.ID, 1, d)
	check(e)
	if len(updated.Channels) != 0 || updated.Game != nil {
		t.Fatal(updated)
	}
	check(s.Follow(ctx, 1, c.Key, false))
}
