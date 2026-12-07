package eino

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"

	"github.com/red060324/XiaoLanHe/internal/assistant/entity"
	assistant "github.com/red060324/XiaoLanHe/internal/assistant/usecase"
)

const triageInstruction = `You are XiaoLanHe's Triage & Query Planner Node. Return exactly one strict JSON object matching TriageDecision v2 (no markdown, no prose, no unknown fields).
Tiers:
- T0_DIRECT: greeting, small talk, or clarification when no lookup is needed (units must be empty).
- T1_CATALOG_FACT: exact store price, edition, availability, or ownership query for a game (set targetGameQuery or confirmCandidateSlug; do not include LightRAG units).
- T2_RESEARCH: game guide, mechanics, patch notes, lore, or community discussion (1-4 units, total unique requiredFacets <= 8).
- T3_PLANNING: ranked game recommendation, comparison, or team build (1-4 units, total unique requiredFacets <= 8).
Skills: generic_qa(1.0.0), research_guide(1.0.0), recommend_games(1.0.0), build_team(1.0.0).
Resolve pronouns using session context and working state into resolvedQuery. Extract any turn-level budget/platform/region overrides into constraintOverrides.`

type TriageNode struct {
	model model.BaseChatModel
}

func NewTriageNode(chatModel model.BaseChatModel) *TriageNode {
	return &TriageNode{model: chatModel}
}

func (n *TriageNode) Triage(
	ctx context.Context,
	message string,
	contextText string,
	workingState entity.WorkingState,
	allowedSources map[entity.QuerySource]bool,
	allowedModes map[entity.LightRAGMode]bool,
	webEnabled bool,
	budget *assistant.Budget,
) (entity.TriageDecision, string, error) {
	if err := budget.TakeModel(ctx); err != nil {
		return entity.TriageDecision{}, "", err
	}
	stateJSON, _ := json.Marshal(workingState)
	policyJSON, _ := json.Marshal(map[string]any{
		"allowedSources": sourceList(allowedSources),
		"allowedModes":   modeList(allowedModes),
		"webEnabled":     webEnabled,
	})
	input := fmt.Sprintf(
		"【用户本轮输入】\n%s\n\n【会话历史与摘要】\n%s\n\n【L1会话工作态】\n%s\n\n【可信策略】\n%s",
		strings.TrimSpace(message),
		fallbackText(contextText, "无"),
		string(stateJSON),
		string(policyJSON),
	)
	response, err := n.model.Generate(ctx, []*schema.Message{
		schema.SystemMessage(triageInstruction),
		schema.UserMessage(input),
	})
	if err != nil {
		return fallbackTriage(message, workingState, allowedSources, allowedModes, webEnabled), "model_error", nil
	}
	var decision entity.TriageDecision
	if decodeErr := decodeStrict(response.Content, &decision); decodeErr != nil {
		return fallbackTriage(message, workingState, allowedSources, allowedModes, webEnabled), "invalid_json", nil
	}
	if validateErr := decision.Validate(allowedSources, allowedModes, webEnabled); validateErr != nil {
		return fallbackTriage(message, workingState, allowedSources, allowedModes, webEnabled), "invalid_contract", nil
	}
	return decision, "", nil
}

func fallbackTriage(
	message string,
	workingState entity.WorkingState,
	allowedSources map[entity.QuerySource]bool,
	allowedModes map[entity.LightRAGMode]bool,
	webEnabled bool,
) entity.TriageDecision {
	trimmed := strings.TrimSpace(message)
	lower := strings.ToLower(trimmed)

	// Confirm pending single candidate if user says yes/confirm.
	if workingState.PendingDisambiguation != nil && len(workingState.PendingDisambiguation.Candidates) == 1 &&
		isAffirmativeReply(lower) {
		cand := workingState.PendingDisambiguation.Candidates[0]
		return entity.TriageDecision{
			SchemaVersion:        2,
			Tier:                 entity.TierCatalogFact,
			Intent:               "catalog_price",
			SkillID:              "generic_qa",
			SkillVersion:         "1.0.0",
			ResponseMode:         "qa",
			ResolvedQuery:        fmt.Sprintf("查询《%s》站内版本与价格", cand.Name),
			ConfirmCandidateSlug: cand.Slug,
		}
	}

	switch {
	case lower == "hi" || lower == "hello" || lower == "你好" || lower == "嗨" || lower == "在吗":
		return entity.TriageDecision{
			SchemaVersion: 2,
			Tier:          entity.TierDirect,
			Intent:        "greeting",
			SkillID:       "generic_qa",
			SkillVersion:  "1.0.0",
			ResponseMode:  "chat",
			ResolvedQuery: trimmed,
		}
	case containsAny(lower, "多少钱", "价格", "售价", "现价", "标准版", "豪华版", "有没有卖", "站内", "price", "cost", "edition"):
		target := trimmed
		if workingState.ActiveGameSlug != "" && containsAny(lower, "它", "这款", "那款", "标准版", "豪华版") && !strings.Contains(trimmed, "《") {
			return entity.TriageDecision{
				SchemaVersion:        2,
				Tier:                 entity.TierCatalogFact,
				Intent:               "catalog_price",
				SkillID:              "generic_qa",
				SkillVersion:         "1.0.0",
				ResponseMode:         "qa",
				ResolvedQuery:        trimmed,
				ConfirmCandidateSlug: workingState.ActiveGameSlug,
			}
		}
		return entity.TriageDecision{
			SchemaVersion:   2,
			Tier:            entity.TierCatalogFact,
			Intent:          "catalog_price",
			SkillID:         "generic_qa",
			SkillVersion:    "1.0.0",
			ResponseMode:    "qa",
			ResolvedQuery:   trimmed,
			TargetGameQuery: extractGameQueryHint(target),
		}
	case containsAny(lower, "推荐", "recommend", "比较", "compare", "换一款", "找同类"):
		return entity.TriageDecision{
			SchemaVersion: 2,
			Tier:          entity.TierPlanning,
			Intent:        "game_recommendation",
			SkillID:       "recommend_games",
			SkillVersion:  "1.0.0",
			ResponseMode:  "ranked_recommendation",
			ResolvedQuery: trimmed,
			Units:         defaultUnits(trimmed, allowedSources, allowedModes, webEnabled, false),
		}
	case containsAny(lower, "组队", "阵容", "配队", "team", "party"):
		return entity.TriageDecision{
			SchemaVersion: 2,
			Tier:          entity.TierPlanning,
			Intent:        "team_build",
			SkillID:       "build_team",
			SkillVersion:  "1.0.0",
			ResponseMode:  "team_plan",
			ResolvedQuery: trimmed,
			Units:         defaultUnits(trimmed, allowedSources, allowedModes, webEnabled, false),
		}
	default:
		isRecent := containsAny(lower, "最新", "补丁", "热修", "更新", "今日", "发售", "patch", "latest", "update")
		return entity.TriageDecision{
			SchemaVersion: 2,
			Tier:          entity.TierResearch,
			Intent:        "game_guide",
			SkillID:       "research_guide",
			SkillVersion:  "1.0.0",
			ResponseMode:  "guide",
			ResolvedQuery: trimmed,
			Units:         defaultUnits(trimmed, allowedSources, allowedModes, webEnabled, isRecent),
		}
	}
}

func defaultUnits(query string, allowedSources map[entity.QuerySource]bool, allowedModes map[entity.LightRAGMode]bool, webEnabled, isRecent bool) []entity.QueryUnit {
	sources := make([]entity.QuerySource, 0, 4)
	for _, src := range []entity.QuerySource{entity.SourceLightRAG, entity.SourceCatalog, entity.SourceForum} {
		if allowedSources[src] {
			sources = append(sources, src)
		}
	}
	if isRecent && webEnabled && allowedSources[entity.SourceWeb] {
		sources = append(sources, entity.SourceWeb)
	}
	if len(sources) == 0 && webEnabled && allowedSources[entity.SourceWeb] {
		sources = append(sources, entity.SourceWeb)
	}
	unit := entity.QueryUnit{
		ID:             "q1",
		Text:           truncateRunes(strings.TrimSpace(query), 100),
		Sources:        sources,
		Freshness:      "stable",
		RequiredFacets: []string{},
	}
	if isRecent {
		unit.Freshness = "recent"
	}
	if allowedSources[entity.SourceLightRAG] {
		for _, m := range []entity.LightRAGMode{entity.LightRAGMix, entity.LightRAGHybrid, entity.LightRAGLocal, entity.LightRAGGlobal} {
			if allowedModes[m] {
				unit.LightRAGMode = m
				break
			}
		}
	}
	return []entity.QueryUnit{unit}
}

func extractGameQueryHint(message string) string {
	start := strings.Index(message, "《")
	end := strings.Index(message, "》")
	if start >= 0 && end > start+len("《") {
		return strings.TrimSpace(message[start+len("《") : end])
	}
	cleaned := strings.NewReplacer(
		"站内", "", "国区", "", "美区", "", "标准版", "", "豪华版", "", "终极版", "",
		"多少钱", "", "现价", "", "售价", "", "价格", "", "查询", "", "查一下", "", "的", "", "？", "", "?", "",
	).Replace(message)
	cleaned = strings.TrimSpace(cleaned)
	if cleaned != "" {
		return truncateRunes(cleaned, 100)
	}
	return truncateRunes(strings.TrimSpace(message), 100)
}

func isAffirmativeReply(lower string) bool {
	switch lower {
	case "是", "是的", "对", "对的", "嗯", "没错", "就是这个", "确认", "yes", "y", "ok":
		return true
	default:
		return false
	}
}

func sourceList(m map[entity.QuerySource]bool) []entity.QuerySource {
	out := make([]entity.QuerySource, 0, len(m))
	for _, s := range []entity.QuerySource{entity.SourceCatalog, entity.SourceLightRAG, entity.SourceForum, entity.SourceWeb} {
		if m[s] {
			out = append(out, s)
		}
	}
	return out
}

func modeList(m map[entity.LightRAGMode]bool) []entity.LightRAGMode {
	out := make([]entity.LightRAGMode, 0, len(m))
	for _, mode := range []entity.LightRAGMode{entity.LightRAGLocal, entity.LightRAGGlobal, entity.LightRAGHybrid, entity.LightRAGMix} {
		if m[mode] {
			out = append(out, mode)
		}
	}
	return out
}
