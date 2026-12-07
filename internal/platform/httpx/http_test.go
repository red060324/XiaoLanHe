package httpx

import (
	"context"
	"testing"
)

func TestRequestIDContextPropagation(t *testing.T) {
	if got := RequestIDFromContext(context.Background()); got != "" {
		t.Fatalf("expected empty request id, got %q", got)
	}
	ctx := WithRequestID(context.Background(), "req-abc-123")
	if got := RequestIDFromContext(ctx); got != "req-abc-123" {
		t.Fatalf("expected req-abc-123, got %q", got)
	}
}
