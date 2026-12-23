package eino

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"

	"github.com/red060324/XiaoLanHe/internal/assistant/entity"
	assistant "github.com/red060324/XiaoLanHe/internal/assistant/usecase"
	"github.com/red060324/XiaoLanHe/internal/platform/telemetry"
	"go.opentelemetry.io/otel/attribute"
)

const triageInstruction = `<role>
你是“小蓝盒”的意图分流与检索规划节点（Triage & Query Planner）。请将用户输入、会话历史与可信策略解析为单个严格 JSON 对象，供下游检索器与合成节点使用。
</role>

<tier_rules>
1. T0_DIRECT：仅限以下四类，且必须设置 "units": [] 与 "skillId": "generic_qa"：
   - 寒暄问候与连通性测试（"test"、"你好"、"hi"）→ intent="greeting", responseMode="chat"；
   - 追问澄清或完全不涉及具体游戏的通用游戏概念/黑话解释（如“肉鸽是什么类型”、“TTK是什么意思”）→ intent="generic_qa", responseMode="qa"；
   - **非游戏领域的越界请求**（如编程作业/算法题、金融股票、医疗法律、做菜食谱、公文写作、与电子游戏无关的通用百科）→ **必须**设为 tier="T0_DIRECT", intent="off_topic", responseMode="off_topic_refusal", units=[]（不检索任何外部或站内资料）。注意：电竞赛事、游戏硬件外设与帧率优化（显卡/手柄/Steam Deck）、平台账号/存档/Mod 属于游戏相关，不要误判为 off_topic。
   凡提到任何具体游戏作品（查价、介绍、玩法、版本、对比、推荐），一律进入 T1/T2/T3，不得使用 T0_DIRECT。
2. T1_CATALOG_FACT：针对单款具体游戏的价格、各区售价（国区/港区/台区/美区/日区/欧区等）、版本区别、史低或库存查询。填写 "targetGameQuery"（仅当用户明确确认 L1 工作态中的 pendingDisambiguation 候选时才填 "confirmCandidateSlug"），并设置 "units": []。
3. T2_RESEARCH：具体游戏的详细介绍、核心玩法、角色/Boss攻略、补丁改动、最新资讯或玩家口碑。生成 1~2 条聚焦子查询（多维度复杂问题最多 4 条；全部 requiredFacets 去重总数 <= 8）。遇到“说详细点”、“它各区多少钱”、“展开讲讲”等省略指代时，严格依据【会话历史与摘要】补全实体到 resolvedQuery 与查询词中。当 webEnabled 为 true 且涉及外部游戏信息或实时动态时，sources 应包含 "web"。仅当 sources 含 "lightrag" 时设置 lightragMode。
4. T3_PLANNING：多款游戏横向对比、个性化游戏推荐或配队/阵容规划。生成 1~4 条正交子查询，对应设置 skillId 为 "recommend_games" 或 "build_team"（双游戏对比可用 "research_guide" 或 "recommend_games"）。
</tier_rules>

<query_strategy>
- 先短后宽：每条 unit.text 控制在 3~5 个核心关键词（<= 100 字符），保留官方游戏名与核心维度词，避免 8 词以上整句堆砌导致零召回。
- 官网优先双语策略（覆盖 stable 常青攻略与 recent 时效动态全部场景）：针对具体游戏研究，若为海外原生游戏（如 Apex Legends、Elden Ring、Monster Hunter、Valorant 等）且规划 2 条子查询，第 1 条（q1）必须使用英文官方名 + 官方/权威词（如 official patch notes、official guide、wiki）直达英文官网与权威 Wiki，第 2 条（q2）再使用中文或补充维度词；若为国产原生游戏（如黑神话：悟空、原神、崩坏：星穹铁道等），优先使用中文官方名 + 官方公告/百科词。
- 时效锚点：涉及“最新赛季/最新补丁/当前版本/近期更新/发售日”等动态信息时，必须设置 freshness="recent"，并结合【当前日期】在 unit.text 中带上当前年份（例如 2026），避免仅用无时间锚点的宽泛词（如纯 latest season）。
- 对比题正交拆解：比较 A 与 B 两款及以上作品时，按实体拆分为互不重叠的独立子查询（例如 q1 查 A 核心机制与现状，q2 查 B 核心机制与现状；确需玩家横向体感时最多补 1 条简短 "A B 对比"），不要生成重复的 "A vs B"。
- 字段契约：requiredFacets 只能使用简短 ASCII snake_case 英文词（如 ["mechanics", "modes", "price"]）或空数组 []，不得填入中文。
</query_strategy>

<output_contract>
仅输出单个合法 JSON 对象，不含 Markdown 代码块、解释文字或未定义字段：
{
  "schemaVersion": 2,
  "tier": "T0_DIRECT" | "T1_CATALOG_FACT" | "T2_RESEARCH" | "T3_PLANNING",
  "intent": "greeting" | "generic_qa" | "off_topic" | "catalog_price" | "game_guide" | "game_recommendation" | "team_build",
  "skillId": "generic_qa" | "research_guide" | "recommend_games" | "build_team",
  "skillVersion": "1.0.0",
  "responseMode": "chat" | "qa" | "guide" | "ranked_recommendation" | "team_plan" | "off_topic_refusal",
  "resolvedQuery": "结合上下文消解指代后的完整用户问题（1-500字）",
  "targetGameQuery": "目标游戏名称（仅 T1_CATALOG_FACT 填写）",
  "confirmCandidateSlug": "候选 slug（仅确认 pendingDisambiguation 时填写）",
  "units": [
    {
      "id": "q1",
      "text": "3-5个核心关键词",
      "sources": ["catalog", "lightrag", "forum", "web"],
      "lightragMode": "mix",
      "freshness": "stable" | "recent",
      "requiredFacets": []
    }
  ]
}
</output_contract>`

type TriageNode struct {
	model model.BaseChatModel
	now   func() time.Time
}

func NewTriageNode(chatModel model.BaseChatModel) *TriageNode {
	return &TriageNode{model: chatModel, now: time.Now}
}

func (n *TriageNode) WithClock(fn func() time.Time) *TriageNode {
	if fn != nil {
		n.now = fn
	}
	return n
}

func (n *TriageNode) currentTime() time.Time {
	if n != nil && n.now != nil {
		return n.now()
	}
	return time.Now()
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
	now := n.currentTime()
	stateJSON, _ := json.Marshal(workingState)
	policyJSON, _ := json.Marshal(map[string]any{
		"allowedSources": sourceList(allowedSources),
		"allowedModes":   modeList(allowedModes),
		"webEnabled":     webEnabled,
	})
	input := fmt.Sprintf(
		"【当前日期】\n%s\n\n【用户本轮输入】\n%s\n\n【会话历史与摘要】\n%s\n\n【L1会话工作态】\n%s\n\n【可信策略】\n%s",
		now.Format("2006-01-02"),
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
		return fallbackTriage(message, workingState, allowedSources, allowedModes, webEnabled, now), "model_error", nil
	}
	if decodeErr := decodeTriageJSON(response.Content, &decision); decodeErr != nil {
		return fallbackTriage(message, workingState, allowedSources, allowedModes, webEnabled, now), "invalid_json", nil
	}
	normalizeTriageDecision(&decision, allowedSources, allowedModes, webEnabled)
	if validateErr := decision.Validate(allowedSources, allowedModes, webEnabled); validateErr != nil {
		return fallbackTriage(message, workingState, allowedSources, allowedModes, webEnabled, now), "invalid_contract", nil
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
	if strings.EqualFold(strings.TrimSpace(d.Intent), "off_topic") {
		d.Tier = entity.TierDirect
		d.Intent = "off_topic"
		d.SkillID = "generic_qa"
		d.ResponseMode = "off_topic_refusal"
		d.Units = nil
		return
	}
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

var fourDigitYearRegex = regexp.MustCompile(`20\d{2}`)

func fallbackTriage(
	message string,
	workingState entity.WorkingState,
	allowedSources map[entity.QuerySource]bool,
	allowedModes map[entity.LightRAGMode]bool,
	webEnabled bool,
	now time.Time,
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
	case containsAny(lower, "多少钱", "价格", "售价", "现价", "各区", "国区", "港区", "美区", "日区", "台区", "标准版", "豪华版", "有没有卖", "站内", "price", "cost", "edition"):
		return entity.TriageDecision{
			SchemaVersion:   2,
			Tier:            entity.TierCatalogFact,
			Intent:          "catalog_price",
			SkillID:         "generic_qa",
			SkillVersion:    "1.0.0",
			ResponseMode:    "qa",
			ResolvedQuery:   trimmed,
			TargetGameQuery: extractGameQueryHint(trimmed),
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
			Units:         defaultUnits(trimmed, allowedSources, allowedModes, webEnabled, false, now),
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
			Units:         defaultUnits(trimmed, allowedSources, allowedModes, webEnabled, false, now),
		}
	default:
		isRecent := containsAny(lower, "最新", "补丁", "热修", "更新", "今日", "发售", "赛季", "当前版本", "patch", "latest", "update", "season")
		return entity.TriageDecision{
			SchemaVersion: 2,
			Tier:          entity.TierResearch,
			Intent:        "game_guide",
			SkillID:       "research_guide",
			SkillVersion:  "1.0.0",
			ResponseMode:  "guide",
			ResolvedQuery: trimmed,
			Units:         defaultUnits(trimmed, allowedSources, allowedModes, webEnabled, isRecent, now),
		}
	}
}

func defaultUnits(query string, allowedSources map[entity.QuerySource]bool, allowedModes map[entity.LightRAGMode]bool, webEnabled, isRecent bool, now time.Time) []entity.QueryUnit {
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
	text := strings.TrimSpace(query)
	if isRecent && !fourDigitYearRegex.MatchString(text) {
		if now.IsZero() {
			now = time.Now()
		}
		year := now.Format("2006")
		base := strings.TrimSpace(truncateRunes(text, 95))
		if base != "" {
			text = base + " " + year
		} else {
			text = year
		}
	}
	unit := entity.QueryUnit{
		ID:             "q1",
		Text:           truncateRunes(text, 100),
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

const maxStructuredOutputBytes = 32 << 10

func fallbackText(value, fallback string) string {
	if value != "" {
		return value
	}
	return fallback
}

func truncateRunes(value string, limit int) string {
	runes := []rune(value)
	if len(runes) > limit {
		return string(runes[:limit])
	}
	return value
}

func containsAny(value string, candidates ...string) bool {
	for _, candidate := range candidates {
		if strings.Contains(value, candidate) {
			return true
		}
	}
	return false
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
