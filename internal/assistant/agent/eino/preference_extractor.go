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

const preferenceExtractInstruction = `You are XiaoLanHe's L3 Long-Term Preference Extractor.
Extract only durable, user-expressed gaming preferences from the conversation. Return exactly one strict JSON object:
{"favoriteGenres":["..."],"preferredPlatforms":["..."],"dislikedTags":["..."]}
Rules:
1. Only extract durable preferences explicitly stated or strongly repeated by the user (never infer budget, region, or private PII).
2. Keep each array concise (<= 6 items).
3. If no new durable preference is present, return {"favoriteGenres":[],"preferredPlatforms":[],"dislikedTags":[]}.
4. No markdown, no prose, no unknown fields.`

type PreferenceExtractorNode struct {
	model model.BaseChatModel
}

func NewPreferenceExtractorNode(chatModel model.BaseChatModel) *PreferenceExtractorNode {
	return &PreferenceExtractorNode{model: chatModel}
}

type preferenceExtractPayload struct {
	FavoriteGenres     []string `json:"favoriteGenres"`
	PreferredPlatforms []string `json:"preferredPlatforms"`
	DislikedTags       []string `json:"dislikedTags"`
}

func (n *PreferenceExtractorNode) Extract(
	ctx context.Context,
	prior entity.InferredPreferences,
	summary string,
	recent []entity.Message,
) (inferred entity.InferredPreferences, err error) {
	ctx, span := telemetry.StartSpan(ctx, "assistant.memory.l3_extract")
	defer func() {
		telemetry.RecordError(span, err)
		span.End()
	}()
	if n == nil || n.model == nil {
		return entity.InferredPreferences{}, fmt.Errorf("preference extractor model unavailable")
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
		return entity.InferredPreferences{}, err
	}
	trimmed := strings.TrimSpace(resp.Content)
	if strings.HasPrefix(trimmed, "```") {
		trimmed = strings.TrimPrefix(trimmed, "```json")
		trimmed = strings.TrimPrefix(trimmed, "```")
		trimmed = strings.TrimSuffix(trimmed, "```")
		trimmed = strings.TrimSpace(trimmed)
	}
	var parsed preferenceExtractPayload
	dec := json.NewDecoder(bytes.NewReader([]byte(trimmed)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&parsed); err != nil {
		return entity.InferredPreferences{}, fmt.Errorf("decode extracted preferences: %w", err)
	}
	return entity.InferredPreferences{
		FavoriteGenres:     parsed.FavoriteGenres,
		PreferredPlatforms: parsed.PreferredPlatforms,
		DislikedTags:       parsed.DislikedTags,
	}, nil
}
