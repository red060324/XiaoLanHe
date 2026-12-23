package eino

import (
	"context"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/cloudwego/eino/schema"

	"github.com/red060324/XiaoLanHe/internal/assistant/entity"
	assistant "github.com/red060324/XiaoLanHe/internal/assistant/usecase"
	legacy "github.com/red060324/XiaoLanHe/internal/usecase"
)

func TestTriageNodeDecodesFencedJSONAndRoutesDirectFallback(t *testing.T) {
	allSources := map[entity.QuerySource]bool{
		entity.SourceCatalog:  true,
		entity.SourceLightRAG: true,
		entity.SourceForum:    true,
		entity.SourceWeb:      true,
	}
	allModes := map[entity.LightRAGMode]bool{
		entity.LightRAGMix:    true,
		entity.LightRAGHybrid: true,
	}

	t.Run("accepts valid fenced JSON from LLM without falling back", func(t *testing.T) {
		model := &scriptedModel{responses: []*schema.Message{
			schema.AssistantMessage("```json\n{\"schemaVersion\":2,\"tier\":\"T0_DIRECT\",\"intent\":\"generic_qa\",\"skillId\":\"generic_qa\",\"skillVersion\":\"1.0.0\",\"responseMode\":\"chat\",\"resolvedQuery\":\"Apex Legends 是什么\",\"units\":[]}\n```", nil),
		}}
		budget, _ := assistant.NewBudget(entity.BudgetLimit{ModelCalls: 4, ToolCalls: 8, Delegations: 2, TimeoutMilliseconds: 10_000})
		decision, reason, err := NewTriageNode(model).Triage(context.Background(), "apex legend是什么", "", entity.WorkingState{}, allSources, allModes, true, budget)
		if err != nil || reason != "" || decision.Tier != entity.TierDirect {
			t.Fatalf("decision=%#v reason=%q err=%v", decision, reason, err)
		}
	})

	t.Run("fallback routes test greeting to T0_DIRECT", func(t *testing.T) {
		model := &scriptedModel{responses: []*schema.Message{
			schema.AssistantMessage("not json at all", nil),
		}}
		budget, _ := assistant.NewBudget(entity.BudgetLimit{ModelCalls: 4, ToolCalls: 8, Delegations: 2, TimeoutMilliseconds: 10_000})
		decision, reason, err := NewTriageNode(model).Triage(context.Background(), "test", "", entity.WorkingState{}, allSources, allModes, true, budget)
		if err != nil || reason != "invalid_json" || decision.Tier != entity.TierDirect {
			t.Fatalf("decision=%#v reason=%q err=%v", decision, reason, err)
		}
	})

	t.Run("normalizes Chinese requiredFacets and leftover lightragMode without invalid_contract fallback", func(t *testing.T) {
		model := &scriptedModel{responses: []*schema.Message{
			schema.AssistantMessage(`{
				"schemaVersion": 2,
				"tier": "T2_RESEARCH",
				"intent": "game_guide",
				"skillId": "research_guide",
				"skillVersion": "1.0.0",
				"responseMode": "guide",
				"resolvedQuery": "详细介绍 Apex Legends 的核心玩法与机制",
				"units": [
					{
						"id": "q1",
						"text": "Apex Legends 核心玩法 传奇角色 游戏模式",
						"sources": ["web"],
						"lightragMode": "mix",
						"freshness": "stable",
						"requiredFacets": ["核心玩法", "mechanics", "角色体系"]
					}
				]
			}`, nil),
		}}
		budget, _ := assistant.NewBudget(entity.BudgetLimit{ModelCalls: 4, ToolCalls: 8, Delegations: 2, TimeoutMilliseconds: 10_000})
		decision, reason, err := NewTriageNode(model).Triage(context.Background(), "详细介绍下", "用户: apex是什么？", entity.WorkingState{}, allSources, allModes, true, budget)
		if err != nil || reason != "" || decision.Tier != entity.TierResearch {
			t.Fatalf("decision=%#v reason=%q err=%v", decision, reason, err)
		}
		if len(decision.Units) != 1 || decision.Units[0].Text != "Apex Legends 核心玩法 传奇角色 游戏模式" {
			t.Fatalf("expected rewritten Apex query to be preserved, got %#v", decision.Units)
		}
		if decision.Units[0].LightRAGMode != "" {
			t.Fatalf("expected non-lightrag unit to clear lightragMode, got %q", decision.Units[0].LightRAGMode)
		}
		if len(decision.Units[0].RequiredFacets) != 1 || decision.Units[0].RequiredFacets[0] != "mechanics" {
			t.Fatalf("expected Chinese facets filtered and ASCII token kept, got %#v", decision.Units[0].RequiredFacets)
		}
	})

	t.Run("normalizes off_topic intent to T0_DIRECT with zero units", func(t *testing.T) {
		model := &scriptedModel{responses: []*schema.Message{
			schema.AssistantMessage(`{
				"schemaVersion": 2,
				"tier": "T2_RESEARCH",
				"intent": "off_topic",
				"skillId": "research_guide",
				"skillVersion": "1.0.0",
				"responseMode": "qa",
				"resolvedQuery": "帮我写一个 Python 冒泡排序",
				"units": [
					{"id": "q1", "text": "Python 冒泡排序", "sources": ["web"]}
				]
			}`, nil),
		}}
		budget, _ := assistant.NewBudget(entity.BudgetLimit{ModelCalls: 4, ToolCalls: 8, Delegations: 2, TimeoutMilliseconds: 10_000})
		decision, reason, err := NewTriageNode(model).Triage(context.Background(), "帮我写一个 Python 冒泡排序", "", entity.WorkingState{}, allSources, allModes, true, budget)
		if err != nil || reason != "" {
			t.Fatalf("decision=%#v reason=%q err=%v", decision, reason, err)
		}
		if decision.Tier != entity.TierDirect || decision.Intent != "off_topic" || decision.ResponseMode != "off_topic_refusal" || len(decision.Units) != 0 {
			t.Fatalf("expected off_topic to normalize to T0_DIRECT refusal with 0 units, got %#v", decision)
		}
	})

	t.Run("injects current date and anchors fallbackTriage recency queries safely", func(t *testing.T) {
		fixedNow := func() time.Time { return time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC) }

		// 1. Model input carries 【当前日期】2026-12-23
		okModel := &scriptedModel{responses: []*schema.Message{
			schema.AssistantMessage(`{"schemaVersion":2,"tier":"T2_RESEARCH","intent":"game_guide","skillId":"research_guide","skillVersion":"1.0.0","responseMode":"guide","resolvedQuery":"Apex Legends 2026最新赛季","units":[{"id":"q1","text":"Apex Legends 2026 season patch notes","sources":["web"],"freshness":"recent","requiredFacets":[]}]}`, nil),
		}}
		budget, _ := assistant.NewBudget(entity.BudgetLimit{ModelCalls: 4, ToolCalls: 8, Delegations: 2, TimeoutMilliseconds: 10_000})
		_, reason, err := NewTriageNode(okModel).WithClock(fixedNow).Triage(context.Background(), "apex最新赛季情况", "", entity.WorkingState{}, allSources, allModes, true, budget)
		if err != nil || reason != "" {
			t.Fatalf("reason=%q err=%v", reason, err)
		}
		if len(okModel.inputs) != 1 || !strings.Contains(okModel.inputs[0][1].Content, "【当前日期】\n2026-12-23") {
			t.Fatalf("expected current date injected into triage input, got %q", okModel.inputs[0][1].Content)
		}

		// 2. Fallback recency keywords (最新 / 赛季 / 当前版本), no duplicate year, <=100 rune cap, and stable non-pollution
		cases := []struct {
			name          string
			query         string
			wantFreshness string
			wantSuffix    string
			forbidYear    bool
		}{
			{"latest season cn", "apex最新赛季情况", "recent", " 2026", false},
			{"current season cn", "apex当前赛季情况", "recent", " 2026", false},
			{"already has 2026", "apex 2026 最新补丁", "recent", "apex 2026 最新补丁", false},
			{"already has 2025", "apex 2025 赛季更新", "recent", "apex 2025 赛季更新", false},
			{"long recent query capped to 100 runes", "apex最新赛季 " + strings.Repeat("平衡调整", 30), "recent", " 2026", false},
			{"stable classic guide", "艾尔登法环 怎么玩", "stable", "", true},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				errModel := &scriptedModel{} // triggers fallbackTriage via model_error
				b, _ := assistant.NewBudget(entity.BudgetLimit{ModelCalls: 4, ToolCalls: 8, Delegations: 2, TimeoutMilliseconds: 10_000})
				dec, rsn, err := NewTriageNode(errModel).WithClock(fixedNow).Triage(context.Background(), tc.query, "", entity.WorkingState{}, allSources, allModes, true, b)
				if err != nil || rsn != "model_error" || len(dec.Units) != 1 {
					t.Fatalf("dec=%#v rsn=%q err=%v", dec, rsn, err)
				}
				u := dec.Units[0]
				if u.Freshness != tc.wantFreshness {
					t.Fatalf("freshness=%q, want %q", u.Freshness, tc.wantFreshness)
				}
				if utf8.RuneCountInString(u.Text) > 100 {
					t.Fatalf("unit.Text exceeded 100 runes: %d (%q)", utf8.RuneCountInString(u.Text), u.Text)
				}
				if tc.wantSuffix != "" && !strings.HasSuffix(u.Text, tc.wantSuffix) {
					t.Fatalf("unit.Text=%q, want suffix %q", u.Text, tc.wantSuffix)
				}
				if strings.Count(u.Text, "2026") > 1 {
					t.Fatalf("duplicate year appended: %q", u.Text)
				}
				if tc.forbidYear && strings.Contains(u.Text, "2026") {
					t.Fatalf("stable query should not append year: %q", u.Text)
				}
			})
		}
	})
}

type captureOptionsSearchClient struct {
	gotOpts legacy.WebSearchOptions
	res     legacy.WebSearchResult
}

func (c *captureOptionsSearchClient) Search(_ context.Context, _ string) (legacy.WebSearchResult, error) {
	return c.res, nil
}

func (c *captureOptionsSearchClient) SearchWithOptions(_ context.Context, _ string, opts legacy.WebSearchOptions) (legacy.WebSearchResult, error) {
	c.gotOpts = opts
	return c.res, nil
}

func TestWebAdapterSearchWebWithOptionsPreservesPublishedAtAndScore(t *testing.T) {
	client := &captureOptionsSearchClient{
		res: legacy.WebSearchResult{
			Enabled:  true,
			Provider: "tavily",
			Items: []legacy.WebSearchItem{
				{Title: "Fresh Patch", URL: "https://example.com/a", Snippet: "s1", PublishedAt: "2026-11-20", Score: 0.91},
				{Title: "Default Score", URL: "https://example.com/b", Snippet: "s2", PublishedAt: "", Score: 0},
			},
		},
	}
	adapter := NewWebAdapter(legacy.NewWebSearch(client))
	items, err := adapter.SearchWebWithOptions(context.Background(), "Apex Legends 2026", "recent")
	if err != nil {
		t.Fatalf("SearchWebWithOptions err=%v", err)
	}
	if client.gotOpts.Freshness != "recent" || client.gotOpts.Limit != 0 {
		t.Fatalf("expected Freshness=recent Limit=0 passed through unconditionally, got %+v", client.gotOpts)
	}
	if len(items) != 2 {
		t.Fatalf("len(items)=%d, want 2", len(items))
	}
	if items[0].PublishedAt != "2026-11-20" || items[0].Score != 0.91 {
		t.Fatalf("item0=%+v", items[0])
	}
	if items[1].Score != 0.5 {
		t.Fatalf("expected default score 0.5 when unset, got %+v", items[1])
	}
}
