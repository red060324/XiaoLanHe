package lightrag

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/red060324/XiaoLanHe/internal/knowledge/entity"
)

func TestClientGraphLabelsAndGraphParsing(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/graph/label/list":
			_ = json.NewEncoder(w).Encode([]string{"黑神话：悟空", "Game Science", "RTX 2060"})
		case "/graphs":
			if r.URL.Query().Get("label") != "黑神话：悟空" || r.URL.Query().Get("max_depth") != "2" || r.URL.Query().Get("max_nodes") != "30" {
				t.Errorf("unexpected query: %s", r.URL.RawQuery)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"nodes": []map[string]any{
					{
						"id":     "n1",
						"labels": []string{"黑神话：悟空"},
						"properties": map[string]any{
							"entity_id":   "黑神话：悟空",
							"entity_type": "content",
							"description": "第一段描述。<SEP>第二段描述。<SEP>第一段描述。",
						},
					},
					{
						"id":     "n2",
						"labels": []string{"Game Science"},
						"properties": map[string]any{
							"entity_id":   "Game Science",
							"entity_type": "organization",
							"description": "游戏科学开发团队。",
						},
					},
				},
				"edges": []map[string]any{
					{
						"id":     "e1",
						"type":   "DIRECTED",
						"source": "n2",
						"target": "n1",
						"properties": map[string]any{
							"weight":      2.0,
							"keywords":    "开发商",
							"description": "Game Science 开发了黑神话：悟空。",
						},
					},
					{
						"id":         "e-dangling",
						"source":     "n2",
						"target":     "missing-node",
						"properties": map[string]any{"weight": 1.0},
					},
				},
				"is_truncated": true,
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client, err := NewClient(Config{
		BaseURL:          srv.URL,
		APIKey:           testAPIKey,
		Workspace:        "xiaolanhe_v1",
		WorkingDirectory: "/app/data/rag_storage",
		FenceMode:        "none",
		AllowInsecure:    true,
		Timeout:          2 * time.Second,
	})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	labels, err := client.GraphLabels(context.Background())
	if err != nil || len(labels) != 3 {
		t.Fatalf("GraphLabels: labels=%v err=%v", labels, err)
	}

	snapshot, err := client.Graph(context.Background(), entity.GraphInput{
		Label:    "黑神话：悟空",
		MaxDepth: 2,
		MaxNodes: 30,
	})
	if err != nil {
		t.Fatalf("Graph: %v", err)
	}
	if !snapshot.IsTruncated || len(snapshot.Nodes) != 2 || len(snapshot.Edges) != 1 {
		t.Fatalf("unexpected snapshot: %+v", snapshot)
	}
	if len(snapshot.Nodes[0].Descriptions) != 2 {
		t.Fatalf("expected deduplicated 2 descriptions, got %+v", snapshot.Nodes[0].Descriptions)
	}
	if snapshot.Edges[0].Keywords != "开发商" {
		t.Fatalf("unexpected edge: %+v", snapshot.Edges[0])
	}
}
