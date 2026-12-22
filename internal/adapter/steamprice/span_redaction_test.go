package steamprice

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func TestLookupMultiRegionSpanOmitsRawGameQuery(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	prev := otel.GetTracerProvider()
	otel.SetTracerProvider(tp)
	t.Cleanup(func() {
		otel.SetTracerProvider(prev)
		_ = tp.Shutdown(context.Background())
	})

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"total":0,"items":[]}`))
	}))
	defer srv.Close()

	client := NewClient(Config{
		Timeout:   2 * time.Second,
		SearchTTL: time.Minute,
		PriceTTL:  time.Minute,
		Regions:   []string{"CN"},
		BaseURL:   srv.URL,
	}, nil)
	const canary = "CANARY_STEAM_USER_QUERY_999"
	_, _, _ = client.LookupMultiRegion(context.Background(), canary, "")

	ended := recorder.Ended()
	if len(ended) == 0 {
		t.Fatal("expected assistant.steam_price.lookup span to be recorded")
	}
	for _, sp := range ended {
		for _, attr := range sp.Attributes() {
			if string(attr.Key) == "game.query" {
				t.Fatalf("steamprice span must not emit game.query attribute")
			}
			if strings.Contains(attr.Value.Emit(), canary) {
				t.Fatalf("steamprice span leaked user query canary in attr %s=%s", attr.Key, attr.Value.Emit())
			}
		}
	}
}
