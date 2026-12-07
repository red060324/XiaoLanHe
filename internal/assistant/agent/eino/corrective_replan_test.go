package eino

import (
	"context"
	"testing"
	"time"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"

	"github.com/red060324/XiaoLanHe/internal/assistant/entity"
	assistant "github.com/red060324/XiaoLanHe/internal/assistant/usecase"
)

type replanFakeModel struct {
	generate func(ctx context.Context, input []*schema.Message) (*schema.Message, error)
}

func (m *replanFakeModel) Generate(ctx context.Context, input []*schema.Message, _ ...model.Option) (*schema.Message, error) {
	return m.generate(ctx, input)
}
func (m *replanFakeModel) Stream(_ context.Context, _ []*schema.Message, _ ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	return nil, nil
}
func (m *replanFakeModel) BindTools(_ []*schema.ToolInfo) error { return nil }

func TestCorrectiveReplanNodeForbidsFailedSourcesAndBoundsUnits(t *testing.T) {
	fake := &replanFakeModel{
		generate: func(_ context.Context, _ []*schema.Message) (*schema.Message, error) {
			return schema.AssistantMessage(`{"units":[
				{"id":"u1","text":"should be dropped","sources":["lightrag"],"lightragMode":"hybrid","requiredFacets":["boss"]},
				{"id":"u2","text":"elden ring dlc","sources":["catalog"],"requiredFacets":["price"]}
			]}`, nil), nil
		},
	}
	node := NewCorrectiveReplanNode(fake)
	budget, err := assistant.NewBudget(entity.BudgetLimit{ModelCalls: 4, ToolCalls: 4, Delegations: 2, TimeoutMilliseconds: int64(time.Minute / time.Millisecond)})
	if err != nil {
		t.Fatalf("new budget: %v", err)
	}
	units, reason, err := node.Replan(
		context.Background(),
		"艾尔登法环 DLC 价格和 Boss 攻略",
		[]string{"price", "boss"},
		map[entity.QuerySource]string{entity.SourceLightRAG: "timeout"},
		map[entity.QuerySource]bool{entity.SourceLightRAG: true, entity.SourceCatalog: true},
		map[entity.LightRAGMode]bool{entity.LightRAGHybrid: true},
		false,
		budget,
	)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if reason != "" {
		t.Fatalf("expected empty fallback reason, got %q", reason)
	}
	if len(units) != 1 || len(units[0].Sources) != 1 || units[0].Sources[0] != entity.SourceCatalog {
		t.Fatalf("expected only healthy catalog unit, got %+v", units)
	}
}

func TestCorrectiveReplanNodeFallsBackOnInvalidJSON(t *testing.T) {
	fake := &replanFakeModel{
		generate: func(_ context.Context, _ []*schema.Message) (*schema.Message, error) {
			return schema.AssistantMessage(`not json`, nil), nil
		},
	}
	node := NewCorrectiveReplanNode(fake)
	budget, _ := assistant.NewBudget(entity.BudgetLimit{ModelCalls: 4, ToolCalls: 4, Delegations: 2, TimeoutMilliseconds: int64(time.Minute / time.Millisecond)})
	units, reason, err := node.Replan(
		context.Background(),
		"双人成行",
		[]string{"联机方式"},
		nil,
		map[entity.QuerySource]bool{entity.SourceLightRAG: true},
		map[entity.LightRAGMode]bool{entity.LightRAGHybrid: true},
		false,
		budget,
	)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if reason != "invalid_json" {
		t.Fatalf("expected invalid_json fallback reason, got %q", reason)
	}
	if len(units) != 1 || len(units[0].Sources) != 1 || units[0].Sources[0] != entity.SourceLightRAG {
		t.Fatalf("expected deterministic lightrag fallback unit, got %+v", units)
	}
}
