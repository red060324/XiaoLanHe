package steamprice

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type memCache struct {
	mu   sync.Mutex
	data map[string]string
}

func (m *memCache) Get(_ context.Context, key string) (string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	v, ok := m.data[key]
	return v, ok
}

func (m *memCache) Set(_ context.Context, key, val string, _ time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.data == nil {
		m.data = make(map[string]string)
	}
	m.data[key] = val
}

func TestSteamMultiRegionPriceClient(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/storesearch/":
			_, _ = w.Write([]byte(`{"total":1,"items":[{"id":367520,"type":"app","name":"Hollow Knight"}]}`))
		case "/api/appdetails":
			cc := r.URL.Query().Get("cc")
			switch cc {
			case "CN":
				_, _ = w.Write([]byte(`{"367520":{"success":true,"data":{"name":"Hollow Knight","is_free":false,"price_overview":{"currency":"CNY","initial":5800,"final":2900,"discount_percent":50,"initial_formatted":"¥ 58.00","final_formatted":"¥ 29.00"}}}}`))
			case "HK":
				_, _ = w.Write([]byte(`{"367520":{"success":true,"data":{"name":"Hollow Knight","is_free":false,"price_overview":{"currency":"HKD","initial":9500,"final":4750,"discount_percent":50,"initial_formatted":"HK$ 95.00","final_formatted":"HK$ 47.50"}}}}`))
			case "US":
				_, _ = w.Write([]byte(`{"367520":{"success":true,"data":{"name":"Hollow Knight","is_free":false,"price_overview":{"currency":"USD","initial":1499,"final":749,"discount_percent":50,"initial_formatted":"$14.99","final_formatted":"$7.49"}}}}`))
			case "JP":
				_, _ = w.Write([]byte(`{"367520":{"success":true,"data":{"name":"Hollow Knight","is_free":false,"price_overview":{"currency":"JPY","initial":170000,"final":85000,"discount_percent":50,"initial_formatted":"¥ 1,700","final_formatted":"¥ 850"}}}}`))
			case "TW":
				_, _ = w.Write([]byte(`{"367520":{"success":true,"data":{"name":"Hollow Knight","is_free":false,"price_overview":{"currency":"TWD","initial":26800,"final":13400,"discount_percent":50,"initial_formatted":"NT$ 268","final_formatted":"NT$ 134"}}}}`))
			case "KR":
				_, _ = w.Write([]byte(`{"367520":{"success":true,"data":{"name":"Hollow Knight","is_free":false,"price_overview":{"currency":"KRW","initial":1650000,"final":825000,"discount_percent":50,"initial_formatted":"₩ 16,500","final_formatted":"₩ 8,250"}}}}`))
			default:
				_, _ = w.Write([]byte(`{"367520":{"success":false}}`))
			}
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	cache := &memCache{}
	client := NewClient(Config{BaseURL: srv.URL, Timeout: 2 * time.Second}, cache)

	quote, found, err := client.LookupMultiRegion(context.Background(), "《Hollow Knight》多少钱", "顺便看看韩区和港区价格")
	if err != nil || !found {
		t.Fatalf("found=%v err=%v", found, err)
	}
	if quote.AppID != 367520 || len(quote.Regions) != 6 {
		t.Fatalf("appID=%d regions=%d: %#v", quote.AppID, len(quote.Regions), quote.Regions)
	}
	if !strings.Contains(quote.Formatted, "国区") || !strings.Contains(quote.Formatted, "港区") || !strings.Contains(quote.Formatted, "韩区") || !strings.Contains(quote.Formatted, "-50%") {
		t.Fatalf("unexpected formatted markdown:\n%s", quote.Formatted)
	}

	firstCallHits := hits.Load()
	// Second call must hit cache with 0 additional HTTP requests.
	quote2, found2, err2 := client.LookupMultiRegion(context.Background(), "Hollow Knight", "韩区")
	if err2 != nil || !found2 || quote2.AppID != 367520 {
		t.Fatalf("second lookup failed: found=%v err=%v", found2, err2)
	}
	if hits.Load() != firstCallHits {
		t.Fatalf("expected cached lookup to make 0 extra HTTP requests; before=%d after=%d", firstCallHits, hits.Load())
	}
}
