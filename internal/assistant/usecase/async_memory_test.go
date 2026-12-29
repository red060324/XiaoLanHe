package usecase

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/red060324/XiaoLanHe/internal/platform/aiusage"
	"github.com/red060324/XiaoLanHe/internal/platform/telemetry"
)

type stubRefresher struct {
	delay time.Duration
	calls atomic.Int32
}

func (s *stubRefresher) Refresh(_ context.Context, _ int64) error {
	if s.delay > 0 {
		time.Sleep(s.delay)
	}
	s.calls.Add(1)
	return nil
}

func TestAsyncMemoryQueueNonBlockingAndCoalesces(t *testing.T) {
	refresher := &stubRefresher{delay: 30 * time.Millisecond}
	q := NewAsyncMemoryQueue(refresher, nil, AsyncMemoryConfig{Workers: 1, Capacity: 8})

	start := time.Now()
	for range 5 {
		if err := q.Refresh(context.Background(), 99); err != nil {
			t.Fatal(err)
		}
	}
	if elapsed := time.Since(start); elapsed > 20*time.Millisecond {
		t.Fatalf("Refresh blocked caller for %v", elapsed)
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := q.Shutdown(shutdownCtx); err != nil {
		t.Fatal(err)
	}
	if got := refresher.calls.Load(); got < 1 || got > 2 {
		t.Fatalf("expected coalesced calls in [1,2], got %d", got)
	}
}

func TestAsyncMemoryDefaultBudgetCoversSequentialSummaryAndHook(t *testing.T) {
	cfg := (AsyncMemoryConfig{}).withDefaults()
	if cfg.JobTimeout != 25*time.Second || cfg.LeaseTTL != 45*time.Second {
		t.Fatalf("unexpected defaults: JobTimeout=%v LeaseTTL=%v", cfg.JobTimeout, cfg.LeaseTTL)
	}
	refresher := &stubRefresher{delay: 15 * time.Millisecond}
	var hookDeadlineOK atomic.Bool
	q := NewAsyncMemoryQueue(refresher, nil, AsyncMemoryConfig{Workers: 1, Capacity: 4}).
		WithPostHook(func(ctx context.Context, _ int64) {
			if dl, ok := ctx.Deadline(); ok && time.Until(dl) > 10*time.Second {
				hookDeadlineOK.Store(true)
			}
		})
	if err := q.Refresh(context.Background(), 42); err != nil {
		t.Fatal(err)
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := q.Shutdown(shutdownCtx); err != nil {
		t.Fatal(err)
	}
	if !hookDeadlineOK.Load() {
		t.Fatal("expected post-hook to retain >10s deadline budget after summary refresh")
	}
}

func TestDetachedMemoryDoesNotInheritChatAccounting(t *testing.T) {
	result := make(chan bool, 1)
	q := NewAsyncMemoryQueue(&stubRefresher{}, nil, AsyncMemoryConfig{Workers: 1, Capacity: 1}).WithPostHook(func(ctx context.Context, _ int64) {
		result <- telemetry.AISource(ctx) == aiusage.Other && telemetry.ReplyCollector(ctx) == nil
	})
	parent := telemetry.WithAISource(context.Background(), aiusage.Chat)
	parent = telemetry.WithReplyCollector(parent, &aiusage.Collector{})
	if err := q.Refresh(parent, 1); err != nil {
		t.Fatal(err)
	}
	stop, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := q.Shutdown(stop); err != nil {
		t.Fatal(err)
	}
	select {
	case ok := <-result:
		if !ok {
			t.Fatal("chat accounting leaked into background work")
		}
	default:
		t.Fatal("hook did not run")
	}
}
