package websearch

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/red060324/XiaoLanHe/internal/usecase"
)

func TestSearXNGSearch(t *testing.T) {
	t.Run("disabled", func(t *testing.T) {
		result, err := NewSearXNG(false, "", time.Second).Search(context.Background(), "q")
		if err != nil || result.Enabled || result.Query != "q" {
			t.Fatalf("result=%#v err=%v", result, err)
		}
	})
	t.Run("success", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Query().Get("q") != "hello world" {
				t.Fatalf("query=%q", r.URL.RawQuery)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"results":[{"title":"A","url":"https://a","content":"fact","engine":"google"}]}`))
		}))
		defer server.Close()
		result, err := NewSearXNG(true, server.URL, time.Second).Search(context.Background(), "hello world")
		if err != nil || result.Provider != "searxng" || len(result.Items) != 1 || result.Items[0].Source != "google" {
			t.Fatalf("result=%#v err=%v", result, err)
		}
	})
	t.Run("empty result is successful", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"results":[]}`))
		}))
		defer server.Close()
		result, err := NewSearXNG(true, server.URL, time.Second).Search(context.Background(), "q")
		if err != nil || !result.Enabled || len(result.Items) != 0 {
			t.Fatalf("result=%#v err=%v", result, err)
		}
	})
	t.Run("cancelled request returns error", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_, err := NewSearXNG(true, "http://127.0.0.1", time.Second).Search(ctx, "q")
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("err=%v, want context.Canceled", err)
		}
	})
	t.Run("non success response returns error", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusInternalServerError) }))
		defer server.Close()
		_, err := NewSearXNG(true, server.URL, time.Second).Search(context.Background(), "q")
		if err == nil {
			t.Fatal("expected provider error")
		}
	})
	t.Run("invalid response returns error", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`not-json`))
		}))
		defer server.Close()
		_, err := NewSearXNG(true, server.URL, time.Second).Search(context.Background(), "q")
		if err == nil {
			t.Fatal("expected decode error")
		}
	})
	t.Run("oversized response returns error", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"results":[{"title":"A","url":"https://a","content":"` + strings.Repeat("x", 1<<20) + `"}]}`))
		}))
		defer server.Close()
		if _, err := NewSearXNG(true, server.URL, time.Second).Search(context.Background(), "q"); err == nil {
			t.Fatal("expected oversized response error")
		}
	})
	t.Run("recent freshness sends time_range=month, widens once to year with dedup, and preserves Call-1 on Call-2 error", func(t *testing.T) {
		var ranges []string
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			tr := r.URL.Query().Get("time_range")
			ranges = append(ranges, tr)
			if tr == "month" {
				_, _ = w.Write([]byte(`{"results":[{"title":"M1","url":"https://a.example/shared","content":"c1","engine":"bing","publishedDate":"2026-12-10"}]}`))
				return
			}
			_, _ = w.Write([]byte(`{"results":[
				{"title":"Dup","url":"https://a.example/shared","content":"dup","engine":"bing"},
				{"title":"Y2","url":"https://b.example/y2","content":"c2","engine":"google","publishedDate":"2026-09-01"},
				{"title":"Y3","url":"https://c.example/y3","content":"c3","engine":"google"}
			]}`))
		}))
		defer server.Close()

		res, err := NewSearXNG(true, server.URL, time.Second).SearchWithOptions(context.Background(), "Apex 2026", usecase.WebSearchOptions{Limit: 2, Freshness: "recent"})
		if err != nil {
			t.Fatalf("SearchWithOptions err=%v", err)
		}
		if len(ranges) != 2 || ranges[0] != "month" || ranges[1] != "year" {
			t.Fatalf("ranges=%v, want [month year]", ranges)
		}
		if len(res.Items) != 2 || res.Items[0].URL != "https://a.example/shared" || res.Items[1].URL != "https://b.example/y2" {
			t.Fatalf("unexpected items: %+v", res.Items)
		}

		// Call-2 500 preserves Call-1 result
		srvFail2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Query().Get("time_range") == "month" {
				_, _ = w.Write([]byte(`{"results":[{"title":"Only","url":"https://a.example/only","content":"c1","engine":"bing"}]}`))
				return
			}
			w.WriteHeader(http.StatusInternalServerError)
		}))
		defer srvFail2.Close()
		res2, err := NewSearXNG(true, srvFail2.URL, time.Second).SearchWithOptions(context.Background(), "Apex 2026", usecase.WebSearchOptions{Freshness: "recent"})
		if err != nil || len(res2.Items) != 1 || res2.Items[0].URL != "https://a.example/only" {
			t.Fatalf("expected Call-1 preserved: res=%+v err=%v", res2, err)
		}

		// Stable omits time_range
		var stableRange string
		srvStable := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			stableRange = r.URL.Query().Get("time_range")
			_, _ = w.Write([]byte(`{"results":[{"title":"Guide","url":"https://a.example/g","content":"c"}]}`))
		}))
		defer srvStable.Close()
		if _, err := NewSearXNG(true, srvStable.URL, time.Second).SearchWithOptions(context.Background(), "guide", usecase.WebSearchOptions{Freshness: "stable"}); err != nil {
			t.Fatalf("stable err=%v", err)
		}
		if stableRange != "" {
			t.Fatalf("stable search should omit time_range, got %q", stableRange)
		}
	})
}
