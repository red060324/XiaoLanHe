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
}
