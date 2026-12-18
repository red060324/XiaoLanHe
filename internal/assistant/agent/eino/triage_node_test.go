package eino

import (
	"context"
	"testing"

	"github.com/cloudwego/eino/schema"

	"github.com/red060324/XiaoLanHe/internal/assistant/entity"
	assistant "github.com/red060324/XiaoLanHe/internal/assistant/usecase"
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
}
