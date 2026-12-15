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
