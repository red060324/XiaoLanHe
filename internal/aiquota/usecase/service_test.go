package usecase

import (
	"context"
	"errors"
	"net/netip"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/red060324/XiaoLanHe/internal/aiquota/entity"
)

type fakeStore struct {
	reserve func(context.Context, entity.Bucket) (entity.Result, error)
	cutoff  time.Time
}

func (s *fakeStore) Reserve(ctx context.Context, b entity.Bucket) (entity.Result, error) {
	if s.reserve != nil {
		return s.reserve(ctx, b)
	}
	return entity.Allowed, nil
}
func (s *fakeStore) DeleteBefore(_ context.Context, day time.Time) error { s.cutoff = day; return nil }
func newTestService(store Store, at *time.Time) *Service {
	s := New(store, [32]byte{1})
	s.now = func() time.Time { return *at }
	return s
}

var guest = netip.MustParseAddr("203.0.113.2")

func TestIdentityWindowAndLimits(t *testing.T) {
	now := time.Date(2026, 12, 29, 15, 59, 59, 700000000, time.UTC)
	var buckets []entity.Bucket
	store := &fakeStore{reserve: func(_ context.Context, b entity.Bucket) (entity.Result, error) {
		buckets = append(buckets, b)
		return entity.Allowed, nil
	}}
	s := newTestService(store, &now)
	take := func(group entity.Kind, id int64, ip netip.Addr) func() {
		done, d := s.Acquire(context.Background(), group, id, ip)
		if d.Result != entity.Allowed {
			t.Fatalf("not allowed: %v", d)
		}
		return done
	}
	first := take(entity.Chat, 0, guest)
	if _, d := s.Acquire(context.Background(), entity.Chat, 0, guest); d.Result != entity.Concurrency {
		t.Fatal(d)
	}
	take(entity.Title, 0, guest)()
	left := take(entity.Chat, 7, guest)
	right := take(entity.Chat, 7, netip.MustParseAddr("::1"))
	if _, d := s.Acquire(context.Background(), entity.Chat, 7, guest); d.Result != entity.Concurrency {
		t.Fatal(d)
	}
	take(entity.Chat, 8, guest)()
	left()
	right()
	if buckets[0].Day.Format("2006-01-02") != "2026-12-29" || buckets[0].Minute != 1439 || buckets[0].Limits.Minute != 6 || buckets[0].Limits.Day != 30 || buckets[2].Limits.Day != 120 || buckets[2].Limits.Minute != 12 || buckets[0].Digest == buckets[1].Digest || buckets[2].Digest != buckets[3].Digest || buckets[2].Digest == buckets[4].Digest {
		t.Fatal("identity/limits")
	}
	now = now.Add(time.Second)
	if _, d := s.Acquire(context.Background(), entity.Chat, 0, guest); d.Result != entity.Concurrency {
		t.Fatalf("midnight slot lost %v", d)
	}
	first()
	first()
	take(entity.Chat, 0, guest)()
	if buckets[5].Digest == buckets[0].Digest || buckets[5].Minute != 0 {
		t.Fatal("daily key must rotate")
	}
	s.cleanup(context.Background())
	if store.cutoff.Format("2006-01-02") != "2026-12-29" {
		t.Fatal("no midnight grace")
	}
	now = now.Add(time.Minute)
	s.cleanup(context.Background())
	if store.cutoff.Format("2006-01-02") != "2026-12-30" {
		t.Fatal(store.cutoff)
	}
	now = now.Add(-2 * time.Minute)
	s.cleanup(context.Background())
	if _, d := s.Acquire(context.Background(), entity.Search, 14, guest); d.Result != entity.Unavailable || store.cutoff.Format("2006-01-02") != "2026-12-30" {
		t.Fatal("clock regression")
	}
}

func TestRetryBoundaryAndMinuteReservations(t *testing.T) {
	now := time.Date(2026, 12, 29, 4, 34, 56, 200000000, time.UTC)
	outcome := entity.Minute
	store := &fakeStore{reserve: func(_ context.Context, _ entity.Bucket) (entity.Result, error) {
		if outcome == entity.Unavailable || outcome == entity.Uncertain {
			return outcome, errors.New("no receipt")
		}
		return outcome, nil
	}}
	s := newTestService(store, &now)
	for _, tc := range []struct {
		code  entity.Result
		retry int
	}{{entity.Minute, 4}, {entity.Day, 41104}, {entity.Unavailable, 1}, {entity.Uncertain, 1}} {
		outcome = tc.code
		for range 20 {
			release, d := s.Acquire(context.Background(), entity.Search, 0, guest)
			if release != nil || d.RetryAfter != tc.retry || (d.Result != outcome && !(outcome == entity.Uncertain && d.Result == entity.Unavailable)) {
				t.Fatalf("%v %v", tc, d)
			}
		}
	}
	outcome = entity.Allowed
	for i := range 40 {
		done, d := s.Acquire(context.Background(), entity.Search, int64(i+1), guest)
		if d.Result != entity.Allowed {
			t.Fatalf("#%d %v", i, d)
		}
		done()
	}
	if _, d := s.Acquire(context.Background(), entity.Search, 90, guest); d.Result != entity.Capacity || d.RetryAfter != 4 {
		t.Fatal(d)
	}
	now = now.Add(-time.Minute)
	if _, d := s.Acquire(context.Background(), entity.Search, 90, guest); d.Result != entity.Unavailable {
		t.Fatal(d)
	}
	now = now.Add(time.Minute)
	if _, d := s.Acquire(context.Background(), entity.Search, 90, guest); d.Result != entity.Capacity {
		t.Fatal(d)
	}
	now = now.Add(time.Minute)
	done, d := s.Acquire(context.Background(), entity.Search, 90, guest)
	if d.Result != entity.Allowed {
		t.Fatal(d)
	}
	done()
}

func TestConcurrentSlotsCancelAndUnwind(t *testing.T) {
	s := New(&fakeStore{}, [32]byte{1})
	var wg sync.WaitGroup
	var admitted atomic.Int32
	var leases = make(chan func(), 32)
	for i := range 32 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if done, d := s.Acquire(context.Background(), entity.Chat, int64(i+1), guest); d.Result == entity.Allowed {
				admitted.Add(1)
				leases <- done
			} else if d.Result != entity.Capacity || d.RetryAfter != 1 {
				t.Errorf("unexpected %v", d)
			}
		}()
	}
	wg.Wait()
	close(leases)
	if admitted.Load() != 4 {
		t.Fatal(admitted.Load())
	}
	for release := range leases {
		release()
		release()
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if done, _ := s.Acquire(ctx, entity.Chat, 0, guest); done != nil {
		t.Fatal("accepted cancellation")
	}
	for range 4 {
		done, d := s.Acquire(context.Background(), entity.Chat, 0, guest)
		if d.Result != entity.Allowed {
			t.Fatal(d)
		}
		done()
	}
}

func TestAnonymousChurnAndCleanupStop(t *testing.T) {
	at := time.Date(2026, 12, 29, 4, 0, 0, 0, time.UTC)
	s := newTestService(&fakeStore{}, &at)
	for i := range 10000 {
		if i%entity.GroupPerMinute == 0 {
			at = at.Add(time.Minute)
		}
		done, d := s.Acquire(context.Background(), entity.Search, 0, netip.AddrFrom4([4]byte{192, 0, byte(i >> 8), byte(i)}))
		if done == nil {
			t.Fatal(d)
		}
		done()
		done()
	}
	if s.slots != [entity.MaxConcurrent]slot{} {
		t.Fatal("subject retained after release")
	}
	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan struct{})
	go func() { defer close(stopped); s.RunCleanup(ctx) }()
	cancel()
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("cleanup did not stop")
	}
}

func TestOverlappingClaimsAndCancelledCommit(t *testing.T) {
	at := time.Date(2026, 12, 29, 15, 59, 59, 700000000, time.UTC)
	if r := entity.Decide(entity.Day, at); r.RetryAfter != 1 {
		t.Fatal(r)
	}
	ctx, cancel := context.WithCancel(context.Background())
	s := newTestService(&fakeStore{reserve: func(context.Context, entity.Bucket) (entity.Result, error) {
		cancel() // PG durably charged one, but the request has already ended
		return entity.Allowed, nil
	}}, &at)
	if done, _ := s.Acquire(ctx, entity.Chat, 0, guest); done != nil || s.used[entity.Chat] != 1 || s.slots != [entity.MaxConcurrent]slot{} {
		t.Fatal("cancelled receipt refunded or leaked")
	}
	s.store = &fakeStore{}
	old, d := s.Acquire(context.Background(), entity.Chat, 0, guest)
	if old == nil {
		t.Fatal(d)
	}
	at = at.Add(time.Second)
	if _, d = s.Acquire(context.Background(), entity.Chat, 0, guest); d.Result != entity.Concurrency || d.RetryAfter != 1 {
		t.Fatal(d)
	}
	for i := range entity.GroupPerMinute {
		release, d := s.Acquire(context.Background(), entity.Chat, int64(i+1), guest)
		if release == nil {
			t.Fatal(d)
		}
		release()
	}
	old()
	old()
	at = at.Add(-time.Minute)
	if _, d = s.Acquire(context.Background(), entity.Chat, 0, guest); d.Result != entity.Unavailable {
		t.Fatal(d)
	}
	at = at.Add(time.Minute)
	if _, d = s.Acquire(context.Background(), entity.Chat, 0, guest); d.Result != entity.Capacity {
		t.Fatal("old release or clock rollback reopened capacity")
	}
}
