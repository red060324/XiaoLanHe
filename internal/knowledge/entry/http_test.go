package entry

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/ut"

	"github.com/red060324/XiaoLanHe/internal/knowledge/entity"
	knowledge "github.com/red060324/XiaoLanHe/internal/knowledge/usecase"
	"github.com/red060324/XiaoLanHe/internal/platform/auth"
	"github.com/red060324/XiaoLanHe/internal/platform/httpauth"
	"github.com/red060324/XiaoLanHe/internal/platform/httpx"
)

func TestKnowledgeHTTP(t *testing.T) {
	provider := &providerFake{}
	authenticator := knowledgeAuthenticator{}
	router := server.Default()
	router.Use(httpx.RequestIDMiddleware)
	NewHTTP(knowledge.NewService(provider), authenticator, "https://play.example").Register(router)
	admin := ut.Header{Key: "Cookie", Value: httpauth.CookieName + "=admin"}
	user := ut.Header{Key: "Cookie", Value: httpauth.CookieName + "=user"}
	publicSearch := ut.PerformRequest(router.Engine, "GET", "/api/knowledge/search?query=guide", nil)
	if publicSearch.Code != 200 || !strings.Contains(publicSearch.Body.String(), `"provider":"lightrag"`) {
		t.Fatalf("status=%d body=%s", publicSearch.Code, publicSearch.Body.String())
	}
	forbidden := ut.PerformRequest(router.Engine, "GET", "/api/admin/knowledge/documents", nil, user)
	if forbidden.Code != 403 {
		t.Fatalf("status=%d body=%s", forbidden.Code, forbidden.Body.String())
	}
	searched := ut.PerformRequest(router.Engine, "GET", "/api/knowledge/search?query=guide&mode=mix", nil, admin)
	if searched.Code != 200 || !strings.Contains(searched.Body.String(), `"provider":"lightrag"`) {
		t.Fatalf("status=%d body=%s", searched.Code, searched.Body.String())
	}
	created := ut.PerformRequest(router.Engine, "POST", "/api/knowledge/documents", &ut.Body{Body: bytes.NewBufferString(`{"sourceType":"guide","title":"Guide","contentText":"body"}`), Len: -1}, admin)
	if created.Code != 202 || !strings.Contains(created.Body.String(), `"trackId":"track-1"`) {
		t.Fatalf("status=%d body=%s", created.Code, created.Body.String())
	}
	crossOrigin := ut.PerformRequest(router.Engine, "DELETE", "/api/admin/knowledge/documents/doc-1", nil, admin, ut.Header{Key: "Origin", Value: "https://evil.example"})
	if crossOrigin.Code != 403 || provider.deleteCalls != 0 {
		t.Fatalf("status=%d calls=%d", crossOrigin.Code, provider.deleteCalls)
	}
	deleted := ut.PerformRequest(router.Engine, "DELETE", "/api/admin/knowledge/documents/doc-1", nil, admin)
	if deleted.Code != 202 || provider.deleteCalls != 1 {
		t.Fatalf("status=%d calls=%d body=%s", deleted.Code, provider.deleteCalls, deleted.Body.String())
	}
	invalid := ut.PerformRequest(router.Engine, "GET", "/api/admin/knowledge/documents?pageSize=101", nil, admin)
	if invalid.Code != 400 {
		t.Fatalf("status=%d body=%s", invalid.Code, invalid.Body.String())
	}
}

func TestKnowledgeHTTPRedactsDependencyError(t *testing.T) {
	const canary = "CANARY_LIGHTRAG_PROVIDER_BODY"
	provider := &providerFake{err: errors.New(canary)}
	router := server.Default()
	router.Use(httpx.RequestIDMiddleware)
	NewHTTP(knowledge.NewService(provider), knowledgeAuthenticator{}, "https://play.example").Register(router)

	var output bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&output, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	response := ut.PerformRequest(router.Engine, "GET", "/api/knowledge/search?query=guide&mode=mix", nil, ut.Header{Key: "Cookie", Value: httpauth.CookieName + "=admin"})
	if response.Code != 503 || strings.Contains(output.String(), canary) || !strings.Contains(output.String(), `"error_class":"dependency"`) {
		t.Fatalf("status=%d logs=%s body=%s", response.Code, output.String(), response.Body.String())
	}
}

func TestKnowledgeCreateFailureReturnsOnlyDeterministicSourceKey(t *testing.T) {
	provider := &providerFake{err: entity.ErrUnavailable}
	router := server.Default()
	router.Use(httpx.RequestIDMiddleware)
	NewHTTP(knowledge.NewService(provider), knowledgeAuthenticator{}, "https://play.example").Register(router)
	response := ut.PerformRequest(router.Engine, "POST", "/api/knowledge/documents", &ut.Body{Body: bytes.NewBufferString(`{"sourceType":"guide","title":"Guide","contentText":"body"}`), Len: -1}, ut.Header{Key: "Cookie", Value: httpauth.CookieName + "=admin"})
	body := response.Body.String()
	if response.Code != 503 || !strings.Contains(body, `"sourceKey":"xlh-`) || strings.Contains(body, "body") || strings.Contains(body, "Guide") {
		t.Fatalf("status=%d body=%s", response.Code, body)
	}
}

type knowledgeAuthenticator struct{}

func (knowledgeAuthenticator) Authenticate(_ context.Context, token string) (auth.Principal, error) {
	switch token {
	case "admin":
		return auth.Principal{UserID: 1, Role: auth.RoleAdmin}, nil
	case "user":
		return auth.Principal{UserID: 2, Role: auth.RoleUser}, nil
	default:
		return auth.Principal{}, auth.ErrUnauthenticated
	}
}

type providerFake struct {
	createCalls int
	deleteCalls int
	err         error
}

type stubURLFetcher struct {
	page  entity.FetchedPage
	err   error
	calls int
}

func (s *stubURLFetcher) FetchDraft(_ context.Context, _ string) (entity.FetchedPage, error) {
	s.calls++
	return s.page, s.err
}

func (*providerFake) Health(context.Context) (entity.Health, error) { return entity.Health{}, nil }
func (p *providerFake) Search(_ context.Context, input entity.SearchInput) (entity.SearchResult, error) {
	if p.err != nil {
		return entity.SearchResult{}, p.err
	}
	return entity.SearchResult{Query: input.Query, Provider: "lightrag", Mode: input.Mode, Items: []entity.Evidence{}}, nil
}
func (p *providerFake) Create(_ context.Context, _ string, _ string) (entity.AcceptedDocument, error) {
	p.createCalls++
	if p.err != nil {
		return entity.AcceptedDocument{}, p.err
	}
	return entity.AcceptedDocument{TrackID: "track-1"}, nil
}
func (*providerFake) Track(context.Context, string) (entity.Track, error) {
	return entity.Track{TrackID: "track-1", Documents: []entity.Document{}}, nil
}
func (*providerFake) List(context.Context, entity.ListInput) (entity.DocumentList, error) {
	return entity.DocumentList{Items: []entity.Document{}, Page: 1, PageSize: 20}, nil
}
func (p *providerFake) Delete(_ context.Context, id string) (entity.DeleteResult, error) {
	p.deleteCalls++
	return entity.DeleteResult{DocumentID: id, Status: "deletion_started"}, nil
}

func TestKnowledgeFetchURLPreviewAuthOriginAndZeroWrite(t *testing.T) {
	provider := &providerFake{}
	fetcher := &stubURLFetcher{
		page: entity.FetchedPage{
			URL:               "https://bg3.wiki/wiki/Classes",
			Title:             "Classes",
			ContentText:       "## Playable classes\nBarbarian, Bard, Cleric.",
			SourceType:        "wiki_guide",
			Extractor:         "mediawiki_api",
			SuggestedGameCode: "baldurs-gate-3",
		},
	}
	svc := knowledge.NewService(provider).WithURLFetcher(fetcher)
	router := server.New()
	NewHTTP(svc, knowledgeAuthenticator{}, "https://xlh.example").Register(router)

	post := func(cookie, origin, body string) *ut.ResponseRecorder {
		headers := []ut.Header{{Key: "Content-Type", Value: "application/json"}}
		if cookie != "" {
			headers = append(headers, ut.Header{Key: "Cookie", Value: "xlh_session=" + cookie})
		}
		if origin != "" {
			headers = append(headers, ut.Header{Key: "Origin", Value: origin})
		}
		return ut.PerformRequest(router.Engine, http.MethodPost, "/api/admin/knowledge/fetch-url", &ut.Body{Body: strings.NewReader(body), Len: len(body)}, headers...)
	}

	// 1. Anonymous -> 401 (even without Origin)
	if w := post("", "", `{"url":"https://bg3.wiki/wiki/Classes"}`); w.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous status=%d, want 401", w.Code)
	}
	// 2. Non-admin -> 403
	if w := post("user", "https://xlh.example", `{"url":"https://bg3.wiki/wiki/Classes"}`); w.Code != http.StatusForbidden {
		t.Fatalf("non-admin status=%d, want 403", w.Code)
	}
	// 3. Admin missing Origin -> 403
	if w := post("admin", "", `{"url":"https://bg3.wiki/wiki/Classes"}`); w.Code != http.StatusForbidden {
		t.Fatalf("missing origin status=%d, want 403", w.Code)
	}
	// 4. Admin cross-origin -> 403
	if w := post("admin", "https://evil.example", `{"url":"https://bg3.wiki/wiki/Classes"}`); w.Code != http.StatusForbidden {
		t.Fatalf("cross origin status=%d, want 403", w.Code)
	}
	// 5. Valid admin + allowed origin -> 200 and ZERO LightRAG writes
	w := post("admin", "https://xlh.example", `{"url":"https://bg3.wiki/wiki/Classes"}`)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"suggestedGameCode":"baldurs-gate-3"`) {
		t.Fatalf("valid fetch-url status=%d body=%s", w.Code, w.Body.String())
	}
	if provider.createCalls != 0 || provider.deleteCalls != 0 {
		t.Fatalf("fetch-url must have zero LightRAG write side effects: create=%d delete=%d", provider.createCalls, provider.deleteCalls)
	}

	// 6. SSRF / invalid URL mapped to 400
	fetcher.err = entity.ErrInvalidInput
	if w := post("admin", "https://xlh.example", `{"url":"http://169.254.169.254/latest"}`); w.Code != http.StatusBadRequest {
		t.Fatalf("blocked URL status=%d, want 400", w.Code)
	}
}
