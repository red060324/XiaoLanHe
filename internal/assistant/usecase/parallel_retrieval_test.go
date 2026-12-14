package usecase

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/red060324/XiaoLanHe/internal/assistant/entity"
	catalogentity "github.com/red060324/XiaoLanHe/internal/catalog/entity"
	catalog "github.com/red060324/XiaoLanHe/internal/catalog/usecase"
	legacy "github.com/red060324/XiaoLanHe/internal/usecase"
)

type stubCatalogRetriever struct {
	res catalog.DetailedSearchResult
	err error
}

func (s *stubCatalogRetriever) SearchDetailed(_ context.Context, _ catalog.DetailedSearchInput) (catalog.DetailedSearchResult, error) {
	return s.res, s.err
}
func (s *stubCatalogRetriever) Get(_ context.Context, _ string, _ string, _ string, _ int64) (catalogentity.Game, error) {
	return catalogentity.Game{}, nil
}

type stubKnowledgeRetriever struct {
	delay time.Duration
	items []legacy.Evidence
	err   error
}

func (s *stubKnowledgeRetriever) SearchEvidence(ctx context.Context, _, _, _, _ string, _ int) ([]legacy.Evidence, error) {
	if s.delay > 0 {
		select {
		case <-time.After(s.delay):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return s.items, s.err
}

func TestParallelRetrieverDegradesGracefullyOnLightRAGTimeout(t *testing.T) {
	game := catalogentity.Game{
		ID:        1,
		Slug:      "hollow-knight",
		Name:      "空洞骑士",
		Platforms: []string{"pc", "switch"},
		Editions: []catalogentity.Edition{
			{ID: 10, Code: "standard", Name: "标准版", Prices: []catalogentity.Price{{AmountMinor: 5800, Currency: "CNY", Region: "CN"}}},
		},
	}
	retriever := NewParallelRetriever(
		&stubCatalogRetriever{res: catalog.DetailedSearchResult{Items: []catalogentity.Game{game}}},
		&stubKnowledgeRetriever{delay: 300 * time.Millisecond},
		nil,
		nil,
		ParallelRetrievalConfig{CatalogTimeout: 200 * time.Millisecond, LightRAGTimeout: 40 * time.Millisecond},
	)
	units := []entity.QueryUnit{
		{ID: "q1", Text: "空洞骑士", Sources: []entity.QuerySource{entity.SourceCatalog, entity.SourceLightRAG}, LightRAGMode: entity.LightRAGMix, Freshness: "stable", RequiredFacets: []string{"price", "healing"}},
	}
	outcome, err := retriever.Execute(context.Background(), units, entity.EffectiveConstraints{Region: "CN", Currency: "CNY"}, 1, nil, NewEvidenceStore())
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !outcome.Partial || outcome.AllSourcesFailed {
		t.Fatalf("expected partial outcome, got partial=%v allFailed=%v", outcome.Partial, outcome.AllSourcesFailed)
	}
	if outcome.SourceErrors["lightrag"] != "deadline" {
		t.Fatalf("sourceErrors = %+v", outcome.SourceErrors)
	}
	if len(outcome.Evidence) != 1 || !strings.Contains(outcome.Evidence[0].Content, "58.00") {
		t.Fatalf("evidence = %+v", outcome.Evidence)
	}
	if !slices.Equal(outcome.CoveredFacets, []string{"price"}) || !slices.Equal(outcome.MissingFacets, []string{"healing"}) {
		t.Fatalf("covered=%v missing=%v", outcome.CoveredFacets, outcome.MissingFacets)
	}
}

func TestEvaluateCatalogCandidatesHardFilters(t *testing.T) {
	maxPrice := int64(6000)
	games := []catalogentity.Game{
		{
			ID: 1, Slug: "owned-game", Name: "已购游戏", Owned: true, Platforms: []string{"switch"},
			Editions: []catalogentity.Edition{{Name: "标准版", Prices: []catalogentity.Price{{AmountMinor: 3000, Currency: "CNY", Region: "CN"}}}},
		},
		{
			ID: 2, Slug: "expensive-game", Name: "超预算大作", Platforms: []string{"switch"},
			Editions: []catalogentity.Edition{{Name: "标准版", Prices: []catalogentity.Price{{AmountMinor: 29800, Currency: "CNY", Region: "CN"}}}},
		},
		{
			ID: 3, Slug: "pc-only", Name: "纯PC游戏", Platforms: []string{"pc"},
			Editions: []catalogentity.Edition{{Name: "标准版", Prices: []catalogentity.Price{{AmountMinor: 4800, Currency: "CNY", Region: "CN"}}}},
		},
		{
			ID: 4, Slug: "hollow-knight", Name: "空洞骑士", Summary: "经典动作 RPG", Platforms: []string{"pc", "switch"},
			Editions: []catalogentity.Edition{{Name: "标准版", Prices: []catalogentity.Price{{AmountMinor: 5800, Currency: "CNY", Region: "CN"}}}},
		},
	}
	res := EvaluateCatalogCandidates(games, entity.EffectiveConstraints{
		Region:        "CN",
		Currency:      "CNY",
		MaxPriceMinor: &maxPrice,
		Platforms:     []string{"switch"},
		SoftGenres:    []string{"rpg"},
	}, map[string]string{"hollow-knight": "ev_1"})

	if len(res.Eligible) != 1 || res.Eligible[0].SubjectID != "hollow-knight" {
		t.Fatalf("eligible = %+v", res.Eligible)
	}
	if len(res.Rejected) != 3 {
		t.Fatalf("rejected count = %d, want 3", len(res.Rejected))
	}
}

func TestParallelRetrieverAllFailed(t *testing.T) {
	retriever := NewParallelRetriever(
		&stubCatalogRetriever{err: errors.New("db down")},
		&stubKnowledgeRetriever{err: errors.New("lightrag down")},
		nil,
		nil,
		ParallelRetrievalConfig{},
	)
	units := []entity.QueryUnit{{ID: "q1", Text: "test", Sources: []entity.QuerySource{entity.SourceCatalog, entity.SourceLightRAG}, LightRAGMode: entity.LightRAGMix, Freshness: "stable"}}
	outcome, err := retriever.Execute(context.Background(), units, entity.EffectiveConstraints{}, 1, nil, NewEvidenceStore())
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !outcome.AllSourcesFailed {
		t.Fatalf("expected AllSourcesFailed=true, got %+v", outcome)
	}
}

func TestParallelRetrieverChargesToolBudgetOnlyForWeb(t *testing.T) {
	game := catalogentity.Game{
		ID: 1, Slug: "hollow-knight", Name: "空洞骑士",
		Editions: []catalogentity.Edition{{Name: "标准版", Prices: []catalogentity.Price{{AmountMinor: 5800, Currency: "CNY", Region: "CN"}}}},
	}
	webStub := stubWebRetriever{items: []legacy.Evidence{
		{Source: "web", Title: "Steam Guide", Content: "Guide", URL: "https://store.steampowered.com/app/367520/"},
	}}
	retriever := NewParallelRetriever(
		&stubCatalogRetriever{res: catalog.DetailedSearchResult{Items: []catalogentity.Game{game}}},
		&stubKnowledgeRetriever{items: []legacy.Evidence{{Source: "lightrag", Title: "kb", Content: "kb fact"}}},
		nil,
		webStub,
		ParallelRetrievalConfig{WebEnabled: true},
	)
	budget, err := NewBudget(entity.BudgetLimit{ModelCalls: 6, ToolCalls: 8, Delegations: 2, TimeoutMilliseconds: 10000})
	if err != nil {
		t.Fatal(err)
	}
	units := []entity.QueryUnit{
		{ID: "q1", Text: "空洞骑士", Sources: []entity.QuerySource{entity.SourceCatalog, entity.SourceLightRAG, entity.SourceWeb}, LightRAGMode: entity.LightRAGMix, Freshness: "stable"},
	}
	if _, err := retriever.Execute(context.Background(), units, entity.EffectiveConstraints{Region: "CN", Currency: "CNY"}, 1, budget, NewEvidenceStore()); err != nil {
		t.Fatal(err)
	}
	if budget.Usage().ToolCalls != 1 {
		t.Fatalf("expected only 1 external web tool call charged (not catalog/lightrag), got %d", budget.Usage().ToolCalls)
	}
}
