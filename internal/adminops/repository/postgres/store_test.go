package postgres

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	pgadapter "github.com/red060324/XiaoLanHe/internal/adapter/postgres"
	"github.com/red060324/XiaoLanHe/internal/adminops/entity"
	adminops "github.com/red060324/XiaoLanHe/internal/adminops/usecase"
	legacy "github.com/red060324/XiaoLanHe/internal/usecase"
	pgmigrations "github.com/red060324/XiaoLanHe/migrations/postgres"
)

func TestMapQueryError57014(t *testing.T) {
	pgTimeout := &pgconn.PgError{Code: pgCodeQueryCanceled, Message: "canceling statement due to statement timeout"}
	got := mapQueryError("query test", pgTimeout)
	if !errors.Is(got, context.DeadlineExceeded) {
		t.Fatalf("expected context.DeadlineExceeded for SQLSTATE 57014, got %v", got)
	}
	other := mapQueryError("query test", &pgconn.PgError{Code: "42P01", Message: "undefined table"})
	if errors.Is(other, context.DeadlineExceeded) {
		t.Fatalf("did not expect DeadlineExceeded for non-57014 error: %v", other)
	}
}

func openIsolatedAdminOpsDB(t *testing.T) (*pgxpool.Pool, string) {
	t.Helper()
	dsn := strings.TrimSpace(os.Getenv("XLH_POSTGRES_TEST_DSN"))
	if dsn == "" {
		t.Skip("XLH_POSTGRES_TEST_DSN is not set")
	}
	ctx := context.Background()
	pool, err := pgadapter.Open(ctx, dsn, pgadapter.Options{AllowInsecure: true})
	if err != nil {
		t.Fatalf("open postgres: %v", err)
	}
	t.Cleanup(pool.Close)
	if err := pgadapter.Migrate(ctx, pool, pgmigrations.Files, pgadapter.MigrationOptions{}); err != nil {
		t.Fatalf("first migrate: %v", err)
	}
	if err := pgadapter.Migrate(ctx, pool, pgmigrations.Files, pgadapter.MigrationOptions{}); err != nil {
		t.Fatalf("second idempotent migrate: %v", err)
	}
	return pool, dsn
}

func resetAdminOpsTables(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()
	_, err := pool.Exec(ctx, `
		TRUNCATE TABLE
			community_comment,
			community_post,
			conversation_message,
			conversation_session,
			user_account
		RESTART IDENTITY CASCADE`)
	if err != nil {
		t.Fatalf("truncate tables: %v", err)
	}
}

func TestAdminOpsPostgresBeijingMetricsAndCoverageIntegration(t *testing.T) {
	pool, _ := openIsolatedAdminOpsDB(t)
	ctx := context.Background()
	resetAdminOpsTables(t, ctx, pool)

	// Anchor "today" = 2026-12-21 in Beijing time.
	now := time.Date(2026, 12, 21, 18, 0, 0, 0, adminops.BeijingLocation)
	// Cross Beijing midnight between 2026-12-19 and 2026-12-20:
	// 2026-12-19 15:59:00 UTC == 2026-12-19 23:59:00 +08:00
	// 2026-12-19 16:01:00 UTC == 2026-12-20 00:01:00 +08:00
	tsDay19 := time.Date(2026, 12, 19, 15, 59, 0, 0, time.UTC)
	tsDay20 := time.Date(2026, 12, 19, 16, 1, 0, 0, time.UTC)
	tsDay21 := time.Date(2026, 12, 21, 2, 0, 0, 0, time.UTC) // 10:00 BJT
	tsOld := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)   // outside 30d window, contributes to whole-site stock

	var u1, u2, u3 int64
	if err := pool.QueryRow(ctx, `INSERT INTO user_account(user_name, role, status, created_at) VALUES ('u_old','user','active',$1) RETURNING id`, tsOld).Scan(&u1); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO user_account(user_name, role, status, created_at) VALUES ('u_d19','user','active',$1) RETURNING id`, tsDay19).Scan(&u2); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO user_account(user_name, role, status, created_at) VALUES ('u_d20','user','active',$1) RETURNING id`, tsDay20).Scan(&u3); err != nil {
		t.Fatal(err)
	}
	// Mutate role/status after creation: historical newUsers counts must NOT change.
	if _, err := pool.Exec(ctx, `UPDATE user_account SET role='admin' WHERE id=$1`, u2); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE user_account SET status='disabled' WHERE id=$1`, u3); err != nil {
		t.Fatal(err)
	}

	// Posts: 1 old published post (stock only), u2 posts 2 on Day 20 and 1 on Day 21 (same author across 2 days!).
	var pOld, p20a, p20b, p21 int64
	if err := pool.QueryRow(ctx, `INSERT INTO community_post(author_id, title, content, created_at) VALUES ($1,'old','body',$2) RETURNING id`, u1, tsOld).Scan(&pOld); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO community_post(author_id, title, content, created_at) VALUES ($1,'d20a','body',$2) RETURNING id`, u2, tsDay20).Scan(&p20a); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO community_post(author_id, title, content, created_at) VALUES ($1,'d20b','body',$2) RETURNING id`, u2, tsDay20).Scan(&p20b); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO community_post(author_id, title, content, created_at) VALUES ($1,'d21','body',$2) RETURNING id`, u2, tsDay21).Scan(&p21); err != nil {
		t.Fatal(err)
	}

	// Comments: 1 old published, 2 on Day 20, 1 on Day 21.
	var c20a int64
	if _, err := pool.Exec(ctx, `INSERT INTO community_comment(post_id, author_id, content, created_at) VALUES ($1,$2,'c_old',$3)`, pOld, u1, tsOld); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO community_comment(post_id, author_id, content, created_at) VALUES ($1,$2,'c_20a',$3) RETURNING id`, p20a, u3, tsDay20).Scan(&c20a); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO community_comment(post_id, author_id, content, created_at) VALUES ($1,$2,'c_20b',$3)`, p20a, u2, tsDay20); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO community_comment(post_id, author_id, content, created_at) VALUES ($1,$2,'c_21',$3)`, p21, u2, tsDay21); err != nil {
		t.Fatal(err)
	}

	store := NewStore(pool)
	svc := adminops.NewService(store).WithClock(func() time.Time { return now }).WithCacheTTL(0)

	// Before soft-delete/hide: whole-site stock = 4 posts, 4 comments.
	before, _, err := svc.GetOverview(ctx, entity.Window7D)
	if err != nil {
		t.Fatal(err)
	}
	if before.Stock.PublishedPosts != 4 || before.Stock.PublishedComments != 4 {
		t.Fatalf("before stock = %+v, want 4/4", before.Stock)
	}

	// Soft-delete p20a & c20a, hide p20b: historical creation counts must stay identical while stock drops!
	if _, err := pool.Exec(ctx, `UPDATE community_post SET status='deleted', deleted_at=NOW() WHERE id=$1`, p20a); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE community_post SET status='hidden' WHERE id=$1`, p20b); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE community_comment SET status='deleted', deleted_at=NOW() WHERE id=$1`, c20a); err != nil {
		t.Fatal(err)
	}

	// Assistant messages:
	// - Day 19: 2 legacy '{}' rows (pure uncollected day inside 7d window)
	// - Day 20: 1 legacy '{}' row + 1 real SaveMessageWithMetadata(degraded=false) + 1 real SaveMessageWithMetadata(degraded=true)
	// - Day 21: 0 assistant rows -> today window tests no_samples!
	convStore := pgadapter.NewConversationStore(pool)
	sessID, err := convStore.FindOrCreateSession(ctx, "ops-test-session", u2)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO conversation_message(session_id, role, content, metadata, created_at) VALUES ($1,'assistant','legacy1','{}'::jsonb,$2),($1,'assistant','legacy2','{}'::jsonb,$2),($1,'assistant','legacy3','{}'::jsonb,$3)`, sessID, tsDay19, tsDay20); err != nil {
		t.Fatal(err)
	}
	dFalse := false
	dTrue := true
	if err := convStore.SaveMessageWithMetadata(ctx, sessID, "k-ok", "assistant", "clean answer", "qwen", legacy.MessageMetadata{Degraded: &dFalse}); err != nil {
		t.Fatal(err)
	}
	if err := convStore.SaveMessageWithMetadata(ctx, sessID, "k-deg", "assistant", "partial answer", "qwen", legacy.MessageMetadata{Degraded: &dTrue, DegradeReasons: []string{legacy.DegradeReasonRetrievalPartial}}); err != nil {
		t.Fatal(err)
	}
	// Move the two SaveMessageWithMetadata rows to tsDay20 so Day 20 is mixed and Day 21 stays empty.
	if _, err := pool.Exec(ctx, `UPDATE conversation_message SET created_at=$1 WHERE message_key IN ('k-ok','k-deg')`, tsDay20); err != nil {
		t.Fatal(err)
	}

	ov7d, _, err := svc.GetOverview(ctx, entity.Window7D)
	if err != nil {
		t.Fatal(err)
	}
	if len(ov7d.Days) != 7 || ov7d.Days[0].Date != "2026-12-15" || ov7d.Days[6].Date != "2026-12-21" {
		t.Fatalf("unexpected 7d days: len=%d first=%s last=%s", len(ov7d.Days), ov7d.Days[0].Date, ov7d.Days[6].Date)
	}
	// Historical counts unaffected by soft-delete/hide/role/status mutations:
	if ov7d.Summary.NewUsers != 2 || ov7d.Summary.PostsCreated != 3 || ov7d.Summary.CommentsCreated != 3 {
		t.Fatalf("unexpected 7d historical summary: %+v", ov7d.Summary)
	}
	// Cross-day deduplicated uniquePostAuthors: u2 posted on Day 20 AND Day 21 => window summary == 1!
	if ov7d.Summary.UniquePostAuthors != 1 {
		t.Fatalf("7d uniquePostAuthors = %d, want 1", ov7d.Summary.UniquePostAuthors)
	}
	// Stock decreased after soft-delete & hide: 2 published posts (pOld, p21), 3 published comments.
	if ov7d.Stock.PublishedPosts != 2 || ov7d.Stock.PublishedComments != 3 {
		t.Fatalf("after stock = %+v, want 2/3", ov7d.Stock)
	}
	// Beijing midnight bucketing check:
	day19 := ov7d.Days[4] // 2026-12-19
	day20 := ov7d.Days[5] // 2026-12-20
	day21 := ov7d.Days[6] // 2026-12-21
	if day19.NewUsers != 1 || day20.NewUsers != 1 || day21.NewUsers != 0 {
		t.Fatalf("Beijing midnight user bucketing wrong: d19=%d d20=%d d21=%d", day19.NewUsers, day20.NewUsers, day21.NewUsers)
	}
	if day20.UniquePostAuthors != 1 || day21.UniquePostAuthors != 1 {
		t.Fatalf("daily uniquePostAuthors wrong: d20=%d d21=%d", day20.UniquePostAuthors, day21.UniquePostAuthors)
	}
	// Assistant coverage states inside mixed 7d window:
	// Day 19: pure legacy => uncollected, rate=nil (NOT 0!)
	if day19.Assistant.Coverage != entity.CoverageUncollected || day19.Assistant.DegradedRate != nil || day19.Assistant.TotalAnswers != 2 {
		t.Fatalf("day19 assistant = %+v, want uncollected/nil/2", day19.Assistant)
	}
	// Day 20: 1 legacy + 2 tracked (1 degraded) => partial, rate=0.5, untracked=1
	if day20.Assistant.Coverage != entity.CoveragePartial || day20.Assistant.UntrackedAnswers != 1 || day20.Assistant.DegradedRate == nil || *day20.Assistant.DegradedRate != 0.5 {
		t.Fatalf("day20 assistant = %+v, want partial/0.5", day20.Assistant)
	}
	// 7d summary: total=5, tracked=2, untracked=3, degraded=1 => partial, rate=0.5
	if ov7d.Summary.Assistant.Coverage != entity.CoveragePartial || ov7d.Summary.Assistant.UntrackedAnswers != 3 || ov7d.Summary.Assistant.DegradedRate == nil || *ov7d.Summary.Assistant.DegradedRate != 0.5 {
		t.Fatalf("7d summary assistant = %+v, want partial/0.5", ov7d.Summary.Assistant)
	}

	// Today (Day 21): 0 assistant answers => no_samples, 1 row.
	ovToday, _, err := svc.GetOverview(ctx, entity.WindowToday)
	if err != nil {
		t.Fatal(err)
	}
	if len(ovToday.Days) != 1 || ovToday.Summary.Assistant.Coverage != entity.CoverageNoSamples || ovToday.Summary.Assistant.DegradedRate != nil {
		t.Fatalf("today overview = %+v", ovToday)
	}

	// 30d window returns 30 continuous days.
	ov30d, _, err := svc.GetOverview(ctx, entity.Window30D)
	if err != nil {
		t.Fatal(err)
	}
	if len(ov30d.Days) != 30 {
		t.Fatalf("30d days = %d, want 30", len(ov30d.Days))
	}

	// Legacy-only window (anchor clock at Day 19): uncollected, rate=nil.
	svcDay19 := adminops.NewService(store).WithClock(func() time.Time { return time.Date(2026, 12, 19, 23, 59, 30, 0, adminops.BeijingLocation) }).WithCacheTTL(0)
	ovLegacyOnly, _, err := svcDay19.GetOverview(ctx, entity.WindowToday)
	if err != nil {
		t.Fatal(err)
	}
	if ovLegacyOnly.Summary.Assistant.Coverage != entity.CoverageUncollected || ovLegacyOnly.Summary.Assistant.DegradedRate != nil {
		t.Fatalf("legacy-only window = %+v, want uncollected/nil", ovLegacyOnly.Summary.Assistant)
	}

	// Complete tracked-only window: insert 2 tracked answers on Day 21 (1 degraded, 1 clean).
	if err := convStore.SaveMessageWithMetadata(ctx, sessID, "k-d21-ok", "assistant", "ok", "qwen", legacy.MessageMetadata{Degraded: &dFalse}); err != nil {
		t.Fatal(err)
	}
	if err := convStore.SaveMessageWithMetadata(ctx, sessID, "k-d21-deg", "assistant", "deg", "qwen", legacy.MessageMetadata{Degraded: &dTrue, DegradeReasons: []string{legacy.DegradeReasonTriageFallback}}); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE conversation_message SET created_at=$1 WHERE message_key IN ('k-d21-ok','k-d21-deg')`, tsDay21); err != nil {
		t.Fatal(err)
	}
	ovComplete, _, err := svc.GetOverview(ctx, entity.WindowToday)
	if err != nil {
		t.Fatal(err)
	}
	if ovComplete.Summary.Assistant.Coverage != entity.CoverageComplete || ovComplete.Summary.Assistant.DegradedRate == nil || *ovComplete.Summary.Assistant.DegradedRate != 0.5 {
		t.Fatalf("complete window = %+v, want complete/0.5", ovComplete.Summary.Assistant)
	}
}

func TestAdminOpsPostgresSingleConnTimeoutAndIndexPlanIntegration(t *testing.T) {
	pool, dsn := openIsolatedAdminOpsDB(t)
	ctx := context.Background()
	resetAdminOpsTables(t, ctx, pool)

	// 1. Verify all 4 migration 005 indexes exist.
	wantIndexes := []string{
		"idx_user_account_created_at",
		"idx_community_post_created_at_author",
		"idx_community_comment_created_at",
		"idx_conversation_message_assistant_created_at",
	}
	for _, idxName := range wantIndexes {
		var exists bool
		if err := pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_indexes WHERE schemaname = 'public' AND indexname = $1)`, idxName).Scan(&exists); err != nil {
			t.Fatal(err)
		}
		if !exists {
			t.Fatalf("expected migration 005 index %s to exist", idxName)
		}
	}

	// 2. Seed >= 10,000 rows spanning > 30 days (120 days) across all 4 tables + ANALYZE.
	now := time.Date(2026, 12, 21, 18, 0, 0, 0, adminops.BeijingLocation)
	if _, err := pool.Exec(ctx, `
		INSERT INTO user_account(user_name, role, status, created_at)
		SELECT 'bench_u_' || g, 'user', 'active', $1::timestamptz - ((g % 120) || ' days')::interval
		FROM generate_series(1, 10000) AS g`, now.UTC()); err != nil {
		t.Fatalf("seed users: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO community_post(author_id, title, content, created_at)
		SELECT ((g - 1) % 500) + 1, 'post ' || g, 'content ' || g, $1::timestamptz - ((g % 120) || ' days')::interval
		FROM generate_series(1, 10000) AS g`, now.UTC()); err != nil {
		t.Fatalf("seed posts: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO community_comment(post_id, author_id, content, created_at)
		SELECT ((g - 1) % 10000) + 1, ((g - 1) % 500) + 1, 'comment ' || g, $1::timestamptz - ((g % 120) || ' days')::interval
		FROM generate_series(1, 10000) AS g`, now.UTC()); err != nil {
		t.Fatalf("seed comments: %v", err)
	}
	var sessID int64
	if err := pool.QueryRow(ctx, `INSERT INTO conversation_session(session_key, user_id) VALUES ('bench-sess', 1) RETURNING id`).Scan(&sessID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO conversation_message(session_id, role, content, metadata, created_at)
		SELECT $1,
			CASE WHEN g % 2 = 0 THEN 'assistant' ELSE 'user' END,
			'msg ' || g,
			CASE WHEN g % 10 = 0 THEN '{"degraded":true,"degradeReasons":["retrieval_partial"]}'::jsonb
			     WHEN g % 2 = 0 THEN '{"degraded":false}'::jsonb
			     ELSE '{}'::jsonb END,
			$2::timestamptz - ((g % 120) || ' days')::interval
		FROM generate_series(1, 20000) AS g`, sessID, now.UTC()); err != nil {
		t.Fatalf("seed messages: %v", err)
	}
	if _, err := pool.Exec(ctx, `ANALYZE user_account, community_post, community_comment, conversation_message`); err != nil {
		t.Fatalf("analyze: %v", err)
	}

	// 3. Verify EXPLAIN (ANALYZE, BUFFERS) uses each of the 4 new indexes for 7d window.
	startUTC := time.Date(2026, 12, 15, 0, 0, 0, 0, adminops.BeijingLocation).UTC()
	endUTC := time.Date(2026, 12, 22, 0, 0, 0, 0, adminops.BeijingLocation).UTC()
	explainChecks := []struct {
		index string
		sql   string
	}{
		{
			index: "idx_user_account_created_at",
			sql:   `EXPLAIN (ANALYZE, BUFFERS) SELECT (created_at AT TIME ZONE 'Asia/Shanghai')::date, COUNT(*) FROM user_account WHERE created_at >= $1 AND created_at < $2 GROUP BY 1`,
		},
		{
			index: "idx_community_post_created_at_author",
			sql:   `EXPLAIN (ANALYZE, BUFFERS) SELECT (created_at AT TIME ZONE 'Asia/Shanghai')::date, COUNT(*), COUNT(DISTINCT author_id) FROM community_post WHERE created_at >= $1 AND created_at < $2 GROUP BY 1`,
		},
		{
			index: "idx_community_comment_created_at",
			sql:   `EXPLAIN (ANALYZE, BUFFERS) SELECT (created_at AT TIME ZONE 'Asia/Shanghai')::date, COUNT(*) FROM community_comment WHERE created_at >= $1 AND created_at < $2 GROUP BY 1`,
		},
		{
			index: "idx_conversation_message_assistant_created_at",
			sql:   `EXPLAIN (ANALYZE, BUFFERS) SELECT (created_at AT TIME ZONE 'Asia/Shanghai')::date, COUNT(*), COUNT(*) FILTER (WHERE metadata ? 'degraded'), COUNT(*) FILTER (WHERE metadata->>'degraded' = 'true') FROM conversation_message WHERE role = 'assistant' AND created_at >= $1 AND created_at < $2 GROUP BY 1`,
		},
	}
	for _, check := range explainChecks {
		rows, err := pool.Query(ctx, check.sql, startUTC, endUTC)
		if err != nil {
			t.Fatalf("explain %s: %v", check.index, err)
		}
		var planLines []string
		for rows.Next() {
			var line string
			if err := rows.Scan(&line); err != nil {
				rows.Close()
				t.Fatal(err)
			}
			planLines = append(planLines, line)
		}
		rows.Close()
		planText := strings.Join(planLines, "\n")
		if !strings.Contains(planText, check.index) {
			t.Fatalf("expected EXPLAIN to use %s, got plan:\n%s", check.index, planText)
		}
		t.Logf("EXPLAIN hit %s:\n%s", check.index, planLines[0])
	}

	// 4. MaxConns=1 single-connection falsification + cold vs warm latency benchmark.
	singlePool, err := pgadapter.Open(ctx, dsn, pgadapter.Options{
		MaxOpenConnections: 1,
		MaxIdleConnections: 1,
		AllowInsecure:      true,
	})
	if err != nil {
		t.Fatalf("open single-conn pool: %v", err)
	}
	defer singlePool.Close()

	singleStore := NewStore(singlePool)
	svc := adminops.NewService(singleStore).WithClock(func() time.Time { return now })

	coldStart := time.Now()
	coldOv, coldHit, err := svc.GetOverview(ctx, entity.Window7D)
	coldDur := time.Since(coldStart)
	if err != nil || coldHit || len(coldOv.Days) != 7 {
		t.Fatalf("cold single-conn query failed: hit=%v days=%d err=%v", coldHit, len(coldOv.Days), err)
	}

	warmStart := time.Now()
	_, warmHit, err := svc.GetOverview(ctx, entity.Window7D)
	warmDur := time.Since(warmStart)
	if err != nil || !warmHit {
		t.Fatalf("warm cached query failed: hit=%v err=%v", warmHit, err)
	}
	t.Logf("10k-row proxy latency (MaxConns=1): cold=%s warm=%s", coldDur, warmDur)
	if coldDur > 3*time.Second {
		t.Fatalf("cold query exceeded 3s hard cap: %s", coldDur)
	}

	// 5. Real PostgreSQL statement_timeout (SQLSTATE 57014) -> context.DeadlineExceeded, then verify single connection reusable.
	tx, err := singlePool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `SET LOCAL statement_timeout = '10ms'`); err != nil {
		_ = tx.Rollback(ctx)
		t.Fatal(err)
	}
	_, sleepErr := tx.Exec(ctx, `SELECT pg_sleep(0.2)`)
	_ = tx.Rollback(ctx)
	mapped := mapQueryError("statement timeout probe", sleepErr)
	if !errors.Is(mapped, context.DeadlineExceeded) {
		t.Fatalf("expected PG statement_timeout to map to context.DeadlineExceeded, got raw=%v mapped=%v", sleepErr, mapped)
	}

	// Verify 1ms timeout on Store.QueryOverview (if fast machine finishes in <1ms, test still verifies clean recovery on singlePool).
	shortStore := NewStore(singlePool).WithStatementTimeout(1 * time.Millisecond)
	_, shortErr := shortStore.QueryOverview(ctx, startUTC, endUTC)
	if shortErr != nil && !errors.Is(shortErr, context.DeadlineExceeded) {
		t.Fatalf("unexpected non-deadline error from 1ms statement_timeout: %v", shortErr)
	}
	// Single connection must remain cleanly released and usable for subsequent query.
	if _, err := singleStore.QueryOverview(ctx, startUTC, endUTC); err != nil {
		t.Fatalf("single-conn pool not reusable after timeout: %v", err)
	}
	t.Logf("single-conn timeout & recovery verified (shortStore err=%v)", fmt.Sprint(shortErr))
}
