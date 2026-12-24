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
3. 统一输出规范小写英文标签：
   - 平台标签示例：pc, switch, ps5, ps4, xbox, steam_deck, mobile
   - 类型/排斥标签示例：roguelike, rpg, action, soulslike, co-op, horror, strategy, fps, simulation, indie, adventure, open_world, survival, turn-based, card, fighting, racing, puzzle, sandbox, sports
4. 每个数组最多 6 项；若本轮无任何新增或变更偏好（例如纯事实查价、版本查询等中性对话），所有数组均返回空数组 []。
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
	return normalizePreferenceDelta(parsed), nil
}

const maxPreferenceDeltaItems = 6

var preferencePlatformSynonyms = map[string]string{
	"pc":              "pc",
	"电脑":              "pc",
	"windows":         "pc",
	"steam":           "pc",
	"switch":          "switch",
	"ns":              "switch",
	"任天堂":             "switch",
	"任天堂switch":       "switch",
	"nintendo switch": "switch",
	"ps5":             "ps5",
	"playstation 5":   "ps5",
	"playstation5":    "ps5",
	"ps4":             "ps4",
	"playstation 4":   "ps4",
	"playstation4":    "ps4",
	"xbox":            "xbox",
	"xsx":             "xbox",
	"xbox series x":   "xbox",
	"xbox series s":   "xbox",
	"steam deck":      "steam_deck",
	"steamdeck":       "steam_deck",
	"steam_deck":      "steam_deck",
	"mobile":          "mobile",
	"手机":              "mobile",
	"手游":              "mobile",
	"ios":             "mobile",
	"android":         "mobile",
}

var preferenceTagSynonyms = map[string]string{
	"恐怖":         "horror",
	"恐怖类":        "horror",
	"恐怖游戏":       "horror",
	"惊悚":         "horror",
	"horror":     "horror",
	"rpg":        "rpg",
	"角色扮演":       "rpg",
	"角色扮演游戏":     "rpg",
	"大型rpg":      "rpg",
	"大型 rpg":     "rpg",
	"arpg":       "rpg",
	"动作角色扮演":     "rpg",
	"jrpg":       "rpg",
	"肉鸽":         "roguelike",
	"肉鸽类":        "roguelike",
	"肉鸽游戏":       "roguelike",
	"类肉鸽":        "roguelike",
	"roguelike":  "roguelike",
	"roguelite":  "roguelike",
	"魂类":         "soulslike",
	"魂类游戏":       "soulslike",
	"类魂":         "soulslike",
	"类魂游戏":       "soulslike",
	"魂系":         "soulslike",
	"魂系游戏":       "soulslike",
	"souls":      "soulslike",
	"soulslike":  "soulslike",
	"souls-like": "soulslike",
	"合作":         "co-op",
	"双人合作":       "co-op",
	"联机合作":       "co-op",
	"多人合作":       "co-op",
	"合作游戏":       "co-op",
	"双人游戏":       "co-op",
	"coop":       "co-op",
	"co-op":      "co-op",
	"动作":         "action",
	"动作类":        "action",
	"动作游戏":       "action",
	"action":     "action",
	"策略":         "strategy",
	"策略类":        "strategy",
	"策略游戏":       "strategy",
	"slg":        "strategy",
	"strategy":   "strategy",
	"射击":         "fps",
	"射击游戏":       "fps",
	"第一人称射击":     "fps",
	"fps":        "fps",
	"模拟":         "simulation",
	"模拟经营":       "simulation",
	"模拟游戏":       "simulation",
	"simulation": "simulation",
	"独立":         "indie",
	"独立游戏":       "indie",
	"indie":      "indie",
	"冒险":         "adventure",
	"冒险游戏":       "adventure",
	"adventure":  "adventure",
	"开放世界":       "open_world",
	"open world": "open_world",
	"open-world": "open_world",
	"open_world": "open_world",
	"生存":         "survival",
	"生存游戏":       "survival",
	"survival":   "survival",
	"回合制":        "turn-based",
	"turn-based": "turn-based",
	"turn_based": "turn-based",
	"卡牌":         "card",
	"卡牌游戏":       "card",
	"card":       "card",
	"格斗":         "fighting",
	"格斗游戏":       "fighting",
	"fighting":   "fighting",
	"竞速":         "racing",
	"赛车":         "racing",
	"racing":     "racing",
	"解谜":         "puzzle",
	"益智":         "puzzle",
	"puzzle":     "puzzle",
	"沙盒":         "sandbox",
	"sandbox":    "sandbox",
	"体育":         "sports",
	"sports":     "sports",
}

func normalizePreferenceDelta(d entity.PreferenceDelta) entity.PreferenceDelta {
	return entity.PreferenceDelta{
		AddGenres:       normalizePreferenceList(d.AddGenres, preferenceTagSynonyms),
		RemoveGenres:    normalizePreferenceList(d.RemoveGenres, preferenceTagSynonyms),
		AddPlatforms:    normalizePreferenceList(d.AddPlatforms, preferencePlatformSynonyms),
		RemovePlatforms: normalizePreferenceList(d.RemovePlatforms, preferencePlatformSynonyms),
		AddDisliked:     normalizePreferenceList(d.AddDisliked, preferenceTagSynonyms),
		RemoveDisliked:  normalizePreferenceList(d.RemoveDisliked, preferenceTagSynonyms),
	}
}

func normalizePreferenceList(items []string, synonyms map[string]string) []string {
	if len(items) == 0 {
		return nil
	}
	out := make([]string, 0, min(len(items), maxPreferenceDeltaItems))
	seen := make(map[string]bool, len(items))
	for _, raw := range items {
		norm := strings.ToLower(strings.TrimSpace(raw))
		if norm == "" {
			continue
		}
		if mapped, ok := synonyms[norm]; ok {
			norm = mapped
		}
		if seen[norm] {
			continue
		}
		seen[norm] = true
		out = append(out, norm)
		if len(out) >= maxPreferenceDeltaItems {
			break
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
