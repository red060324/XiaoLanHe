package eino

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"

	"github.com/red060324/XiaoLanHe/internal/assistant/entity"
	assistant "github.com/red060324/XiaoLanHe/internal/assistant/usecase"
	legacy "github.com/red060324/XiaoLanHe/internal/usecase"
)

type reactScriptedModel struct {
	mu           sync.Mutex
	responses    []*schema.Message
	withToolsErr error
	turn         int
	seenToolInfo []*schema.ToolInfo
}

func (m *reactScriptedModel) Generate(_ context.Context, _ []*schema.Message, _ ...model.Option) (*schema.Message, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.turn >= len(m.responses) {
		return schema.AssistantMessage("研究完成", nil), nil
	}
	resp := m.responses[m.turn]
	m.turn++
	return resp, nil
}

func (m *reactScriptedModel) Stream(_ context.Context, _ []*schema.Message, _ ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	return nil, errors.New("stream not implemented")
}

func (m *reactScriptedModel) WithTools(tools []*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.withToolsErr != nil {
		return nil, m.withToolsErr
	}
	m.seenToolInfo = tools
	return m, nil
}

type reactStubWebSearcher struct {
	mu      sync.Mutex
	queries []string
	results map[string][]assistant.DeepWebSearchItem
}

func (s *reactStubWebSearcher) SearchWebDetailed(_ context.Context, query string, _ int) ([]assistant.DeepWebSearchItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.queries = append(s.queries, query)
	if items, ok := s.results[query]; ok {
		return items, nil
	}
	return nil, nil
}

type reactStubFetcher struct {
	calls atomic.Int32
	pages map[string]assistant.WebPageDocument
}

func (f *reactStubFetcher) FetchPage(_ context.Context, targetURL string) (assistant.WebPageDocument, error) {
	f.calls.Add(1)
	if doc, ok := f.pages[targetURL]; ok {
		return doc, nil
	}
	return assistant.WebPageDocument{}, errors.New("404 not found")
}

type reactStubFallback struct {
	called atomic.Int32
	result assistant.DeepSearchOutcome
}

func (f *reactStubFallback) BudgetLimit() entity.BudgetLimit {
	return entity.BudgetLimit{ModelCalls: 8, ToolCalls: 12, TimeoutMilliseconds: 30000}
}

func (f *reactStubFallback) Execute(
	_ context.Context,
	_, _ string,
	_ entity.EffectiveConstraints,
	_ int64,
	_ *assistant.Budget,
	_ *assistant.EvidenceStore,
	_ func(legacy.ProgressEvent),
) (assistant.DeepSearchOutcome, error) {
	f.called.Add(1)
	return f.result, nil
}

func mustReactBudget(t *testing.T, limit entity.BudgetLimit) *assistant.Budget {
	t.Helper()
	b, err := assistant.NewBudget(limit)
	if err != nil {
		t.Fatalf("NewBudget err=%v", err)
	}
	return b
}

func TestReActDeepSearchAgent(t *testing.T) {
	t.Run("multi-turn parallel web_search then web_fetch upgrades evidence and stops naturally", func(t *testing.T) {
		chatModel := &reactScriptedModel{
			responses: []*schema.Message{
				{
					Role: schema.Assistant,
					ToolCalls: []schema.ToolCall{
						{ID: "c1", Function: schema.FunctionCall{Name: "web_search", Arguments: `{"query":"Apex 核心玩法","limit":3}`}},
						{ID: "c2", Function: schema.FunctionCall{Name: "web_search", Arguments: `{"query":"PUBG 核心玩法","limit":3}`}},
					},
				},
				{
					Role: schema.Assistant,
					ToolCalls: []schema.ToolCall{
						{ID: "c3", Function: schema.FunctionCall{Name: "web_fetch", Arguments: `{"url":"https://help.ea.com/apex","focus_question":"Apex 核心玩法与模式"}`}},
					},
				},
				schema.AssistantMessage("已收集充分证据", nil),
			},
		}
		searcher := &reactStubWebSearcher{
			results: map[string][]assistant.DeepWebSearchItem{
				"Apex 核心玩法": {{Title: "Apex 官方指南", URL: "https://help.ea.com/apex", Excerpt: "短摘要", SiteName: "help.ea.com"}},
				"PUBG 核心玩法": {{Title: "PUBG 玩法介绍", URL: "https://pubg.com/guide", Excerpt: "传统战术大逃杀", SiteName: "pubg.com"}},
			},
		}
		fetcher := &reactStubFetcher{
			pages: map[string]assistant.WebPageDocument{
				"https://help.ea.com/apex": {
					URL:      "https://help.ea.com/apex",
					Title:    "Apex 官方指南",
					Markdown: "完整正文：包含大逃杀、Mixtape 混战（团队死斗、控制、枪战）与英雄技能机制。",
					Provider: "naive",
				},
			},
		}

		agent := NewReActDeepSearchAgent(chatModel, nil, nil, searcher, fetcher, nil, assistant.DeepSearchConfig{
			WebEnabled:     true,
			OverallTimeout: 5 * time.Second,
			SearchTimeout:  2 * time.Second,
		})
		budget := mustReactBudget(t, agent.BudgetLimit())
		store := assistant.NewEvidenceStore()
		var progressEvents []legacy.ProgressEvent

		outcome, err := agent.Execute(context.Background(), "apex和pubg比较", "", entity.EffectiveConstraints{}, 1, budget, store, func(ev legacy.ProgressEvent) {
			progressEvents = append(progressEvents, ev)
		})
		if err != nil {
			t.Fatalf("Execute err=%v", err)
		}
		if len(outcome.Evidence) != 2 {
			t.Fatalf("len(evidence)=%d, want 2: %#v", len(outcome.Evidence), outcome.Evidence)
		}
		if fetcher.calls.Load() != 1 {
			t.Fatalf("fetch calls=%d, want 1", fetcher.calls.Load())
		}
		upgraded := false
		for _, ev := range outcome.Evidence {
			if ev.URL == "https://help.ea.com/apex" && strings.Contains(ev.Content, "Mixtape") {
				upgraded = true
			}
		}
		if !upgraded {
			t.Fatalf("expected web_fetch to upgrade Apex evidence content: %#v", outcome.Evidence)
		}
		if len(progressEvents) == 0 {
			t.Fatal("expected live progress events to be emitted")
		}
	})

	t.Run("web_fetch rejects URLs not returned by web_search whitelist", func(t *testing.T) {
		chatModel := &reactScriptedModel{
			responses: []*schema.Message{
				{
					Role: schema.Assistant,
					ToolCalls: []schema.ToolCall{
						{ID: "c1", Function: schema.FunctionCall{Name: "web_fetch", Arguments: `{"url":"https://evil.example/secret","focus_question":"test"}`}},
					},
				},
				schema.AssistantMessage("结束", nil),
			},
		}
		searcher := &reactStubWebSearcher{results: map[string][]assistant.DeepWebSearchItem{}}
		fetcher := &reactStubFetcher{pages: map[string]assistant.WebPageDocument{}}

		agent := NewReActDeepSearchAgent(chatModel, nil, nil, searcher, fetcher, nil, assistant.DeepSearchConfig{
			WebEnabled:     true,
			OverallTimeout: 5 * time.Second,
		})
		_, err := agent.Execute(context.Background(), "test", "", entity.EffectiveConstraints{}, 1, mustReactBudget(t, agent.BudgetLimit()), assistant.NewEvidenceStore(), nil)
		if err != nil {
			t.Fatalf("Execute err=%v", err)
		}
		if fetcher.calls.Load() != 0 {
			t.Fatalf("fetcher must not be called for non-whitelisted URL; got %d calls", fetcher.calls.Load())
		}
	})

	t.Run("diminishing returns stops early on two zero-gain turns", func(t *testing.T) {
		chatModel := &reactScriptedModel{
			responses: []*schema.Message{
				{Role: schema.Assistant, ToolCalls: []schema.ToolCall{{ID: "c1", Function: schema.FunctionCall{Name: "web_search", Arguments: `{"query":"q1"}`}}}},
				{Role: schema.Assistant, ToolCalls: []schema.ToolCall{{ID: "c2", Function: schema.FunctionCall{Name: "web_search", Arguments: `{"query":"q1"}`}}}},
				{Role: schema.Assistant, ToolCalls: []schema.ToolCall{{ID: "c3", Function: schema.FunctionCall{Name: "web_search", Arguments: `{"query":"q1"}`}}}},
				{Role: schema.Assistant, ToolCalls: []schema.ToolCall{{ID: "c4", Function: schema.FunctionCall{Name: "web_search", Arguments: `{"query":"q1"}`}}}},
			},
		}
		searcher := &reactStubWebSearcher{
			results: map[string][]assistant.DeepWebSearchItem{
				"q1": {{Title: "Same Page", URL: "https://example.com/same", Excerpt: "same snippet"}},
			},
		}
		agent := NewReActDeepSearchAgent(chatModel, nil, nil, searcher, nil, nil, assistant.DeepSearchConfig{
			WebEnabled:     true,
			OverallTimeout: 5 * time.Second,
		}).WithMaxIterations(6)

		outcome, err := agent.Execute(context.Background(), "test", "", entity.EffectiveConstraints{}, 1, mustReactBudget(t, agent.BudgetLimit()), assistant.NewEvidenceStore(), nil)
		if err != nil {
			t.Fatalf("Execute err=%v", err)
		}
		if len(outcome.Evidence) != 1 {
			t.Fatalf("len(evidence)=%d, want 1", len(outcome.Evidence))
		}
		if chatModel.turn != 3 {
			t.Fatalf("expected early exit after 1 productive + 2 zero-gain turns (turn=3), got turn=%d", chatModel.turn)
		}
	})

	t.Run("tool budget cap stops cleanly and preserves collected evidence", func(t *testing.T) {
		chatModel := &reactScriptedModel{
			responses: []*schema.Message{
				{
					Role: schema.Assistant,
					ToolCalls: []schema.ToolCall{
						{ID: "c1", Function: schema.FunctionCall{Name: "web_search", Arguments: `{"query":"q1"}`}},
						{ID: "c2", Function: schema.FunctionCall{Name: "web_search", Arguments: `{"query":"q2"}`}},
						{ID: "c3", Function: schema.FunctionCall{Name: "web_search", Arguments: `{"query":"q3"}`}},
					},
				},
			},
		}
		searcher := &reactStubWebSearcher{
			results: map[string][]assistant.DeepWebSearchItem{
				"q1": {{Title: "R1", URL: "https://example.com/1", Excerpt: "s1"}},
				"q2": {{Title: "R2", URL: "https://example.com/2", Excerpt: "s2"}},
				"q3": {{Title: "R3", URL: "https://example.com/3", Excerpt: "s3"}},
			},
		}
		agent := NewReActDeepSearchAgent(chatModel, nil, nil, searcher, nil, nil, assistant.DeepSearchConfig{
			WebEnabled:     true,
			MaxToolCalls:   2,
			OverallTimeout: 5 * time.Second,
		})
		budget := mustReactBudget(t, agent.BudgetLimit())
		outcome, err := agent.Execute(context.Background(), "test", "", entity.EffectiveConstraints{}, 1, budget, assistant.NewEvidenceStore(), nil)
		if err != nil {
			t.Fatalf("Execute err=%v", err)
		}
		if len(outcome.Evidence) != 2 {
			t.Fatalf("len(evidence)=%d, want 2", len(outcome.Evidence))
		}
		if budget.Remaining().ModelCalls < 1 {
			t.Fatalf("expected >=1 model call preserved for synthesis, got %d", budget.Remaining().ModelCalls)
		}
	})

	t.Run("WithTools failure falls back to deterministic DeepSearchRunner", func(t *testing.T) {
		chatModel := &reactScriptedModel{withToolsErr: errors.New("tools unsupported")}
		fb := &reactStubFallback{
			result: assistant.DeepSearchOutcome{
				Evidence: []entity.Evidence{{ID: "fb1", Source: "web", Title: "Fallback Hit", Content: "ok", URL: "https://example.com/fb"}},
			},
		}
		agent := NewReActDeepSearchAgent(chatModel, nil, nil, &reactStubWebSearcher{}, nil, fb, assistant.DeepSearchConfig{
			WebEnabled:     true,
			OverallTimeout: 5 * time.Second,
		})
		outcome, err := agent.Execute(context.Background(), "test", "", entity.EffectiveConstraints{}, 1, mustReactBudget(t, agent.BudgetLimit()), assistant.NewEvidenceStore(), nil)
		if err != nil {
			t.Fatalf("Execute err=%v", err)
		}
		if fb.called.Load() != 1 || len(outcome.Evidence) != 1 {
			t.Fatalf("expected fallback to be called once; called=%d evidence=%#v", fb.called.Load(), outcome.Evidence)
		}
	})

	t.Run("binds all active tool schemas to model and enriches catalog_lookup with live multi-region price", func(t *testing.T) {
		chatModel := &reactScriptedModel{
			responses: []*schema.Message{
				{
					Role: schema.Assistant,
					ToolCalls: []schema.ToolCall{
						{ID: "c1", Function: schema.FunctionCall{Name: "catalog_lookup", Arguments: `{"query":"黑神话：悟空"}`}},
					},
				},
				schema.AssistantMessage("已查明各区价格", nil),
			},
		}
		liveStub := reactStubLivePrice{
			quote: assistant.LiveGamePriceQuote{
				Platform:  "steam",
				AppID:     2358720,
				Title:     "黑神话：悟空",
				StoreURL:  "https://store.steampowered.com/app/2358720/",
				Formatted: "国区 ¥ 268.00 | 港区 HK$ 298.00 | 美区 $59.99",
			},
			found: true,
		}
		agent := NewReActDeepSearchAgent(chatModel, nil, nil, &reactStubWebSearcher{}, &reactStubFetcher{}, nil, assistant.DeepSearchConfig{
			WebEnabled:     true,
			OverallTimeout: 5 * time.Second,
		}).WithLivePriceSearcher(liveStub)

		outcome, err := agent.Execute(context.Background(), "黑神话各区多少钱", "", entity.EffectiveConstraints{}, 1, mustReactBudget(t, agent.BudgetLimit()), assistant.NewEvidenceStore(), nil)
		if err != nil {
			t.Fatalf("Execute err=%v", err)
		}
		if len(chatModel.seenToolInfo) != 3 {
			t.Fatalf("expected web_search + web_fetch + catalog_lookup tool infos bound to model, got %d", len(chatModel.seenToolInfo))
		}
		if len(outcome.Evidence) != 1 || !strings.Contains(outcome.Evidence[0].Content, "HK$ 298.00") {
			t.Fatalf("expected multi-region Steam quote in evidence, got %#v", outcome.Evidence)
		}
	})
}

type reactStubLivePrice struct {
	quote assistant.LiveGamePriceQuote
	found bool
}

func (s reactStubLivePrice) LookupMultiRegion(_ context.Context, _, _ string) (assistant.LiveGamePriceQuote, bool, error) {
	return s.quote, s.found, nil
}
