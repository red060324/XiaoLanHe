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
)

type spyBypassProvider struct {
	lastInput entity.SearchInput
}

func (p *spyBypassProvider) Health(context.Context) (entity.Health, error) {
	return entity.Health{}, nil
}
func (p *spyBypassProvider) Create(context.Context, string, string) (entity.AcceptedDocument, error) {
	return entity.AcceptedDocument{}, nil
}
func (p *spyBypassProvider) Track(context.Context, string) (entity.Track, error) {
	return entity.Track{}, nil
}
func (p *spyBypassProvider) List(context.Context, entity.ListInput) (entity.DocumentList, error) {
	return entity.DocumentList{}, nil
}
func (p *spyBypassProvider) Delete(context.Context, string) (entity.DeleteResult, error) {
	return entity.DeleteResult{}, nil
}
func (p *spyBypassProvider) Search(_ context.Context, in entity.SearchInput) (entity.SearchResult, error) {
	p.lastInput = in
	return entity.SearchResult{
		Query:    in.Query,
		Provider: "graphiti",
		Mode:     in.Mode,
		Items:    []entity.Evidence{{EvidenceID: "gr-1", Kind: "chunk", Text: "ok", SourceKey: "xlh-g-demo-01.txt"}},
	}, nil
}

func TestKnowledgeSearchBypassCacheQueryParam(t *testing.T) {
	provider := &spyBypassProvider{}
	svc := knowledge.NewService(provider)
	h := server.New()
	NewHTTP(svc, nil, "").Register(h)

	// 1. Omitted -> false.
	r := ut.PerformRequest(h.Engine, http.MethodGet, "/api/knowledge/search?query=boss&limit=3", nil)
	if r.Code != 200 || provider.lastInput.BypassCache {
		t.Fatalf("omitted bypassCache: code=%d bypass=%v body=%s", r.Code, provider.lastInput.BypassCache, r.Body.String())
	}

	// 2. bypassCache=false -> false.
	r = ut.PerformRequest(h.Engine, http.MethodGet, "/api/knowledge/search?query=boss&limit=3&bypassCache=false", nil)
	if r.Code != 200 || provider.lastInput.BypassCache {
		t.Fatalf("bypassCache=false: code=%d bypass=%v", r.Code, provider.lastInput.BypassCache)
	}

	// 3. bypassCache=true -> true.
	r = ut.PerformRequest(h.Engine, http.MethodGet, "/api/knowledge/search?query=boss&limit=3&bypassCache=true", nil)
	if r.Code != 200 || !provider.lastInput.BypassCache {
		t.Fatalf("bypassCache=true: code=%d bypass=%v", r.Code, provider.lastInput.BypassCache)
	}

	// 4. bypassCache=abc -> HTTP 400 + JSON code="invalid_request".
	r = ut.PerformRequest(h.Engine, http.MethodGet, "/api/knowledge/search?query=boss&bypassCache=abc", nil)
	if r.Code != 400 {
		t.Fatalf("invalid bypassCache expected 400, got %d body=%s", r.Code, r.Body.String())
	}
	var errEnv struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(r.Body.Bytes(), &errEnv); err != nil || errEnv.Error.Code != "invalid_request" {
		t.Fatalf("expected JSON code=invalid_request, got body=%s", r.Body.String())
	}
}
