package usecase

import (
	"context"
	"log/slog"
	"net/netip"
	"sync"
	"time"

	"github.com/red060324/XiaoLanHe/internal/aiquota/entity"
)

type Store interface {
	Reserve(context.Context, entity.Bucket) (entity.Result, error)
	DeleteBefore(context.Context, time.Time) error
}

type slot struct {
	busy bool
	key  entity.Digest
}

// Service is shared by all public AI endpoints in the process. Capacity
// depends only on active handlers, never on the number of past visitors.
type Service struct {
	store      Store
	secret     [32]byte
	now        func() time.Time
	mu         sync.Mutex
	highMinute int64
	used       [entity.Search + 1]int
	slots      [entity.MaxConcurrent]slot
}

func New(store Store, secret [32]byte) *Service {
	if store == nil {
		panic("ai quota store is required")
	}
	return &Service{store: store, secret: secret, now: time.Now}
}

func (s *Service) advanceLocked(t time.Time) bool {
	minute := t.Unix() / 60
	if minute < s.highMinute {
		return false
	}
	if minute > s.highMinute {
		s.highMinute = minute
		clear(s.used[:])
	}
	return true
}

func (s *Service) claim(k entity.Kind, user int64, ip netip.Addr) (entity.Bucket, int, entity.Decision) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	if k.String() == "" || !s.advanceLocked(now) {
		return entity.Bucket{At: now}, -1, entity.Decide(entity.Unavailable, now)
	}
	b, key := entity.NewBucket(s.secret, k, user, ip, now)
	available, n := -1, 0
	for i, sl := range s.slots {
		if !sl.busy {
			available = i
		} else if sl.key == key {
			n++
		}
	}
	if available < 0 {
		return b, -1, entity.Decision{Result: entity.Capacity, RetryAfter: 1}
	}
	if n >= b.Limits.Concurrent {
		return b, -1, entity.Decide(entity.Concurrency, now)
	}
	if s.used[k] >= entity.GroupPerMinute {
		return b, -1, entity.Decide(entity.Capacity, now)
	}
	s.used[k]++
	s.slots[available] = slot{true, key}
	return b, available, entity.Decide(entity.Allowed, now)
}

// Acquire returns exactly one idempotent release on success. A caller never
// holds the mutex over I/O. An unknown commit keeps the group reservation.
func (s *Service) Acquire(ctx context.Context, k entity.Kind, user int64, ip netip.Addr) (func(), entity.Decision) {
	if ctx.Err() != nil {
		return nil, entity.Decision{Result: entity.Unavailable, RetryAfter: 1}
	}
	timeout, cancel := context.WithTimeout(ctx, entity.ReserveTimeout)
	defer cancel()
	b, index, decision := s.claim(k, user, ip)
	if index < 0 {
		return nil, decision
	}
	charged, granted := false, false
	release := sync.OnceFunc(func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.slots[index] = slot{}
		if !charged && s.highMinute == b.At.Unix()/60 {
			s.used[k]--
		}
	})
	defer func() {
		if !granted {
			release()
		}
	}()
	result, err := s.store.Reserve(timeout, b)
	charged = result == entity.Allowed || result == entity.Uncertain
	if err != nil || timeout.Err() != nil || result == entity.Uncertain {
		return nil, entity.Decide(entity.Unavailable, b.At)
	}
	if result != entity.Allowed {
		if result != entity.Minute && result != entity.Day {
			result = entity.Unavailable
		}
		return nil, entity.Decide(result, b.At)
	}
	granted = true
	return release, entity.Decide(entity.Allowed, b.At)
}

// RunCleanup is the single cleanup loop. It remains active when the public
// quota flag is off so data left behind by a previous deployment expires.
func (s *Service) RunCleanup(ctx context.Context) {
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	for ctx.Err() == nil {
		s.cleanup(ctx)
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func (s *Service) cleanup(ctx context.Context) {
	s.mu.Lock()
	now := s.now()
	ok := s.advanceLocked(now)
	s.mu.Unlock()
	if !ok {
		slog.WarnContext(ctx, "ai quota cleanup deferred", "event", "ai_quota.cleanup", "outcome", "clock")
		return
	}
	bounded, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	if err := s.store.DeleteBefore(bounded, entity.DeleteBefore(now)); err != nil && ctx.Err() == nil {
		slog.WarnContext(ctx, "ai quota cleanup failed", "event", "ai_quota.cleanup", "outcome", "storage")
	}
}
