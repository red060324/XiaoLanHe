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

const summaryInstruction = `<role>
你是“小蓝盒”的 L2 会话滚动摘要节点。请将【已有摘要】与【待归纳对话】增量合并为一份高信噪比的紧凑 Markdown 摘要（总长度严格 <= 600 字）。
</role>

<rules>
1. 固定按以下三个三级标题输出（不要包裹外层代码块）：
### 已确认事实
- 记录已讨论明确的游戏作品、版本、各区售价、关键机制结论与用户明确表示“已玩过/排除”的作品。
### 当前有效约束
- 记录当前依然生效的预算、平台、区服、偏好条件；若用户推翻或修改了旧条件，直接替换为最新条件，移除失效旧约束。
### 未决追问
- 记录尚未解决的后续问题；若无则写“- 无”。
2. 每个分节保持 1~4 条简短要点（若某节无内容写“- 无”），不编造对话未提及的信息。
</rules>`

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
	summary = stripOuterMarkdownFence(strings.TrimSpace(response.Content))
	if summary == "" {
		return "", errors.New("summary model returned empty content")
	}
	return summary, nil
}

func stripOuterMarkdownFence(raw string) string {
	if !strings.HasPrefix(raw, "```") {
		return raw
	}
	cleaned := strings.TrimPrefix(raw, "```markdown")
	cleaned = strings.TrimPrefix(cleaned, "```md")
	cleaned = strings.TrimPrefix(cleaned, "```")
	if end := strings.LastIndex(cleaned, "```"); end >= 0 {
		cleaned = cleaned[:end]
	}
	return strings.TrimSpace(cleaned)
}

var _ assistant.SummaryNode = (*SummaryNode)(nil)

const titleInstruction = `你是对话标题生成器。根据用户的首条提问（及可选的助手回答开头），提炼一个简洁凝练的会话标题。
规则：
1. 长度控制在 6 到 16 个汉字（英文 3 到 6 个词），保留核心游戏名与问题意图（例如“黑神话新手开荒指南”、“Apex 与 PUBG 玩法对比”）；
2. 只输出标题纯文本，禁止输出引号、书名号、序号、Markdown 符号或句末标点；
3. 跟随用户的语言。`

type TitleNode struct{ model model.BaseChatModel }

func NewTitleNode(chatModel model.BaseChatModel) *TitleNode {
	return &TitleNode{model: chatModel}
}

func (t *TitleNode) GenerateTitle(ctx context.Context, message, answer string) (title string, err error) {
	if t == nil || t.model == nil {
		return "", errors.New("title model is not configured")
	}
	ctx, span := telemetry.StartSpan(ctx, "assistant.chat.title")
	defer func() {
		telemetry.RecordError(span, err)
		span.End()
	}()
	userInput := "用户提问：" + truncateRunes(strings.TrimSpace(message), 240)
	if trimmedAns := truncateRunes(strings.TrimSpace(answer), 200); trimmedAns != "" {
		userInput += "\n助手回答开头：" + trimmedAns
	}
	resp, err := t.model.Generate(ctx, []*schema.Message{
		schema.SystemMessage(titleInstruction),
		schema.UserMessage(userInput),
	})
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(resp.Content), nil
}
