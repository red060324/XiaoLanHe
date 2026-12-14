package eino

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"

	"github.com/red060324/XiaoLanHe/internal/assistant/entity"
	assistant "github.com/red060324/XiaoLanHe/internal/assistant/usecase"
	"github.com/red060324/XiaoLanHe/internal/platform/telemetry"
	"go.opentelemetry.io/otel/attribute"
)

const triageInstruction = `You are XiaoLanHe's Triage & Query Planner Node. Return ONLY one raw JSON object (no markdown fences, no prose, no unknown fields) matching this exact schema:
{
  "schemaVersion": 2,
  "tier": "T0_DIRECT" | "T1_CATALOG_FACT" | "T2_RESEARCH" | "T3_PLANNING",
  "intent": "greeting" | "generic_qa" | "catalog_price" | "game_guide" | "game_recommendation" | "team_build",
  "skillId": "generic_qa" | "research_guide" | "recommend_games" | "build_team",
  "skillVersion": "1.0.0",
  "responseMode": "chat" | "qa" | "guide" | "ranked_recommendation" | "team_plan",
  "resolvedQuery": "resolved user query in 1-500 chars",
  "targetGameQuery": "game name (only for T1_CATALOG_FACT)",
  "confirmCandidateSlug": "slug (only when confirming pending disambiguation)",
  "units": [
    {
      "id": "q1",
      "text": "search query <= 100 chars",
      "sources": ["catalog", "lightrag", "forum", "web"],
      "lightragMode": "mix",
      "freshness": "stable" | "recent",
      "requiredFacets": []
    }
  ]
}
Field note: requiredFacets must be short ASCII snake_case tokens only (e.g. ["mechanics", "modes"]), or empty []. Never put Chinese words inside requiredFacets.
Tier rules:
- T0_DIRECT: greeting, test/ping ("test", "你好", "hi"), small talk, clarification, OR general well-known gaming concept/intro questions (e.g. "Apex Legends 是什么", "肉鸽是什么类型") that do not require store price, live patch notes, or detailed walkthrough lookup. MUST set "units": [] and skillId "generic_qa".
- T1_CATALOG_FACT: exact store price, edition, availability, or ownership query for a game. Set targetGameQuery (or confirmCandidateSlug) and "units": [].
- T2_RESEARCH: detailed game guide, boss/mechanics, patch notes, latest news, or community discussion. Provide 1-2 focused, entity-rich units for normal questions (up to 4 only for multi-part comparisons; total unique requiredFacets <= 8). For vague follow-ups like "说详细点" or "展开讲讲", resolve the active game/topic from session context into 1-2 targeted official/wiki/mechanics queries (e.g. "<Game> 核心玩法 角色机制 游戏模式"). Include "web" in sources when webEnabled is true and external/latest info helps. Only set lightragMode ("mix"|"hybrid"|"local"|"global") when "lightrag" is in sources.
- T3_PLANNING: ranked game recommendation, comparison, or team build. Provide 1-4 units.
Search query strategy:
- Start short and broad: keep each unit "text" concise (3-5 core keywords, no long 8+ word keyword stuffing or full sentences). Match the user's language naturally (or concise English for overseas official/wiki terms).
- Orthogonal comparison decomposition: when comparing 2+ games/items, do NOT emit duplicate "A vs B" queries. Split into balanced, non-overlapping per-entity units (e.g., Unit 1 for Entity A core mechanics/status, Unit 2 for Entity B core mechanics/status; add at most 1 concise head-to-head unit like "A B 对比" only when 3+ units are appropriate).
- Distinct boundaries: every unit must cover a distinct entity or facet with no overlap.
Resolve pronouns using session context and working state into resolvedQuery.`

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
) (decision entity.TriageDecision, fallbackReason string, err error) {
	ctx, span := telemetry.StartSpan(ctx, "assistant.triage", attribute.Bool("web.enabled", webEnabled))
	defer func() {
		span.SetAttributes(
			attribute.String("assistant.tier", string(decision.Tier)),
			attribute.String("assistant.skill_id", decision.SkillID),
			attribute.String("assistant.fallback_reason", fallbackReason),
		)
		telemetry.RecordError(span, err)
		span.End()
	}()
	if err = budget.TakeModel(ctx); err != nil {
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
	if decodeErr := decodeTriageJSON(response.Content, &decision); decodeErr != nil {
		return fallbackTriage(message, workingState, allowedSources, allowedModes, webEnabled), "invalid_json", nil
	}
	normalizeTriageDecision(&decision, allowedSources, allowedModes, webEnabled)
	if validateErr := decision.Validate(allowedSources, allowedModes, webEnabled); validateErr != nil {
		return fallbackTriage(message, workingState, allowedSources, allowedModes, webEnabled), "invalid_contract", nil
	}
	return decision, "", nil
}

// normalizeTriageDecision repairs harmless LLM formatting drift (such as Chinese
// requiredFacets, leftover lightragMode on non-lightrag units, or omitted defaults)
// before strict contract validation so valid query rewrites are preserved.
func normalizeTriageDecision(
	d *entity.TriageDecision,
	allowedSources map[entity.QuerySource]bool,
	allowedModes map[entity.LightRAGMode]bool,
	webEnabled bool,
) {
	if d == nil {
		return
	}
	if d.SchemaVersion == 0 {
		d.SchemaVersion = 2
	}
	if strings.TrimSpace(d.SkillVersion) == "" {
		d.SkillVersion = "1.0.0"
	}
	if strings.TrimSpace(d.ResponseMode) == "" {
		d.ResponseMode = "qa"
	}
	d.ResolvedQuery = truncateRunes(strings.TrimSpace(d.ResolvedQuery), 500)
	if d.Tier == entity.TierDirect {
		d.Units = nil
		return
	}
	if d.Tier == entity.TierCatalogFact {
		d.Units = nil
		return
	}
	if len(d.Units) > 4 {
		d.Units = d.Units[:4]
	}

	defaultMode := firstAllowedMode(allowedModes)
	seenText := make(map[string]bool, len(d.Units))
	seenID := make(map[string]bool, len(d.Units))
	seenFacets := make(map[string]bool, 8)
	cleanUnits := make([]entity.QueryUnit, 0, len(d.Units))

	for i, u := range d.Units {
		text := truncateRunes(strings.TrimSpace(u.Text), 100)
		if text == "" {
			continue
		}
		lowerText := strings.ToLower(text)
		if seenText[lowerText] {
			continue
		}
		seenText[lowerText] = true
		u.Text = text

		id := strings.TrimSpace(u.ID)
		if !isASCIIToken(id, 32) || seenID[id] {
			id = fmt.Sprintf("q%d", i+1)
			for seenID[id] {
				id += "x"
			}
		}
		seenID[id] = true
		u.ID = id

		if u.Freshness != "stable" && u.Freshness != "recent" {
			u.Freshness = "stable"
		}

		// Filter & deduplicate sources against policy.
		srcSeen := make(map[entity.QuerySource]bool, len(u.Sources))
		cleanSources := make([]entity.QuerySource, 0, len(u.Sources))
		hasLightRAG := false
		for _, s := range u.Sources {
			if !s.Valid() || !allowedSources[s] || srcSeen[s] || (s == entity.SourceWeb && !webEnabled) {
				continue
			}
			srcSeen[s] = true
			cleanSources = append(cleanSources, s)
			if s == entity.SourceLightRAG {
				hasLightRAG = true
			}
		}
		if len(cleanSources) == 0 {
			if allowedSources[entity.SourceLightRAG] {
				cleanSources = append(cleanSources, entity.SourceLightRAG)
				hasLightRAG = true
			}
			if webEnabled && allowedSources[entity.SourceWeb] {
				cleanSources = append(cleanSources, entity.SourceWeb)
			}
		}
		u.Sources = cleanSources

		if hasLightRAG {
			if !u.LightRAGMode.Valid() || !allowedModes[u.LightRAGMode] {
				u.LightRAGMode = defaultMode
			}
		} else {
			u.LightRAGMode = ""
		}

		// Retain only valid ASCII facet tokens up to the 8-facet contract cap.
		cleanFacets := make([]string, 0, len(u.RequiredFacets))
		for _, f := range u.RequiredFacets {
			trimmed := strings.TrimSpace(f)
			if !isASCIIToken(trimmed, 32) {
				continue
			}
			key := strings.ToLower(trimmed)
			if seenFacets[key] || len(seenFacets) >= 8 {
				continue
			}
			seenFacets[key] = true
			cleanFacets = append(cleanFacets, trimmed)
		}
		u.RequiredFacets = cleanFacets

		cleanPlatforms := make([]string, 0, min(len(u.Filters.Platforms), 5))
		for _, p := range u.Filters.Platforms {
			trimmed := strings.TrimSpace(p)
			if isASCIIToken(trimmed, 32) && len(cleanPlatforms) < 5 {
				cleanPlatforms = append(cleanPlatforms, trimmed)
			}
		}
		u.Filters.Platforms = cleanPlatforms
		if !isASCIIToken(strings.TrimSpace(u.Filters.Region), 16) {
			u.Filters.Region = ""
		}
		if !isASCIIToken(strings.TrimSpace(u.Filters.GameCode), 64) {
			u.Filters.GameCode = ""
		}

		cleanUnits = append(cleanUnits, u)
	}
	d.Units = cleanUnits
}

func firstAllowedMode(allowedModes map[entity.LightRAGMode]bool) entity.LightRAGMode {
	for _, m := range []entity.LightRAGMode{entity.LightRAGMix, entity.LightRAGHybrid, entity.LightRAGLocal, entity.LightRAGGlobal} {
		if allowedModes[m] {
			return m
		}
	}
	return entity.LightRAGMix
}

func isASCIIToken(value string, maxLen int) bool {
	if value == "" || len(value) > maxLen {
		return false
	}
	for i := 0; i < len(value); i++ {
		c := value[i]
		ok := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '-'
		if !ok {
			return false
		}
	}
	return true
}

func decodeTriageJSON(raw string, destination any) error {
	cleaned := strings.TrimSpace(raw)
	if cleaned == "" || len(cleaned) > maxStructuredOutputBytes {
		return entity.ErrInvalidAgentContract
	}
	if strings.HasPrefix(cleaned, "```") {
		cleaned = strings.TrimPrefix(cleaned, "```json")
		cleaned = strings.TrimPrefix(cleaned, "```JSON")
		cleaned = strings.TrimPrefix(cleaned, "```")
		if end := strings.LastIndex(cleaned, "```"); end >= 0 {
			cleaned = cleaned[:end]
		}
		cleaned = strings.TrimSpace(cleaned)
	}
	decoder := json.NewDecoder(bytes.NewReader([]byte(cleaned)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		return fmt.Errorf("%w: %v", entity.ErrInvalidAgentContract, err)
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return entity.ErrInvalidAgentContract
	}
	return nil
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
	case lower == "hi" || lower == "hello" || lower == "你好" || lower == "嗨" || lower == "在吗" || lower == "test" || lower == "测试" || lower == "ping":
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
