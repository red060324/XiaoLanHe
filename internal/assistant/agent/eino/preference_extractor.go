package eino

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"

	"github.com/red060324/XiaoLanHe/internal/assistant/entity"
	"github.com/red060324/XiaoLanHe/internal/platform/telemetry"
)

const preferenceExtractInstruction = `<role>
你是“小蓝盒”的 L3 长期偏好增量提取节点（Mem0-Style Delta Extractor）。请对比【已有自动记忆】与【近期对话】，仅提取用户明确表达或更改的长期游戏偏好增量。
</role>

<rules>
1. 仅提取稳定长期偏好（游戏类型、常用平台、排斥标签），绝不提取临时单次查价预算、所在地区或个人隐私信息。
2. 支持偏好撤回与冲突消解：
   - 若用户明确表示“最近不想玩某类型/别推某标签”（如“最近不想玩魂类了”），将该标签放入 addDisliked，若【已有自动记忆】的 favoriteGenres 中包含该标签，同时放入 removeGenres。
   - 若用户明确重新喜欢某曾排斥的类型，放入 addGenres 并同时放入 removeDisliked。
   - 若用户更换或弃用某平台（如“Switch 卖掉了”），放入 removePlatforms。
3. 每个数组最多 6 项；若本轮无任何新增或变更偏好，所有数组均返回空数组 []。
</rules>

<output_contract>
仅输出单个严格 JSON 对象，不含 Markdown 代码块或任何解释：
{"addGenres":[],"removeGenres":[],"addPlatforms":[],"removePlatforms":[],"addDisliked":[],"removeDisliked":[]}
</output_contract>`

type PreferenceExtractorNode struct {
	model model.BaseChatModel
}

func NewPreferenceExtractorNode(chatModel model.BaseChatModel) *PreferenceExtractorNode {
	return &PreferenceExtractorNode{model: chatModel}
}

func (n *PreferenceExtractorNode) Extract(
	ctx context.Context,
	prior entity.InferredPreferences,
	summary string,
	recent []entity.Message,
) (delta entity.PreferenceDelta, err error) {
	ctx, span := telemetry.StartSpan(ctx, "assistant.memory.l3_extract")
	defer func() {
		telemetry.RecordError(span, err)
		span.End()
	}()
	if n == nil || n.model == nil {
		return entity.PreferenceDelta{}, fmt.Errorf("preference extractor model unavailable")
	}
	priorJSON, _ := json.Marshal(prior)
	var b strings.Builder
	for _, m := range recent {
		b.WriteString(strings.TrimSpace(m.Role))
		b.WriteString(": ")
		b.WriteString(strings.TrimSpace(m.Content))
		b.WriteByte('\n')
	}
	userPrompt := fmt.Sprintf("【已有自动记忆】\n%s\n\n【会话摘要】\n%s\n\n【近期对话】\n%s",
		string(priorJSON),
		fallbackText(summary, "无"),
		strings.TrimSpace(b.String()),
	)
	resp, err := n.model.Generate(ctx, []*schema.Message{
		schema.SystemMessage(preferenceExtractInstruction),
		schema.UserMessage(userPrompt),
	})
	if err != nil {
		return entity.PreferenceDelta{}, err
	}
	trimmed := strings.TrimSpace(resp.Content)
	if strings.HasPrefix(trimmed, "```") {
		trimmed = strings.TrimPrefix(trimmed, "```json")
		trimmed = strings.TrimPrefix(trimmed, "```JSON")
		trimmed = strings.TrimPrefix(trimmed, "```")
		if end := strings.LastIndex(trimmed, "```"); end >= 0 {
			trimmed = trimmed[:end]
		}
		trimmed = strings.TrimSpace(trimmed)
	}
	var parsed entity.PreferenceDelta
	dec := json.NewDecoder(bytes.NewReader([]byte(trimmed)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&parsed); err != nil {
		return entity.PreferenceDelta{}, fmt.Errorf("decode extracted preferences: %w", err)
	}
	return parsed, nil
}
