package usecase

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/red060324/XiaoLanHe/internal/adminops/entity"
)

type stubOverviewStore struct {
	calls     atomic.Int32
	fn        func(ctx context.Context, startUTC, endUTC time.Time) (RawOverview, error)
	lastStart time.Time
	lastEnd   time.Time
	mu        sync.Mutex
}

func (s *stubOverviewStore) QueryOverview(ctx context.Context, startUTC, endUTC time.Time) (RawOverview, error) {
	s.calls.Add(1)
	s.mu.Lock()
	s.lastStart = startUTC
	s.lastEnd = endUTC
	s.mu.Unlock()
	if s.fn != nil {
		return s.fn(ctx, startUTC, endUTC)
	}
	return RawOverview{}, nil
}

func TestServiceWindowBoundariesAndCoverageStates(t *testing.T) {
	// 2026-12-21 00:30:00 +08:00 == 2026-12-20 16:30:00 UTC.
	now := time.Date(2026, 12, 21, 0, 30, 0, 0, BeijingLocation)
	store := &stubOverviewStore{
		fn: func(_ context.Context, _, _ time.Time) (RawOverview, error) {
			return RawOverview{
				WindowUniquePostAuthors: 2,
				PublishedPosts:          120,
				PublishedComments:       540,
				Days: []RawDayCounts{
					{Date: "2026-12-19", NewUsers: 1, PostsCreated: 2, UniquePostAuthors: 1, CommentsCreated: 3, TotalAnswers: 4, TrackedAnswers: 0, DegradedAnswers: 0},
					{Date: "2026-12-20", NewUsers: 2, PostsCreated: 3, UniquePostAuthors: 2, CommentsCreated: 5, TotalAnswers: 5, TrackedAnswers: 5, DegradedAnswers: 1},
					{Date: "2026-12-21", NewUsers: 3, PostsCreated: 1, UniquePostAuthors: 1, CommentsCreated: 2, TotalAnswers: 4, TrackedAnswers: 2, DegradedAnswers: 1},
				},
			}, nil
		},
	}

	svc := NewService(store).WithClock(func() time.Time { return now })
	ov, hit, err := svc.GetOverview(context.Background(), entity.Window7D)
	if err != nil {
		t.Fatal(err)
	}
	if hit {
		t.Fatalf("expected initial cache miss")
	}
	wantStartUTC := time.Date(2026, 12, 15, 0, 0, 0, 0, BeijingLocation).UTC()
	wantEndUTC := time.Date(2026, 12, 22, 0, 0, 0, 0, BeijingLocation).UTC()
	if !store.lastStart.Equal(wantStartUTC) || !store.lastEnd.Equal(wantEndUTC) {
		t.Fatalf("window UTC bounds = [%s, %s), want [%s, %s)", store.lastStart, store.lastEnd, wantStartUTC, wantEndUTC)
	}
	if len(ov.Days) != 7 || ov.RangeStart != "2026-12-15" || ov.RangeEnd != "2026-12-21" {
		t.Fatalf("unexpected days range: len=%d start=%s end=%s", len(ov.Days), ov.RangeStart, ov.RangeEnd)
	}
	if ov.Summary.NewUsers != 6 || ov.Summary.PostsCreated != 6 || ov.Summary.UniquePostAuthors != 2 || ov.Summary.CommentsCreated != 10 {
		t.Fatalf("unexpected summary: %+v", ov.Summary)
	}
	if ov.Stock.PublishedPosts != 120 || ov.Stock.PublishedComments != 540 {
		t.Fatalf("unexpected stock: %+v", ov.Stock)
	}
	// Summary assistant: total=13, tracked=7, untracked=6, degraded=2 => partial, rate=2/7.
	if ov.Summary.Assistant.Coverage != entity.CoveragePartial || ov.Summary.Assistant.UntrackedAnswers != 6 || ov.Summary.Assistant.DegradedRate == nil {
		t.Fatalf("unexpected summary assistant stats: %+v", ov.Summary.Assistant)
	}
	// Check per-day states:
	// index 0 (2026-12-15): zero-filled => no_samples, rate=nil
	if ov.Days[0].Assistant.Coverage != entity.CoverageNoSamples || ov.Days[0].Assistant.DegradedRate != nil {
		t.Fatalf("expected zero-filled no_samples, got %+v", ov.Days[0].Assistant)
	}
	// index 4 (2026-12-19): legacy-only => uncollected, rate=nil
	if ov.Days[4].Assistant.Coverage != entity.CoverageUncollected || ov.Days[4].Assistant.DegradedRate != nil {
		t.Fatalf("expected uncollected, got %+v", ov.Days[4].Assistant)
	}
	// index 5 (2026-12-20): tracked-only => complete, rate=0.2
	if ov.Days[5].Assistant.Coverage != entity.CoverageComplete || ov.Days[5].Assistant.DegradedRate == nil || *ov.Days[5].Assistant.DegradedRate != 0.2 {
		t.Fatalf("expected complete 0.2, got %+v", ov.Days[5].Assistant)
	}
	// index 6 (2026-12-21): mixed => partial, rate=0.5
	if ov.Days[6].Assistant.Coverage != entity.CoveragePartial || ov.Days[6].Assistant.DegradedRate == nil || *ov.Days[6].Assistant.DegradedRate != 0.5 {
		t.Fatalf("expected partial 0.5, got %+v", ov.Days[6].Assistant)
	}
}

func TestServiceConcurrencyCacheSingleflightAndMidnightBoundary(t *testing.T) {
	t.Run("singleflight collapses concurrent calls and caller A cancel does not abort caller B", func(t *testing.T) {
		started := make(chan struct{})
		release := make(chan struct{})
		store := &stubOverviewStore{
			fn: func(ctx context.Context, _, _ time.Time) (RawOverview, error) {
				select {
				case <-started:
				default:
					close(started)
				}
				select {
				case <-release:
					return RawOverview{PublishedPosts: 42}, nil
				case <-ctx.Done():
					return RawOverview{}, ctx.Err()
				}
			},
		}
		now := time.Date(2026, 12, 21, 12, 0, 0, 0, BeijingLocation)
		svc := NewService(store).WithClock(func() time.Time { return now })

		ctxA, cancelA := context.WithCancel(context.Background())
		errChA := make(chan error, 1)
		go func() {
			_, _, err := svc.GetOverview(ctxA, entity.Window7D)
			errChA <- err
		}()

		<-started
		var wg sync.WaitGroup
		results := make([]entity.Overview, 6)
		errs := make([]error, 6)
		for i := range results {
			idx := i
			wg.Add(1)
			go func() {
				defer wg.Done()
				ov, _, err := svc.GetOverview(context.Background(), entity.Window7D)
				results[idx] = ov
				errs[idx] = err
			}()
		}

		// Cancel caller A mid-flight while B..G are waiting on the same inflight call.
		cancelA()
		if err := <-errChA; !errors.Is(err, context.Canceled) {
			t.Fatalf("caller A err = %v, want context.Canceled", err)
		}

		close(release)
		wg.Wait()

		if store.calls.Load() != 1 {
			t.Fatalf("expected 1 singleflight store call, got %d", store.calls.Load())
		}
		for i, err := range errs {
			if err != nil {
				t.Fatalf("caller %d failed: %v", i, err)
			}
			if results[i].Stock.PublishedPosts != 42 {
				t.Fatalf("caller %d got unexpected stock: %+v", i, results[i].Stock)
			}
		}
	})

	t.Run("pre-cancelled context short-circuits without hitting store", func(t *testing.T) {
		store := &stubOverviewStore{}
		svc := NewService(store)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if _, _, err := svc.GetOverview(ctx, entity.WindowToday); !errors.Is(err, context.Canceled) {
			t.Fatalf("err = %v, want context.Canceled", err)
		}
		if store.calls.Load() != 0 {
			t.Fatalf("expected 0 store calls on pre-cancelled context, got %d", store.calls.Load())
		}
	})

	t.Run("cache hit returns isolated Days copy and stays bounded <= 3 across Beijing midnights", func(t *testing.T) {
		var mu sync.Mutex
		current := time.Date(2026, 12, 21, 23, 59, 50, 0, BeijingLocation)
		store := &stubOverviewStore{
			fn: func(_ context.Context, _, _ time.Time) (RawOverview, error) {
				return RawOverview{PublishedPosts: 10}, nil
			},
		}
		svc := NewService(store).WithClock(func() time.Time {
			mu.Lock()
			defer mu.Unlock()
			return current
		})

		ov1, hit1, err := svc.GetOverview(context.Background(), entity.WindowToday)
		if err != nil || hit1 {
			t.Fatalf("first call hit=%v err=%v", hit1, err)
		}
		// Mutate returned Days slice; cache must remain intact.
		ov1.Days[0].NewUsers = 99999

		ov2, hit2, err := svc.GetOverview(context.Background(), entity.WindowToday)
		if err != nil || !hit2 {
			t.Fatalf("second call hit=%v err=%v", hit2, err)
		}
		if ov2.Days[0].NewUsers != 0 {
			t.Fatalf("cache was mutated via returned Days slice: %+v", ov2.Days[0])
		}
		if store.calls.Load() != 1 {
			t.Fatalf("expected 1 store call before midnight, got %d", store.calls.Load())
		}

		// Populate all 3 windows, then cross 2 Beijing midnights.
		for _, w := range []entity.Window{entity.Window7D, entity.Window30D} {
			if _, _, err := svc.GetOverview(context.Background(), w); err != nil {
				t.Fatal(err)
			}
		}

		mu.Lock()
		current = time.Date(2026, 12, 22, 0, 0, 5, 0, BeijingLocation)
		mu.Unlock()
		ov3, hit3, err := svc.GetOverview(context.Background(), entity.WindowToday)
		if err != nil || hit3 || ov3.RangeStart != "2026-12-22" {
			t.Fatalf("post-midnight #1 hit=%v start=%s err=%v", hit3, ov3.RangeStart, err)
		}

		mu.Lock()
		current = time.Date(2026, 12, 23, 0, 0, 5, 0, BeijingLocation)
		mu.Unlock()
		ov4, hit4, err := svc.GetOverview(context.Background(), entity.WindowToday)
		if err != nil || hit4 || ov4.RangeStart != "2026-12-23" {
			t.Fatalf("post-midnight #2 hit=%v start=%s err=%v", hit4, ov4.RangeStart, err)
		}
		if svc.cacheSize() > 3 {
			t.Fatalf("cache grew beyond 3 windows: size=%d", svc.cacheSize())
		}
	})
}
