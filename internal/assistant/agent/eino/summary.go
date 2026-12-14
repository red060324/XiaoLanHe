package eino

import (
	"context"
	"errors"
	"strings"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"

	"github.com/red060324/XiaoLanHe/internal/assistant/entity"
	assistant "github.com/red060324/XiaoLanHe/internal/assistant/usecase"
	"github.com/red060324/XiaoLanHe/internal/platform/telemetry"
)

const summaryInstruction = `你是会话摘要节点。请输出严格 JSON 对象（不含 Markdown 代码块或多余说明），固定包含四个字符串数组字段：
{"confirmedFacts":[...],"activeConstraints":[...],"rejectedItems":[...],"openQuestions":[...]}
规则：
1. confirmedFacts：已确认的游戏实体、版本、价格与结论；
2. activeConstraints：本会话当前有效的硬约束（预算、平台、区服）与用户更正（若用户修改了旧条件，明确标注旧条件已作废）；
3. rejectedItems：用户已排除或表示玩过的游戏/方案；
4. openQuestions：尚未解决的追问。
不要编造未提及信息。`

type SummaryNode struct{ model model.BaseChatModel }

func NewSummaryNode(chatModel model.BaseChatModel) *SummaryNode {
	return &SummaryNode{model: chatModel}
}
func (s *SummaryNode) Summarize(ctx context.Context, candidate entity.SummaryCandidate) (summary string, err error) {
	ctx, span := telemetry.StartSpan(ctx, "assistant.memory.summary")
	defer func() {
		telemetry.RecordError(span, err)
		span.End()
	}()
	response, err := s.model.Generate(ctx, []*schema.Message{schema.SystemMessage(summaryInstruction), schema.UserMessage(assistant.SummaryInput(candidate))})
	if err != nil {
		return "", err
	}
	summary = strings.TrimSpace(response.Content)
	if summary == "" {
		return "", errors.New("summary model returned empty content")
	}
	return summary, nil
}

var _ assistant.SummaryNode = (*SummaryNode)(nil)
