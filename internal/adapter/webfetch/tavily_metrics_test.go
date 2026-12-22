package webfetch

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	platformmetrics "github.com/red060324/XiaoLanHe/internal/platform/metrics"
)

func TestTavilyFetcherRecordsWebFetchMetricsByOutcome(t *testing.T) {
	mode := "ok"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch mode {
		case "ok":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"results":[{"url":"http://127.0.0.1/page","raw_content":"# Guide\n` + strings.Repeat("Detailed gameplay guide text. ", 20) + `"}]}`))
		case "empty":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"results":[{"url":"http://127.0.0.1/page","raw_content":"short"}]}`))
		case "error":
			w.WriteHeader(http.StatusBadGateway)
		}
	}))
	defer srv.Close()

	fetcher := NewTavilyFetcher(TavilyFetchConfig{
		BaseURL:              srv.URL,
		APIKey:               "test-tavily-key",
		Timeout:              2 * time.Second,
		MinValidChars:        80,
		AllowLoopbackForTest: true,
	})

	if _, err := fetcher.Fetch(context.Background(), srv.URL+"/page"); err != nil {
		t.Fatalf("expected ok fetch, got %v", err)
	}
	mode = "empty"
	if _, err := fetcher.Fetch(context.Background(), srv.URL+"/page"); err == nil {
		t.Fatal("expected empty_shell error")
	}
	mode = "error"
	if _, err := fetcher.Fetch(context.Background(), srv.URL+"/page"); err == nil {
		t.Fatal("expected upstream error")
	}

	out := string(platformmetrics.Default().Prometheus())
	for _, want := range []string{
		`xiaolanhe_assistant_web_fetch_total{provider="tavily",outcome="ok"}`,
		`xiaolanhe_assistant_web_fetch_total{provider="tavily",outcome="empty_shell"}`,
		`xiaolanhe_assistant_web_fetch_total{provider="tavily",outcome="error"}`,
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected Tavily web_fetch metric %q in:\n%s", want, out)
		}
	}
}
