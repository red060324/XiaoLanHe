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

type stubLivePriceSearcher struct {
	quote LiveGamePriceQuote
	found bool
}

func (s stubLivePriceSearcher) LookupMultiRegion(_ context.Context, _, _ string) (LiveGamePriceQuote, bool, error) {
	return s.quote, s.found, nil
}

type stubWebRetriever struct {
	items []legacy.Evidence
}

func (s stubWebRetriever) SearchWeb(_ context.Context, _ string) ([]legacy.Evidence, error) {
	return s.items, nil
}

type stubWorkingStateStore struct {
	state entity.WorkingState
	saves int
}

func (s *stubWorkingStateStore) LoadWorkingState(_ context.Context, _ string) (entity.WorkingState, error) {
	return s.state, nil
}

func (s *stubWorkingStateStore) SaveWorkingState(_ context.Context, _ string, st entity.WorkingState) error {
	s.state = st
	s.saves++
	return nil
}

func TestUnifiedAssistantMultiRegionLivePriceWebFallbackAnd1TurnDisambiguation(t *testing.T) {
	limit := entity.BudgetLimit{ModelCalls: 12, ToolCalls: 12, Delegations: 3, TimeoutMilliseconds: 45000}
	registry, err := skill.Load(limit)
	if err != nil {
		t.Fatal(err)
	}
	catMiss := &stubCatalogRetriever{res: catalog.DetailedSearchResult{
		Disambiguation: catalogentity.DisambiguationResult{Status: catalogentity.DisambiguationNone},
	}}

	t.Run("returns Steam multi-region live price when local catalog misses", func(t *testing.T) {
		retriever := NewParallelRetriever(catMiss, nil, nil, nil, ParallelRetrievalConfig{})
		answerer := &stubAnswerer{reply: "多区价格如下 [1]"}
		asst, err := NewUnifiedAssistant(
			&stubTriage{decision: entity.TriageDecision{
				SchemaVersion: 2, Tier: entity.TierCatalogFact, Intent: "catalog_price",
				SkillID: "generic_qa", SkillVersion: "1.0.0", ResponseMode: "qa",
				ResolvedQuery: "黑神话悟空各区多少钱", TargetGameQuery: "黑神话：悟空",
			}},
			retriever, catMiss, answerer, registry, &stubProfileStore{}, UnifiedConfig{Limit: limit, WebEnabled: true},
		)
		if err != nil {
			t.Fatal(err)
		}
		asst.WithLivePriceSearcher(stubLivePriceSearcher{
			found: true,
			quote: LiveGamePriceQuote{
				Platform:  "steam",
				AppID:     2358720,
				Title:     "黑神话：悟空",
				StoreURL:  "https://store.steampowered.com/app/2358720/",
				Formatted: "国区 ¥ 268.00 | 港区 HK$ 298.00 | 台区 NT$ 1,280 | 美区 $59.99 | 日区 ¥ 7,590",
			},
		})
		if _, err := asst.Generate(context.Background(), legacy.AssistantInput{SessionKey: "s-price", Message: "黑神话各区多少钱"}); err != nil {
			t.Fatal(err)
		}
		if len(answerer.lastReq.Evidence) != 1 || !strings.Contains(answerer.lastReq.Evidence[0].Content, "HK$ 298.00") {
			t.Fatalf("expected Steam multi-region evidence, got %#v", answerer.lastReq.Evidence)
		}
	})

	t.Run("falls back to web_search for non-Steam exclusives and auto-clears stale PendingDisambiguation on non-T1 turns", func(t *testing.T) {
		webStub := stubWebRetriever{items: []legacy.Evidence{
			{Source: "web", Title: "王国之泪日服港服价格", Content: "港区 499 港币，日区 7900 日元", URL: "https://store-jp.nintendo.com/zelda"},
		}}
		retriever := NewParallelRetriever(catMiss, nil, nil, webStub, ParallelRetrievalConfig{WebEnabled: true})
		answerer := &stubAnswerer{reply: "港区 499 港币 [1]"}
		asst, err := NewUnifiedAssistant(
			&stubTriage{decision: entity.TriageDecision{
				SchemaVersion: 2, Tier: entity.TierCatalogFact, Intent: "catalog_price",
				SkillID: "generic_qa", SkillVersion: "1.0.0", ResponseMode: "qa",
				ResolvedQuery: "塞尔达传说王国之泪各区多少钱", TargetGameQuery: "塞尔达传说：王国之泪",
			}},
			retriever, catMiss, answerer, registry, &stubProfileStore{}, UnifiedConfig{Limit: limit, WebEnabled: true},
		)
		if err != nil {
			t.Fatal(err)
		}
		asst.WithLivePriceSearcher(stubLivePriceSearcher{found: false})
		if _, err := asst.Generate(context.Background(), legacy.AssistantInput{SessionKey: "s-switch", Message: "王国之泪多少钱"}); err != nil {
			t.Fatal(err)
		}
		if len(answerer.lastReq.Evidence) != 1 || !strings.Contains(answerer.lastReq.Evidence[0].Content, "499 港币") {
			t.Fatalf("expected web fallback price evidence, got %#v", answerer.lastReq.Evidence)
		}

		// Verify PendingDisambiguation is cleared immediately on a non-T1 turn.
		ws := &stubWorkingStateStore{state: entity.WorkingState{
			PendingDisambiguation: &entity.PendingDisambiguation{OriginalQuery: "环", Candidates: []entity.DisambiguationCandidate{{Slug: "elden-ring", Name: "艾尔登法环"}}},
		}}
		directAsst, _ := NewUnifiedAssistant(
			&stubTriage{decision: entity.TriageDecision{
				SchemaVersion: 2, Tier: entity.TierDirect, Intent: "greeting",
				SkillID: "generic_qa", SkillVersion: "1.0.0", ResponseMode: "chat",
				ResolvedQuery: "你好",
			}},
			retriever, catMiss, answerer, registry, &stubProfileStore{}, UnifiedConfig{Limit: limit},
		)
		directAsst.WithWorkingState(ws)
		if _, err := directAsst.Generate(context.Background(), legacy.AssistantInput{SessionKey: "s-clear", Message: "你好"}); err != nil {
			t.Fatal(err)
		}
		if ws.state.PendingDisambiguation != nil || ws.saves == 0 {
			t.Fatalf("expected PendingDisambiguation cleared on non-T1 turn, got %+v (saves=%d)", ws.state, ws.saves)
		}
	})
}
