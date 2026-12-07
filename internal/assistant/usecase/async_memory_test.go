package usecase

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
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
