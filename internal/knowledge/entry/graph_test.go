package entry

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/ut"

	"github.com/red060324/XiaoLanHe/internal/knowledge/entity"
	knowledge "github.com/red060324/XiaoLanHe/internal/knowledge/usecase"
	"github.com/red060324/XiaoLanHe/internal/platform/auth"
)

type graphFakeProvider struct {
	labels   []string
	snapshot entity.GraphSnapshot
}

func (p *graphFakeProvider) Health(context.Context) (entity.Health, error) {
	return entity.Health{}, nil
}
func (p *graphFakeProvider) Search(context.Context, entity.SearchInput) (entity.SearchResult, error) {
	return entity.SearchResult{}, nil
}
func (p *graphFakeProvider) Create(context.Context, string, string) (entity.AcceptedDocument, error) {
	return entity.AcceptedDocument{}, nil
}
func (p *graphFakeProvider) Track(context.Context, string) (entity.Track, error) {
	return entity.Track{}, nil
}
func (p *graphFakeProvider) List(context.Context, entity.ListInput) (entity.DocumentList, error) {
	return entity.DocumentList{}, nil
}
func (p *graphFakeProvider) Delete(context.Context, string) (entity.DeleteResult, error) {
	return entity.DeleteResult{}, nil
}
func (p *graphFakeProvider) GraphLabels(context.Context) ([]string, error) {
	return p.labels, nil
}
func (p *graphFakeProvider) Graph(_ context.Context, in entity.GraphInput) (entity.GraphSnapshot, error) {
	out := p.snapshot
	out.Label = in.Label
	return out, nil
}

type graphAuthStub struct{}

func (graphAuthStub) Authenticate(_ context.Context, token string) (auth.Principal, error) {
	switch token {
	case "admin-token":
		return auth.Principal{UserID: 1, Role: auth.RoleAdmin}, nil
	case "user-token":
		return auth.Principal{UserID: 2, Role: auth.RoleUser}, nil
	default:
		return auth.Principal{}, auth.ErrUnauthenticated
	}
}

func TestGraphHTTPEndpoints(t *testing.T) {
	prov := &graphFakeProvider{
		labels: []string{"黑神话：悟空", "艾尔登法环", "RTX 2060"},
		snapshot: entity.GraphSnapshot{
			Nodes: []entity.GraphNode{
				{ID: "1", Label: "黑神话：悟空", EntityType: "content", Descriptions: []string{"国产动作 RPG"}},
			},
			Edges: []entity.GraphEdge{},
		},
	}
	h := NewHTTP(knowledge.NewService(prov), graphAuthStub{}, "http://localhost:8080")
	r := server.Default()
	h.Register(r)

	if w := ut.PerformRequest(r.Engine, http.MethodGet, "/api/knowledge/graph/labels", nil); w.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated status=%d, want 401", w.Code)
	}
	userCookie := ut.Header{Key: "Cookie", Value: "xlh_session=user-token"}
	if w := ut.PerformRequest(r.Engine, http.MethodGet, "/api/knowledge/graph", nil, userCookie); w.Code != http.StatusForbidden {
		t.Fatalf("non-admin status=%d, want 403", w.Code)
	}

	adminCookie := ut.Header{Key: "Cookie", Value: "xlh_session=admin-token"}
	wLabels := ut.PerformRequest(r.Engine, http.MethodGet, "/api/knowledge/graph/labels?q=%E9%BB%91%E7%A5%9E%E8%AF%9D&limit=10", nil, adminCookie)
	if wLabels.Code != http.StatusOK {
		t.Fatalf("labels status=%d body=%s", wLabels.Code, wLabels.Body.String())
	}
	var labelsResp struct {
		Items      []string `json:"items"`
		TotalCount int      `json:"totalCount"`
	}
	if err := json.Unmarshal(wLabels.Body.Bytes(), &labelsResp); err != nil || len(labelsResp.Items) != 1 || labelsResp.TotalCount != 1 {
		t.Fatalf("unexpected labelsResp=%+v err=%v", labelsResp, err)
	}

	wGraph := ut.PerformRequest(r.Engine, http.MethodGet, "/api/knowledge/graph?label=%E9%BB%91%E7%A5%9E%E8%AF%9D%EF%BC%9A%E6%82%9F%E7%A9%BA&maxDepth=2&maxNodes=30", nil, adminCookie)
	if wGraph.Code != http.StatusOK {
		t.Fatalf("graph status=%d body=%s", wGraph.Code, wGraph.Body.String())
	}

	wBad := ut.PerformRequest(r.Engine, http.MethodGet, "/api/knowledge/graph?maxDepth=9", nil, adminCookie)
	if wBad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for maxDepth=9, got %d", wBad.Code)
	}
}

type scopedGraphFakeProvider struct {
	graphFakeProvider
	lastLabelsGameCode string
	lastGraphInput     entity.GraphInput
	deleteErr          error
	scopedLabels       map[string][]string
}

func (p *scopedGraphFakeProvider) GraphLabelsScoped(_ context.Context, gameCode string) ([]string, error) {
	p.lastLabelsGameCode = gameCode
	if list, ok := p.scopedLabels[gameCode]; ok {
		return list, nil
	}
	return p.labels, nil
}

func (p *scopedGraphFakeProvider) GraphScoped(_ context.Context, in entity.GraphInput) (entity.GraphSnapshot, error) {
	p.lastGraphInput = in
	if in.Label == "催化剂 (Catalyst)" {
		return entity.GraphSnapshot{Label: in.Label, Nodes: nil}, nil
	}
	return entity.GraphSnapshot{
		Label: in.Label,
		Nodes: []entity.GraphNode{{ID: "n1", Label: in.Label, EntityType: "Skill"}},
	}, nil
}

func (p *scopedGraphFakeProvider) Delete(context.Context, string) (entity.DeleteResult, error) {
	if p.deleteErr != nil {
		return entity.DeleteResult{}, p.deleteErr
	}
	return entity.DeleteResult{DocumentID: "doc-1", Status: "deleted"}, nil
}

func TestV10ScopedGraphParamsAndDeleteConflictHTTP(t *testing.T) {
	prov := &scopedGraphFakeProvider{
		graphFakeProvider: graphFakeProvider{labels: []string{"全局实体"}},
		scopedLabels: map[string][]string{
			"slay-the-spire": {"催化剂(Catalyst)", "静默猎手"},
		},
		deleteErr: entity.ErrConflict,
	}
	h := NewHTTP(knowledge.NewService(prov), graphAuthStub{}, "http://localhost:8080")
	r := server.Default()
	h.Register(r)

	adminCookie := ut.Header{Key: "Cookie", Value: "xlh_session=admin-token"}
	originHeader := ut.Header{Key: "Origin", Value: "http://localhost:8080"}

	// Scoped labels
	wLabels := ut.PerformRequest(r.Engine, http.MethodGet, "/api/knowledge/graph/labels?gameCode=slay-the-spire&limit=10", nil, adminCookie)
	if wLabels.Code != http.StatusOK || prov.lastLabelsGameCode != "slay-the-spire" {
		t.Fatalf("scoped labels code=%d gameCode=%q body=%s", wLabels.Code, prov.lastLabelsGameCode, wLabels.Body.String())
	}

	// Scoped graph + single-graph resolveNormalizedGraphLabel fallback + includeHistorical=true
	wGraph := ut.PerformRequest(r.Engine, http.MethodGet, "/api/knowledge/graph?gameCode=slay-the-spire&includeHistorical=true&label=%E5%82%AC%E5%8C%96%E5%89%82%20(Catalyst)", nil, adminCookie)
	if wGraph.Code != http.StatusOK || prov.lastGraphInput.GameCode != "slay-the-spire" || !prov.lastGraphInput.IncludeHistorical || prov.lastGraphInput.Label != "催化剂(Catalyst)" {
		t.Fatalf("scoped graph fallback failed: code=%d in=%+v body=%s", wGraph.Code, prov.lastGraphInput, wGraph.Body.String())
	}

	// Invalid gameCode -> 400
	if w := ut.PerformRequest(r.Engine, http.MethodGet, "/api/knowledge/graph/labels?gameCode=../etc/passwd", nil, adminCookie); w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid gameCode, got %d", w.Code)
	}
	// Invalid includeHistorical boolean -> 400
	if w := ut.PerformRequest(r.Engine, http.MethodGet, "/api/knowledge/graph?includeHistorical=maybe", nil, adminCookie); w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid includeHistorical, got %d", w.Code)
	}
	// In-flight DELETE -> 409 Conflict
	if w := ut.PerformRequest(r.Engine, http.MethodDelete, "/api/admin/knowledge/documents/doc-inflight", nil, adminCookie, originHeader); w.Code != http.StatusConflict {
		t.Fatalf("expected 409 for in-flight document delete, got %d body=%s", w.Code, w.Body.String())
	}
}

func TestV3GraphEdgeTemporalWireJSON(t *testing.T) {
	prov := &graphFakeProvider{
		labels: []string{"催化剂(Catalyst)", "中毒"},
		snapshot: entity.GraphSnapshot{
			Nodes: []entity.GraphNode{
				{ID: "n1", Label: "催化剂(Catalyst)", EntityType: "Skill"},
				{ID: "n2", Label: "中毒", EntityType: "Mechanic"},
			},
			Edges: []entity.GraphEdge{
				{
					ID:          "e-active",
					Source:      "n1",
					Target:      "n2",
					Keywords:    "AMPLIFIES",
					Description: "当前版本翻倍中毒层数",
					Weight:      1,
					ValidAt:     "2026-12-26T00:00:00Z",
				},
				{
					ID:          "e-historical",
					Source:      "n1",
					Target:      "n2",
					Keywords:    "AMPLIFIES",
					Description: "旧版本效果",
					Weight:      1,
					ValidAt:     "2025-01-01T00:00:00Z",
					InvalidAt:   "2026-12-26T00:00:00Z",
				},
			},
		},
	}
	h := NewHTTP(knowledge.NewService(prov), graphAuthStub{}, "http://localhost:8080")
	r := server.Default()
	h.Register(r)

	adminCookie := ut.Header{Key: "Cookie", Value: "xlh_session=admin-token"}
	w := ut.PerformRequest(r.Engine, http.MethodGet, "/api/knowledge/graph?label=*&includeHistorical=true", nil, adminCookie)
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	var raw struct {
		Edges []map[string]any `json:"edges"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &raw); err != nil {
		t.Fatalf("decode graph response: %v", err)
	}
	if len(raw.Edges) != 2 {
		t.Fatalf("expected 2 edges, got %d", len(raw.Edges))
	}
	// Active edge must emit validAt and OMIT invalidAt (omitempty).
	if raw.Edges[0]["validAt"] != "2026-12-26T00:00:00Z" {
		t.Fatalf("active edge validAt=%v", raw.Edges[0]["validAt"])
	}
	if _, hasInvalid := raw.Edges[0]["invalidAt"]; hasInvalid {
		t.Fatalf("active edge must omit invalidAt, got %v", raw.Edges[0])
	}
	// Historical edge must emit both validAt and invalidAt.
	if raw.Edges[1]["validAt"] != "2025-01-01T00:00:00Z" || raw.Edges[1]["invalidAt"] != "2026-12-26T00:00:00Z" {
		t.Fatalf("historical edge timestamps mismatch: %v", raw.Edges[1])
	}
}
