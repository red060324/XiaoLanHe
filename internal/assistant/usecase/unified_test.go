package usecase

import (
	"context"
	"strings"
	"testing"

	"github.com/red060324/XiaoLanHe/internal/assistant/entity"
	"github.com/red060324/XiaoLanHe/internal/assistant/skill"
	catalogentity "github.com/red060324/XiaoLanHe/internal/catalog/entity"
	catalog "github.com/red060324/XiaoLanHe/internal/catalog/usecase"
	legacy "github.com/red060324/XiaoLanHe/internal/usecase"
)

type stubTriage struct {
	decision entity.TriageDecision
	fallback string
	err      error
}

func (s *stubTriage) Triage(_ context.Context, _, _ string, _ entity.WorkingState, _ map[entity.QuerySource]bool, _ map[entity.LightRAGMode]bool, _ bool, budget *Budget) (entity.TriageDecision, string, error) {
	if err := budget.TakeModel(context.Background()); err != nil {
		return entity.TriageDecision{}, "", err
	}
	return s.decision, s.fallback, s.err
}

type stubAnswerer struct {
	lastReq legacy.AnswerRequest
	reply   string
}

func (s *stubAnswerer) GenerateAnswer(_ context.Context, req legacy.AnswerRequest) (legacy.Answer, error) {
	s.lastReq = req
	return legacy.Answer{Text: s.reply, Model: "fake"}, nil
}
func (s *stubAnswerer) StreamAnswer(_ context.Context, req legacy.AnswerRequest) (legacy.AnswerStream, error) {
	s.lastReq = req
	return nil, nil
}

type stubProfileStore struct {
	profile entity.Profile
	found   bool
}

func (s *stubProfileStore) LoadAssistantProfile(_ context.Context, _ int64) (entity.Profile, bool, error) {
	return s.profile, s.found, nil
}
func (s *stubProfileStore) ReplaceAssistantProfile(_ context.Context, _ int64, p entity.Profile) (entity.Profile, error) {
	return p, nil
}
func (s *stubProfileStore) ClearAssistantProfile(_ context.Context, _ int64) error { return nil }

func TestUnifiedAssistantCatalogFactShortCircuitsLightRAG(t *testing.T) {
	limit := entity.BudgetLimit{ModelCalls: 12, ToolCalls: 12, Delegations: 3, TimeoutMilliseconds: 45000}
	registry, err := skill.Load(limit)
	if err != nil {
		t.Fatal(err)
	}
	game := catalogentity.Game{
		ID: 1, Slug: "hollow-knight", Name: "空洞骑士", Platforms: []string{"pc", "switch"},
		Editions: []catalogentity.Edition{{Name: "标准版", Prices: []catalogentity.Price{{AmountMinor: 5800, Currency: "CNY", Region: "CN"}}}},
	}
	cat := &stubCatalogRetriever{res: catalog.DetailedSearchResult{
		Disambiguation: catalogentity.DisambiguationResult{Status: catalogentity.DisambiguationExact, Exact: &game},
		Items:          []catalogentity.Game{game},
	}}
	// Knowledge retriever fails if called, proving T1 short-circuits it.
	retriever := NewParallelRetriever(cat, &stubKnowledgeRetriever{err: context.DeadlineExceeded}, nil, nil, ParallelRetrievalConfig{})
	answerer := &stubAnswerer{reply: "《空洞骑士》标准版 58.00 CNY [ev_1]"}

	asst, err := NewUnifiedAssistant(
		&stubTriage{decision: entity.TriageDecision{
			SchemaVersion:   2,
			Tier:            entity.TierCatalogFact,
			Intent:          "catalog_price",
			SkillID:         "generic_qa",
			SkillVersion:    "1.0.0",
			ResponseMode:    "qa",
			ResolvedQuery:   "空洞骑士国区标准版多少钱",
			TargetGameQuery: "空洞骑士",
		}},
		retriever,
		cat,
		answerer,
		registry,
		&stubProfileStore{},
		UnifiedConfig{Limit: limit},
	)
	if err != nil {
		t.Fatal(err)
	}

	ans, err := asst.Generate(context.Background(), legacy.AssistantInput{SessionKey: "sess-1", Message: "空洞骑士多少钱", UserID: 1})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(ans.Text, "58.00") {
		t.Fatalf("answer = %q", ans.Text)
	}
	if len(answerer.lastReq.Evidence) != 1 || answerer.lastReq.Evidence[0].ID != "ev_1" || !strings.Contains(answerer.lastReq.Evidence[0].Content, "58.00") {
		t.Fatalf("evidence = %+v", answerer.lastReq.Evidence)
	}
}

func TestUnifiedAssistantCatalogNotFoundDoesNot504(t *testing.T) {
	limit := entity.BudgetLimit{ModelCalls: 12, ToolCalls: 12, Delegations: 3, TimeoutMilliseconds: 45000}
	registry, err := skill.Load(limit)
	if err != nil {
		t.Fatal(err)
	}
	cat := &stubCatalogRetriever{res: catalog.DetailedSearchResult{
		Disambiguation: catalogentity.DisambiguationResult{Status: catalogentity.DisambiguationNone},
	}}
	retriever := NewParallelRetriever(cat, &stubKnowledgeRetriever{err: context.DeadlineExceeded}, nil, nil, ParallelRetrievalConfig{})
	answerer := &stubAnswerer{reply: "站内暂未找到该游戏的匹配条目。"}

	asst, err := NewUnifiedAssistant(
		&stubTriage{decision: entity.TriageDecision{
			SchemaVersion:   2,
			Tier:            entity.TierCatalogFact,
			Intent:          "catalog_price",
			SkillID:         "generic_qa",
			SkillVersion:    "1.0.0",
			ResponseMode:    "qa",
			ResolvedQuery:   "青璃方舟评测样本K73多少钱",
			TargetGameQuery: "青璃方舟评测样本K73",
		}},
		retriever,
		cat,
		answerer,
		registry,
		&stubProfileStore{},
		UnifiedConfig{Limit: limit},
	)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := asst.Generate(context.Background(), legacy.AssistantInput{SessionKey: "sess-2", Message: "青璃方舟多少钱"}); err != nil {
		t.Fatalf("expected graceful not-found answer, got error: %v", err)
	}
	if len(answerer.lastReq.Notes) == 0 || !strings.Contains(answerer.lastReq.Notes[0], "未找到") {
		t.Fatalf("notes = %+v", answerer.lastReq.Notes)
	}
}
