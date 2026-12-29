package usecase

import (
	"context"
	"testing"

	"github.com/red060324/XiaoLanHe/internal/admineval/entity"
	"github.com/red060324/XiaoLanHe/internal/platform/aiusage"
	"github.com/red060324/XiaoLanHe/internal/platform/telemetry"
)

type sourceProbe struct{ seen aiusage.Source }

func (s *sourceProbe) RunAssistant(ctx context.Context, _ string, _ bool) (AssistantEvalOutput, error) {
	s.seen = telemetry.AISource(ctx)
	return AssistantEvalOutput{Text: "测试回答", Tier: "T0_DIRECT", SkillID: "generic_qa", Route: "DIRECT_CHAT"}, nil
}

func TestLiveEvaluationOverridesChatUsageSource(t *testing.T) {
	probe := new(sourceProbe)
	svc := NewService(newMemEvalStore(), ServiceConfig{}).WithAssistantRunner(probe)
	ctx := telemetry.WithAISource(context.Background(), aiusage.Chat)
	run, err := svc.RunLive(ctx, 1, LiveRunRequest{
		Mode: "single", CaseType: entity.CaseTypeAssistantE2E, Title: "来源验证",
		Input: entity.EvalCaseInput{Prompt: "问候"}, Expected: entity.EvalCaseExpected{ExpectedTier: "T0_DIRECT"},
	})
	if err != nil || len(run.Items) != 1 || probe.seen != aiusage.LiveEval || telemetry.AISource(ctx) != aiusage.Chat {
		t.Fatalf("evaluation source %d err=%v", probe.seen, err)
	}
}
