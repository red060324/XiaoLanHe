package usecase

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

type MemoryLeaseStore interface {
	AcquireMemoryLease(ctx context.Context, sessionDBID int64, ttl time.Duration) (string, bool, error)
	ReleaseMemoryLease(ctx context.Context, sessionDBID int64, token string) error
}

type SessionPostHook func(ctx context.Context, sessionDBID int64)

type AsyncMemoryConfig struct {
	Workers    int
	Capacity   int
	LeaseTTL   time.Duration
	JobTimeout time.Duration
}

func (c AsyncMemoryConfig) withDefaults() AsyncMemoryConfig {
	if c.Workers <= 0 {
		c.Workers = 2
	}
	if c.Capacity <= 0 {
		c.Capacity = 256
	}
	if c.LeaseTTL <= 0 {
		c.LeaseTTL = 45 * time.Second
	}
	if c.JobTimeout <= 0 {
		c.JobTimeout = 25 * time.Second
	}
	return c
}

// AsyncMemoryQueue decouples conversation summary compaction (and optional
// post-compaction preference extraction) from the SSE EOF critical path.
// Duplicate enqueues for the same sessionDBID are coalesced.
type AsyncMemoryQueue struct {
	refresher interface {
		Refresh(context.Context, int64) error
	}
	leases MemoryLeaseStore
	hook   SessionPostHook
	cfg    AsyncMemoryConfig

	mu      sync.Mutex
	pending map[int64]bool
	closed  bool
	queue   chan int64
	wg      sync.WaitGroup
}

func NewAsyncMemoryQueue(
	refresher interface {
		Refresh(context.Context, int64) error
	},
	leases MemoryLeaseStore,
	cfg AsyncMemoryConfig,
) *AsyncMemoryQueue {
	cfg = cfg.withDefaults()
	q := &AsyncMemoryQueue{
		refresher: refresher,
		leases:    leases,
		cfg:       cfg,
		pending:   make(map[int64]bool, cfg.Capacity),
		queue:     make(chan int64, cfg.Capacity),
	}
	for range cfg.Workers {
		q.wg.Add(1)
		go q.worker()
	}
	return q
}

func (q *AsyncMemoryQueue) WithPostHook(hook SessionPostHook) *AsyncMemoryQueue {
	q.mu.Lock()
	q.hook = hook
	q.mu.Unlock()
	return q
}

// Refresh implements legacy.MemoryRefresher non-blockingly so streaming EOF is
// never delayed by summary generation.
func (q *AsyncMemoryQueue) Refresh(_ context.Context, sessionDBID int64) error {
	if sessionDBID <= 0 || q.refresher == nil {
		return nil
	}
	q.mu.Lock()
	if q.closed || q.pending[sessionDBID] {
		q.mu.Unlock()
		return nil
	}
	select {
	case q.queue <- sessionDBID:
		q.pending[sessionDBID] = true
	default:
		slog.Warn("async memory queue full; coalesced refresh skipped", "event", "assistant.memory", "session_id", sessionDBID)
	}
	q.mu.Unlock()
	return nil
}

func (q *AsyncMemoryQueue) Shutdown(ctx context.Context) error {
	q.mu.Lock()
	if !q.closed {
		q.closed = true
		close(q.queue)
	}
	q.mu.Unlock()

	done := make(chan struct{})
	go func() {
		q.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (q *AsyncMemoryQueue) worker() {
	defer q.wg.Done()
	for sessionDBID := range q.queue {
		q.mu.Lock()
		delete(q.pending, sessionDBID)
		hook := q.hook
		q.mu.Unlock()

		q.processSession(sessionDBID, hook)
	}
}

func (q *AsyncMemoryQueue) processSession(sessionDBID int64, hook SessionPostHook) {
	ctx, cancel := context.WithTimeout(context.Background(), q.cfg.JobTimeout)
	defer cancel()

	var token string
	if q.leases != nil {
		var acquired bool
		var err error
		token, acquired, err = q.leases.AcquireMemoryLease(ctx, sessionDBID, q.cfg.LeaseTTL)
		if err != nil {
			slog.Warn("async memory lease error", "event", "assistant.memory", "session_id", sessionDBID, "outcome", "lease_error")
			return
		}
		if !acquired {
			return
		}
		defer func() {
			releaseCtx, releaseCancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer releaseCancel()
			_ = q.leases.ReleaseMemoryLease(releaseCtx, sessionDBID, token)
		}()
	}

	if err := q.refresher.Refresh(ctx, sessionDBID); err != nil {
		slog.Warn("async memory refresh failed", "event", "assistant.memory", "session_id", sessionDBID, "outcome", "error")
		return
	}
	if hook != nil {
		hook(ctx, sessionDBID)
	}
}
