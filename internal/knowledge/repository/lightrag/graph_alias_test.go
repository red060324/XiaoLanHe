package lightrag

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/red060324/XiaoLanHe/internal/knowledge/entity"
)

func testAliasClient(t *testing.T, baseURL string, readTimeout, mergeTimeout time.Duration) *Client {
	t.Helper()
	client, err := NewClient(Config{
		BaseURL:          baseURL,
		APIKey:           strings.Repeat("k", 40),
		Workspace:        "xiaolanhe_v1",
		WorkingDirectory: "/app/data/rag_storage",
		AllowInsecure:    true,
		Timeout:          readTimeout,
		MergeTimeout:     mergeTimeout,
	})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	return client
}

func TestGraphAliasClientEndpointsAndContracts(t *testing.T) {
	t.Run("happy path all 4 endpoints, auth headers, url escaping, exact entity_id match", func(t *testing.T) {
		var sawPaths []string
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("X-API-Key") != strings.Repeat("k", 40) {
				t.Errorf("missing/wrong X-API-Key: %q", r.Header.Get("X-API-Key"))
			}
			if r.Header.Get("LIGHTRAG-WORKSPACE") != "xiaolanhe_v1" {
				t.Errorf("missing/wrong LIGHTRAG-WORKSPACE: %q", r.Header.Get("LIGHTRAG-WORKSPACE"))
			}
			sawPaths = append(sawPaths, r.Method+" "+r.URL.Path)
			switch r.URL.Path {
			case "/graph/label/list":
				_ = json.NewEncoder(w).Encode([]string{"电击(Zap/Zap+)", "电击(Zap)"})
			case "/graphs":
				if r.URL.Query().Get("label") != "电击(Zap/Zap+)" || r.URL.Query().Get("max_depth") != "1" || r.URL.Query().Get("max_nodes") != "1" {
					t.Errorf("unexpected query: %s", r.URL.RawQuery)
				}
				// Neighbor first, exact target second to prove exact entity_id matching.
				_ = json.NewEncoder(w).Encode(map[string]any{
					"nodes": []map[string]any{
						{"id": "1", "properties": map[string]any{"entity_id": "其他邻居", "file_path": "xlh-g-elden-ring-" + strings.Repeat("a", 64) + ".txt"}},
						{"id": "2", "properties": map[string]any{"entity_id": "电击(Zap/Zap+)", "file_path": "xlh-g-slay-the-spire-" + strings.Repeat("b", 64) + ".txt"}},
					},
				})
			case "/documents/pipeline_status":
				_ = json.NewEncoder(w).Encode(map[string]any{
					"busy": false, "recovery_required": false, "destructive_busy": false,
				})
			case "/graph/entities/merge":
				if r.Method != http.MethodPost {
					t.Errorf("want POST, got %s", r.Method)
				}
				var body struct {
					Sources []string `json:"entities_to_change"`
					Target  string   `json:"entity_to_change_into"`
				}
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Errorf("decode merge body: %v", err)
				}
				if body.Target != "电击(Zap)" || len(body.Sources) != 1 || body.Sources[0] != "电击(Zap/Zap+)" {
					t.Errorf("unexpected merge body: %+v", body)
				}
				_ = json.NewEncoder(w).Encode(map[string]any{
					"status":  "success",
					"message": "Successfully merged 1 entities into '电击(Zap)'",
					"data":    map[string]any{"entity_name": "电击(Zap)"},
				})
			default:
				http.NotFound(w, r)
			}
		}))
		defer server.Close()

		c := testAliasClient(t, server.URL, 2*time.Second, 5*time.Second)
		names, err := c.GraphEntityNames(context.Background())
		if err != nil || len(names) != 2 {
			t.Fatalf("GraphEntityNames=%v err=%v", names, err)
		}
		src, err := c.GraphEntitySources(context.Background(), "电击(Zap/Zap+)")
		if err != nil || !strings.HasPrefix(src, "xlh-g-slay-the-spire-") {
			t.Fatalf("GraphEntitySources=%q err=%v", src, err)
		}
		busy, err := c.PipelineBusy(context.Background())
		if err != nil || busy {
			t.Fatalf("PipelineBusy=%v err=%v", busy, err)
		}
		if err := c.MergeGraphEntities(context.Background(), []string{"电击(Zap/Zap+)"}, "电击(Zap)"); err != nil {
			t.Fatalf("MergeGraphEntities err=%v", err)
		}
		if op := lightragOperation(http.MethodPost, "/graph/entities/merge"); op != "graph_merge" {
			t.Fatalf("lightragOperation=%q want graph_merge", op)
		}
	})

	t.Run("contract rejections and status mappings", func(t *testing.T) {
		var mode string
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch mode {
			case "labels_null":
				_, _ = w.Write([]byte("null"))
			case "labels_blank":
				_ = json.NewEncoder(w).Encode([]string{"ok", "   "})
			case "graphs_missing_exact":
				_ = json.NewEncoder(w).Encode(map[string]any{
					"nodes": []map[string]any{{"id": "1", "properties": map[string]any{"entity_id": "other", "file_path": "a"}}},
				})
			case "pipeline_missing_field":
				_ = json.NewEncoder(w).Encode(map[string]any{"busy": false})
			case "pipeline_recovery":
				_ = json.NewEncoder(w).Encode(map[string]any{"busy": false, "recovery_required": true, "destructive_busy": false})
			case "pipeline_destructive":
				_ = json.NewEncoder(w).Encode(map[string]any{"busy": false, "recovery_required": false, "destructive_busy": true})
			case "merge_bad_status":
				_ = json.NewEncoder(w).Encode(map[string]any{"status": "failed", "data": map[string]any{}})
			case "merge_missing_data":
				_ = json.NewEncoder(w).Encode(map[string]any{"status": "success"})
			case "merge_409":
				w.WriteHeader(http.StatusConflict)
			case "merge_400":
				w.WriteHeader(http.StatusBadRequest)
			case "merge_500":
				w.WriteHeader(http.StatusInternalServerError)
			}
		}))
		defer server.Close()
		c := testAliasClient(t, server.URL, 2*time.Second, 2*time.Second)

		mode = "labels_null"
		if _, err := c.GraphEntityNames(context.Background()); !errors.Is(err, entity.ErrContract) {
			t.Fatalf("labels_null want ErrContract got %v", err)
		}
		mode = "labels_blank"
		if _, err := c.GraphEntityNames(context.Background()); !errors.Is(err, entity.ErrContract) {
			t.Fatalf("labels_blank want ErrContract got %v", err)
		}
		mode = "graphs_missing_exact"
		if _, err := c.GraphEntitySources(context.Background(), "target"); !errors.Is(err, entity.ErrNotFound) {
			t.Fatalf("graphs_missing_exact want ErrNotFound got %v", err)
		}
		mode = "pipeline_missing_field"
		if _, err := c.PipelineBusy(context.Background()); !errors.Is(err, entity.ErrContract) {
			t.Fatalf("pipeline_missing_field want ErrContract got %v", err)
		}
		mode = "pipeline_recovery"
		if busy, err := c.PipelineBusy(context.Background()); err != nil || !busy {
			t.Fatalf("pipeline_recovery want busy=true got %v %v", busy, err)
		}
		mode = "pipeline_destructive"
		if busy, err := c.PipelineBusy(context.Background()); err != nil || !busy {
			t.Fatalf("pipeline_destructive want busy=true got %v %v", busy, err)
		}
		mode = "merge_bad_status"
		if err := c.MergeGraphEntities(context.Background(), []string{"A"}, "B"); !errors.Is(err, entity.ErrContract) {
			t.Fatalf("merge_bad_status want ErrContract got %v", err)
		}
		mode = "merge_missing_data"
		if err := c.MergeGraphEntities(context.Background(), []string{"A"}, "B"); !errors.Is(err, entity.ErrContract) {
			t.Fatalf("merge_missing_data want ErrContract got %v", err)
		}
		mode = "merge_409"
		if err := c.MergeGraphEntities(context.Background(), []string{"A"}, "B"); !errors.Is(err, entity.ErrConflict) {
			t.Fatalf("merge_409 want ErrConflict got %v", err)
		}
		mode = "merge_400"
		if err := c.MergeGraphEntities(context.Background(), []string{"A"}, "B"); !errors.Is(err, entity.ErrInvalidInput) {
			t.Fatalf("merge_400 want ErrInvalidInput got %v", err)
		}
		mode = "merge_500"
		if err := c.MergeGraphEntities(context.Background(), []string{"A"}, "B"); !errors.Is(err, entity.ErrUnavailable) {
			t.Fatalf("merge_500 want ErrUnavailable got %v", err)
		}
		// Client-side validation rejects empty or self-merge without calling server.
		if err := c.MergeGraphEntities(context.Background(), []string{"B"}, "B"); !errors.Is(err, entity.ErrInvalidInput) {
			t.Fatalf("self merge want ErrInvalidInput got %v", err)
		}
		if err := c.MergeGraphEntities(context.Background(), nil, "B"); !errors.Is(err, entity.ErrInvalidInput) {
			t.Fatalf("empty sources want ErrInvalidInput got %v", err)
		}
	})

	t.Run("independent merge timeout outlives shorter read timeout and respects context cancel", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-time.After(150 * time.Millisecond):
			case <-r.Context().Done():
				return
			}
			if r.URL.Path == "/graph/label/list" {
				_ = json.NewEncoder(w).Encode([]string{"A"})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "success", "data": map[string]any{"entity_name": "B"}})
		}))
		defer server.Close()

		c := testAliasClient(t, server.URL, 50*time.Millisecond, 300*time.Millisecond)
		if _, err := c.GraphEntityNames(context.Background()); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("150ms read with 50ms readTimeout want DeadlineExceeded, got %v", err)
		}
		if err := c.MergeGraphEntities(context.Background(), []string{"A"}, "B"); err != nil {
			t.Fatalf("150ms merge with 300ms mergeTimeout should succeed, got %v", err)
		}

		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if err := c.MergeGraphEntities(ctx, []string{"A"}, "B"); !errors.Is(err, context.Canceled) {
			t.Fatalf("canceled context want context.Canceled, got %v", err)
		}
	})
}

func TestGraphHealthSnapshotAndType(t *testing.T) {
	t.Run("snapshot preserves blank entity_type as UNKNOWN and steps down when response exceeds 8 MiB", func(t *testing.T) {
		var seenLimits []string
		oversizedPad := strings.Repeat("x", maxHealthSnapshotBytes+1024)
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet || r.URL.Path != "/graphs" {
				t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			}
			label := r.URL.Query().Get("label")
			if label == "*" {
				maxNodes := r.URL.Query().Get("max_nodes")
				seenLimits = append(seenLimits, maxNodes)
				if maxNodes == "1000" {
					// Simulate oversized >8 MiB response at max_nodes=1000.
					_, _ = w.Write([]byte(`{"nodes":[],"padding":"` + oversizedPad + `"}`))
					return
				}
				_ = json.NewEncoder(w).Encode(map[string]any{
					"is_truncated": false,
					"nodes": []map[string]any{
						{"id": "1", "properties": map[string]any{"entity_id": "Apex英雄(Apex Legends)", "entity_type": "Content"}},
						{"id": "2", "properties": map[string]any{"entity_id": "Apex Legends", "entity_type": ""}},
					},
					"edges": []map[string]any{{"id": "e1", "source": "1", "target": "2"}},
				})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"nodes": []map[string]any{
					{"id": "2", "properties": map[string]any{"entity_id": label, "entity_type": "  "}},
				},
			})
		}))
		defer server.Close()

		c := testAliasClient(t, server.URL, 5*time.Second, 5*time.Second)
		samples, truncated, err := c.GraphTypeSnapshot(context.Background(), 1000)
		if err != nil {
			t.Fatalf("GraphTypeSnapshot err=%v", err)
		}
		if !truncated {
			t.Fatalf("expected truncated=true after 1000->500 step-down")
		}
		if len(seenLimits) != 2 || seenLimits[0] != "1000" || seenLimits[1] != "500" {
			t.Fatalf("expected ladder [1000 500], got %v", seenLimits)
		}
		if len(samples) != 2 || samples[0].EntityType != "content" || samples[1].EntityType != "UNKNOWN" {
			t.Fatalf("samples=%+v", samples)
		}

		typ, err := c.GraphEntityType(context.Background(), "Apex Legends")
		if err != nil || typ != "UNKNOWN" {
			t.Fatalf("GraphEntityType=%q err=%v want UNKNOWN", typ, err)
		}
	})
}
