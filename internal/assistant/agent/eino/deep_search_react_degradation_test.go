package eino

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"

	"github.com/red060324/XiaoLanHe/internal/assistant/entity"
	assistant "github.com/red060324/XiaoLanHe/internal/assistant/usecase"
	catalogentity "github.com/red060324/XiaoLanHe/internal/catalog/entity"
	catalog "github.com/red060324/XiaoLanHe/internal/catalog/usecase"
	legacy "github.com/red060324/XiaoLanHe/internal/usecase"
)

type failingTurnModel struct {
	responses []*schema.Message
	errs      []error
	turn      int
}

func (m *failingTurnModel) Generate(_ context.Context, _ []*schema.Message, _ ...model.Option) (*schema.Message, error) {
	i := m.turn
	m.turn++
	if i < len(m.errs) && m.errs[i] != nil {
		return nil, m.errs[i]
	}
	if i < len(m.responses) {
		return m.responses[i], nil
	}
	return schema.AssistantMessage("done", nil), nil
}
func (m *failingTurnModel) Stream(_ context.Context, _ []*schema.Message, _ ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	return nil, errors.New("unused")
}
func (m *failingTurnModel) WithTools(_ []*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	return m, nil
}

type reactFailingWebSearcher struct {
	err error
}

func (s *reactFailingWebSearcher) SearchWebDetailed(_ context.Context, _ string, _ int) ([]assistant.DeepWebSearchItem, error) {
	return nil, s.err
}

type reactStubKnowledge struct{ err error }

func (s *reactStubKnowledge) SearchEvidence(_ context.Context, _, _, _, _ string, _ int) ([]legacy.Evidence, error) {
	return nil, s.err
}

type reactStubForum struct{ items []legacy.Evidence }

func (s *reactStubForum) SearchForum(_ context.Context, _ string, _ int) ([]legacy.Evidence, error) {
	return s.items, nil
}

type reactStubCatalog struct{}

func (s *reactStubCatalog) Search(_ context.Context, _ string, _, _ string, _ int, _ int64) ([]catalogentity.Game, error) {
	return nil, nil
}
func (s *reactStubCatalog) SearchDetailed(_ context.Context, _ catalog.DetailedSearchInput) (catalog.DetailedSearchResult, error) {
	return catalog.DetailedSearchResult{}, nil
}
func (s *reactStubCatalog) Get(_ context.Context, _, _, _ string, _ int64) (catalogentity.Game, error) {
	return catalogentity.Game{}, catalog.ErrNotFound
}

func TestReActDeepSearchDegradationMatrix(t *testing.T) {
	cfg := assistant.DeepSearchConfig{
		OverallTimeout:   15 * time.Second,
		SearchTimeout:    2 * time.Second,
		SearchMaxResults: 5,
		MaxFetchedPages:  3,
		MaxModelCalls:    8,
		MaxToolCalls:     8,
		PassthroughChars: 4000,
		WebEnabled:       true,
	}

	t.Run("non-degraded: zero-tool off-topic refusal is not marked degraded", func(t *testing.T) {
		chatModel := &reactScriptedModel{
			responses: []*schema.Message{schema.AssistantMessage("我只专注游戏领域问题，无法回答烹饪食谱。", nil)},
		}
		agent := NewReActDeepSearchAgent(chatModel, nil, nil, &reactStubWebSearcher{}, nil, nil, cfg)
		budget := mustReactBudget(t, agent.BudgetLimit())
		out, err := agent.Execute(context.Background(), "西红柿炒蛋怎么做", "", entity.EffectiveConstraints{}, 0, budget, assistant.NewEvidenceStore(), nil)
		if err != nil {
			t.Fatal(err)
		}
		if out.Degraded || len(out.DegradeReasons) != 0 {
			t.Fatalf("expected non-degraded off-topic refusal, got degraded=%v reasons=%v", out.Degraded, out.DegradeReasons)
		}
	})

	t.Run("non-degraded: normal tool retrieval with evidence stops cleanly", func(t *testing.T) {
		chatModel := &reactScriptedModel{
			responses: []*schema.Message{
				{
					Role:      schema.Assistant,
					ToolCalls: []schema.ToolCall{{ID: "c1", Function: schema.FunctionCall{Name: "web_search", Arguments: `{"query":"黑神话 攻略","limit":2}`}}},
				},
				schema.AssistantMessage("收集完成", nil),
			},
		}
		web := &reactStubWebSearcher{results: map[string][]assistant.DeepWebSearchItem{
			"黑神话 攻略": {{Title: "攻略", URL: "https://example.com/guide", Excerpt: "核心机制"}},
		}}
		agent := NewReActDeepSearchAgent(chatModel, nil, nil, web, nil, nil, cfg)
		budget := mustReactBudget(t, agent.BudgetLimit())
		out, err := agent.Execute(context.Background(), "黑神话攻略", "", entity.EffectiveConstraints{}, 0, budget, assistant.NewEvidenceStore(), nil)
		if err != nil {
			t.Fatal(err)
		}
		if out.Degraded || len(out.DegradeReasons) != 0 || len(out.Evidence) == 0 {
			t.Fatalf("expected clean outcome, got degraded=%v reasons=%v ev=%d", out.Degraded, out.DegradeReasons, len(out.Evidence))
		}
	})

	t.Run("degraded: kb_search LightRAG error with forum hit records deep_search_partial", func(t *testing.T) {
		retriever := assistant.NewParallelRetriever(
			&reactStubCatalog{},
			&reactStubKnowledge{err: errors.New("lightrag timeout")},
			&reactStubForum{items: []legacy.Evidence{{Source: "forum", Title: "玩家讨论", Content: "实用攻略"}}},
			nil,
			assistant.ParallelRetrievalConfig{},
		)
		chatModel := &reactScriptedModel{
			responses: []*schema.Message{
				{
					Role:      schema.Assistant,
					ToolCalls: []schema.ToolCall{{ID: "c1", Function: schema.FunctionCall{Name: "kb_search", Arguments: `{"query":"空洞骑士"}`}}},
				},
				schema.AssistantMessage("完成", nil),
			},
		}
		agent := NewReActDeepSearchAgent(chatModel, nil, retriever, &reactStubWebSearcher{}, nil, nil, cfg)
		budget := mustReactBudget(t, agent.BudgetLimit())
		out, err := agent.Execute(context.Background(), "空洞骑士攻略", "", entity.EffectiveConstraints{}, 0, budget, assistant.NewEvidenceStore(), nil)
		if err != nil {
			t.Fatal(err)
		}
		if !out.Degraded || !slices.Equal(out.DegradeReasons, []string{legacy.DegradeReasonDeepSearchPartial}) {
			t.Fatalf("expected deep_search_partial, got degraded=%v reasons=%v", out.Degraded, out.DegradeReasons)
		}
	})

	t.Run("degraded: tool called with zero evidence records deep_search_all_failed", func(t *testing.T) {
		chatModel := &reactScriptedModel{
			responses: []*schema.Message{
				{
					Role:      schema.Assistant,
					ToolCalls: []schema.ToolCall{{ID: "c1", Function: schema.FunctionCall{Name: "web_search", Arguments: `{"query":"无结果游戏"}`}}},
				},
				schema.AssistantMessage("结束", nil),
			},
		}
		agent := NewReActDeepSearchAgent(chatModel, nil, nil, &reactFailingWebSearcher{err: errors.New("timeout")}, nil, nil, cfg)
		budget := mustReactBudget(t, agent.BudgetLimit())
		out, err := agent.Execute(context.Background(), "无结果游戏", "", entity.EffectiveConstraints{}, 0, budget, assistant.NewEvidenceStore(), nil)
		if err != nil {
			t.Fatal(err)
		}
		if !out.Degraded || !slices.Equal(out.DegradeReasons, []string{legacy.DegradeReasonDeepSearchAllFailed}) {
			t.Fatalf("expected deep_search_all_failed, got degraded=%v reasons=%v", out.Degraded, out.DegradeReasons)
		}
	})

	t.Run("degraded: mid-run model_error with evidence records deep_search_interrupted", func(t *testing.T) {
		chatModel := &failingTurnModel{
			responses: []*schema.Message{
				{
					Role:      schema.Assistant,
					ToolCalls: []schema.ToolCall{{ID: "c1", Function: schema.FunctionCall{Name: "web_search", Arguments: `{"query":"怪猎荒野"}`}}},
				},
			},
			errs: []error{nil, errors.New("provider 502")},
		}
		web := &reactStubWebSearcher{results: map[string][]assistant.DeepWebSearchItem{
			"怪猎荒野": {{Title: "评测", URL: "https://example.com/mh", Excerpt: "画面与优化"}},
		}}
		agent := NewReActDeepSearchAgent(chatModel, nil, nil, web, nil, nil, cfg)
		budget := mustReactBudget(t, agent.BudgetLimit())
		out, err := agent.Execute(context.Background(), "怪猎荒野怎么样", "", entity.EffectiveConstraints{}, 0, budget, assistant.NewEvidenceStore(), nil)
		if err != nil {
			t.Fatal(err)
		}
		if !out.Degraded || !slices.Equal(out.DegradeReasons, []string{legacy.DegradeReasonDeepSearchInterrupted}) {
			t.Fatalf("expected deep_search_interrupted, got degraded=%v reasons=%v", out.Degraded, out.DegradeReasons)
		}
	})

	t.Run("degraded: nil model and WithTools fallback merge deep_search_fallback with downstream reasons", func(t *testing.T) {
		fb := &reactStubFallback{result: assistant.DeepSearchOutcome{
			Evidence:       []entity.Evidence{{ID: "fb1", Source: "web", Title: "fallback", Content: "ok"}},
			Degraded:       true,
			DegradeReasons: []string{legacy.DegradeReasonDeepSearchPartial},
		}}
		want := []string{legacy.DegradeReasonDeepSearchFallback, legacy.DegradeReasonDeepSearchPartial}

		nilModelAgent := NewReActDeepSearchAgent(nil, nil, nil, nil, nil, fb, cfg)
		out1, err := nilModelAgent.Execute(context.Background(), "test", "", entity.EffectiveConstraints{}, 0, mustReactBudget(t, cfg.BudgetLimit()), assistant.NewEvidenceStore(), nil)
		if err != nil {
			t.Fatal(err)
		}
		if !out1.Degraded || !slices.Equal(out1.DegradeReasons, want) {
			t.Fatalf("nil model fallback got degraded=%v reasons=%v want=%v", out1.Degraded, out1.DegradeReasons, want)
		}

		noToolsAgent := NewReActDeepSearchAgent(&reactScriptedModel{withToolsErr: errors.New("unsupported")}, nil, nil, nil, nil, fb, cfg)
		out2, err := noToolsAgent.Execute(context.Background(), "test", "", entity.EffectiveConstraints{}, 0, mustReactBudget(t, cfg.BudgetLimit()), assistant.NewEvidenceStore(), nil)
		if err != nil {
			t.Fatal(err)
		}
		if !out2.Degraded || !slices.Equal(out2.DegradeReasons, want) {
			t.Fatalf("WithTools fallback got degraded=%v reasons=%v want=%v", out2.Degraded, out2.DegradeReasons, want)
		}
	})
}
