package postgres

import (
	"context"
	"fmt"
	"net/netip"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/red060324/XiaoLanHe/internal/aiquota/entity"
	migrations "github.com/red060324/XiaoLanHe/migrations/postgres"
)

func quotaPools(t *testing.T) (*pgxpool.Pool, *pgxpool.Pool) {
	t.Helper()
	dsn := os.Getenv("XLH_POSTGRES_TEST_DSN")
	if dsn == "" {
		t.Skip("XLH_POSTGRES_TEST_DSN not configured")
	}
	ctx := context.Background()
	name := fmt.Sprintf("quota_test_%d", time.Now().UnixNano())
	open := func() *pgxpool.Pool {
		cfg, err := pgxpool.ParseConfig(dsn)
		if err != nil {
			t.Fatal("invalid test DSN")
		}
		cfg.ConnConfig.RuntimeParams["search_path"] = name
		cfg.MaxConns = 8
		p, err := pgxpool.NewWithConfig(ctx, cfg)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(p.Close)
		return p
	}
	first := open()
	if _, err := first.Exec(ctx, "CREATE SCHEMA "+name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := first.Exec(ctx, "DROP SCHEMA "+name+" CASCADE"); err != nil {
			t.Error(err)
		}
	})
	file, err := migrations.Files.ReadFile("008_ai_quota.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = first.Exec(ctx, string(file)); err != nil {
		t.Fatal(err)
	}
	return first, open()
}

func TestQuotaReservationIntegration(t *testing.T) {
	a, b := quotaPools(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	now := time.Date(2026, 12, 29, 1, 1, 20, 0, time.UTC)
	stores := []*Store{NewStore(a), NewStore(b)}
	for _, s := range stores {
		s.now = func() time.Time { return now }
	}
	for _, kind := range []entity.Kind{entity.Chat, entity.Title, entity.Search} {
		for _, id := range []int64{0, 42} {
			t.Run(fmt.Sprintf("%s-%d", kind, id), func(t *testing.T) {
				bucket, _ := entity.NewBucket([32]byte{1}, kind, id, netip.MustParseAddr("203.0.113.1"), now)
				reserve := func(want entity.Result) {
					t.Helper()
					bucket, _ = entity.NewBucket([32]byte{1}, kind, id, netip.MustParseAddr("203.0.113.1"), now)
					got, err := stores[0].Reserve(ctx, bucket)
					if err != nil || got != want {
						t.Fatalf("reserve %s want %s err=%v", got, want, err)
					}
				}
				for range bucket.Limits.Minute {
					reserve(entity.Allowed)
				}
				reserve(entity.Minute)
				now = now.Add(time.Minute)
				reserve(entity.Allowed)
				if _, err := a.Exec(ctx, "UPDATE ai_quota_daily SET day_used=$1 WHERE subject_digest=$2", bucket.Limits.Day-1, bucket.Digest[:]); err != nil {
					t.Fatal(err)
				}
				var wg sync.WaitGroup
				gate := make(chan struct{})
				decisions := make(chan entity.Result, 32)
				for i := range 32 {
					wg.Add(1)
					go func() {
						defer wg.Done()
						<-gate
						got, err := stores[i%2].Reserve(ctx, bucket)
						if err != nil {
							t.Errorf("reserve: %v", err)
						}
						decisions <- got
					}()
				}
				close(gate)
				wg.Wait()
				close(decisions)
				counts := map[entity.Result]int{}
				for d := range decisions {
					counts[d]++
				}
				if counts[entity.Allowed] != 1 || counts[entity.Day] != 31 {
					t.Fatalf("last available decision counts %v", counts)
				}
				var minute, day int
				if err := b.QueryRow(ctx, "SELECT minute_used,day_used FROM ai_quota_daily WHERE subject_digest=$1", bucket.Digest[:]).Scan(&minute, &day); err != nil || minute != 2 || day != bucket.Limits.Day {
					t.Fatalf("counts %d/%d err=%v", minute, day, err)
				}
				now = now.Add(time.Minute)
				reserve(entity.Day)
				fresh := NewStore(b)
				fresh.now = stores[0].now
				if got, err := fresh.Reserve(ctx, bucket); err != nil || got != entity.Day {
					t.Fatalf("restart reset %s %v", got, err)
				}
			})
		}
	}
}

func TestQuotaCleanupAndLockIntegration(t *testing.T) {
	a, b := quotaPools(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 29, 15, 59, 59, 900000000, time.UTC)
	s := NewStore(b)
	s.now = func() time.Time { return now }
	bucket, _ := entity.NewBucket([32]byte{9}, entity.Chat, 4, netip.MustParseAddr("203.0.113.1"), now)
	if r, err := s.Reserve(ctx, bucket); err != nil || r != entity.Allowed {
		t.Fatalf("setup %s %v", r, err)
	}
	if _, err := a.Exec(ctx, "UPDATE ai_quota_daily SET day_used=120"); err != nil {
		t.Fatal(err)
	}
	tx, err := a.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, "SELECT * FROM ai_quota_daily FOR UPDATE"); err != nil {
		t.Fatal(err)
	}
	timed, cancel := context.WithTimeout(ctx, entity.ReserveTimeout)
	defer cancel()
	if r, err := s.Reserve(timed, bucket); err == nil || r == entity.Allowed || timed.Err() == nil {
		t.Fatalf("locked row %v err=%v", r, err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Exec(ctx, "INSERT INTO ai_quota_daily SELECT $1,1,decode(lpad(to_hex(i),64,'0'),'hex'),1,1,1 FROM generate_series(1,1000) i", bucket.Day); err != nil {
		t.Fatal(err)
	}
	checkRows := func(want int) {
		t.Helper()
		var n int
		if err := a.QueryRow(ctx, "SELECT count(*) FROM ai_quota_daily").Scan(&n); err != nil || n != want {
			t.Fatalf("rows=%d want=%d err=%v", n, want, err)
		}
	}
	now = now.Add(200 * time.Millisecond)
	if err := s.DeleteBefore(ctx, entity.DeleteBefore(now)); err != nil {
		t.Fatal(err)
	}
	checkRows(1001)
	if got, err := s.Reserve(ctx, bucket); err == nil || got == entity.Allowed {
		t.Fatal("stale request charged")
	}
	today, _ := entity.NewBucket([32]byte{9}, entity.Chat, 4, netip.MustParseAddr("203.0.113.1"), now)
	if r, err := s.Reserve(ctx, today); err != nil || r != entity.Allowed {
		t.Fatalf("new day %s %v", r, err)
	}
	now = now.Add(time.Minute)
	for _, n := range []int{2, 1} {
		if err := s.DeleteBefore(ctx, entity.DeleteBefore(now)); err != nil {
			t.Fatal(err)
		}
		checkRows(n)
	}
	for _, change := range []string{"kind=4", "subject_digest='x'", "minute_of_day=1440", "minute_used=0", "day_used=0", "minute_used=day_used+1"} {
		if _, err := a.Exec(ctx, "UPDATE ai_quota_daily SET "+change); err == nil {
			t.Fatal("missing constraint", change)
		}
	}
}

func TestSequentialLimitsAndDayBoundaryIntegration(t *testing.T) {
	a, b := quotaPools(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	s := NewStore(b)
	at := time.Date(2026, 12, 29, 1, 1, 2, 0, time.UTC)
	s.now = func() time.Time { return at }
	for _, kind := range []entity.Kind{entity.Chat, entity.Title, entity.Search} {
		for _, id := range []int64{0, 17} {
			makeBucket := func() entity.Bucket {
				v, _ := entity.NewBucket([32]byte{8}, kind, id, netip.MustParseAddr("192.0.2.53"), at)
				return v
			}
			want := func(out entity.Result) {
				t.Helper()
				if got, err := s.Reserve(ctx, makeBucket()); err != nil || got != out {
					t.Fatalf("want %s got %s %v", out, got, err)
				}
			}
			lim := makeBucket().Limits
			for i := range lim.Day {
				want(entity.Allowed)
				if (i+1)%lim.Minute == 0 && i+1 < lim.Day {
					want(entity.Minute)
					at = at.Add(time.Minute)
				}
			}
			want(entity.Day)
			at = at.Add(time.Minute)
			want(entity.Day)
			stale := makeBucket()
			at = at.Add(entity.ReserveTimeout)
			if got, err := s.Reserve(ctx, stale); err == nil || got != entity.Unavailable {
				t.Fatal("expired reservation executed")
			}
		}
	}
	// Hold a submitted statement on a full row across the midnight sweep.
	at = time.Date(2026, 12, 29, 15, 59, 59, 900000000, time.UTC)
	old, _ := entity.NewBucket([32]byte{8}, entity.Chat, 17, netip.MustParseAddr("192.0.2.53"), at)
	tx, err := a.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, "SELECT * FROM ai_quota_daily WHERE subject_digest=$1 FOR UPDATE", old.Digest[:]); err != nil {
		t.Fatal(err)
	}
	held := NewStore(b)
	held.now = func() time.Time { return old.At }
	done := make(chan entity.Result, 1)
	go func() {
		bounded, stop := context.WithTimeout(ctx, entity.ReserveTimeout)
		defer stop()
		r, _ := held.Reserve(bounded, old)
		done <- r
	}()
	for {
		var waiting bool
		err = a.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE $1=ANY(pg_blocking_pids(pid)))", int32(tx.Conn().PgConn().PID())).Scan(&waiting)
		if err != nil {
			t.Fatal(err)
		}
		if waiting {
			break
		}
		select {
		case result := <-done:
			t.Fatal("reservation didn't wait for row lock", result)
		case <-time.After(time.Millisecond):
		}
	}
	at = at.Add(200 * time.Millisecond)
	if err = s.DeleteBefore(ctx, entity.DeleteBefore(at)); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if got := <-done; got != entity.Day {
		t.Fatalf("yesterday counter was reopened: %s", got)
	}
	var used int
	if err = a.QueryRow(ctx, "SELECT day_used FROM ai_quota_daily WHERE subject_digest=$1", old.Digest[:]).Scan(&used); err != nil || used != 120 {
		t.Fatalf("old usage %d %v", used, err)
	}
	today, _ := entity.NewBucket([32]byte{8}, entity.Chat, 17, netip.MustParseAddr("192.0.2.53"), at)
	if r, err := s.Reserve(ctx, today); err != nil || r != entity.Allowed {
		t.Fatalf("new day %v %v", r, err)
	}
	if err = a.QueryRow(ctx, "SELECT day_used FROM ai_quota_daily WHERE subject_digest=$1", today.Digest[:]).Scan(&used); err != nil || used != 1 {
		t.Fatalf("new day usage %d %v", used, err)
	}
}
