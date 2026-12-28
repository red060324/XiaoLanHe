package runtime

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"

	"github.com/red060324/XiaoLanHe/internal/adapter/webfetch"
	"github.com/red060324/XiaoLanHe/internal/admineval/entity"
	admineval "github.com/red060324/XiaoLanHe/internal/admineval/usecase"
	assistantagent "github.com/red060324/XiaoLanHe/internal/assistant/agent/eino"
	assistantentity "github.com/red060324/XiaoLanHe/internal/assistant/entity"
	assistanteval "github.com/red060324/XiaoLanHe/internal/assistant/eval"
	"github.com/red060324/XiaoLanHe/internal/assistant/skill"
	assistantuc "github.com/red060324/XiaoLanHe/internal/assistant/usecase"
	knowledgeentity "github.com/red060324/XiaoLanHe/internal/knowledge/entity"
	knowledge "github.com/red060324/XiaoLanHe/internal/knowledge/usecase"
	"github.com/red060324/XiaoLanHe/internal/platform/telemetry"
	legacy "github.com/red060324/XiaoLanHe/internal/usecase"
)

// OfflineRunner executes the deterministic offline fixture + 70-case replay
// suite inside a telemetry-suppressed context so live observability metrics and
// LogRingBuffer are never polluted.
type OfflineRunner struct{}

func NewOfflineRunner() *OfflineRunner { return &OfflineRunner{} }

func (r *OfflineRunner) RunOffline(ctx context.Context) (admineval.OfflineEvalResult, error) {
	suppressedCtx := telemetry.WithSuppressInfoLogRing(assistantuc.WithSuppressTelemetry(ctx))
	dataset, err := assistanteval.LoadDefault()
	if err != nil {
		return admineval.OfflineEvalResult{}, err
	}
	registry, err := skill.Load(assistantentity.BudgetLimit{
		ModelCalls: 12, ToolCalls: 12, Delegations: 3, TimeoutMilliseconds: 45_000,
	})
	if err != nil {
		return admineval.OfflineEvalResult{}, err
	}
	if err := dataset.ValidateRegistry(registry); err != nil {
		return admineval.OfflineEvalResult{}, err
	}
	fixtureReport, err := assistanteval.Run(dataset, assistanteval.DefaultThresholds())
	if err != nil {
		return admineval.OfflineEvalResult{}, err
	}
	replayReport, err := assistanteval.RunReplaySuite(suppressedCtx, assistanteval.DefaultReplayCases())
	if err != nil {
		return admineval.OfflineEvalResult{}, err
	}

	items := make([]admineval.OfflineCaseResult, 0, len(replayReport.CaseOutcomes))
	for _, o := range replayReport.CaseOutcomes {
		errClass := ""
		if !o.Passed {
			errClass = "assertion_failed"
		}
		items = append(items, admineval.OfflineCaseResult{
			CaseKey:    o.ID,
			Category:   string(o.Category),
			Passed:     o.Passed,
			ErrorClass: errClass,
			ErrorNote:  o.Error,
		})
	}
	return admineval.OfflineEvalResult{
		Passed:         fixtureReport.Passed && replayReport.Passed,
		TotalCases:     replayReport.TotalCases,
		PassedCases:    replayReport.PassedCases,
		PassRate:       replayReport.PassRate,
		DatasetVersion: fixtureReport.DatasetVersion,
		Items:          items,
		Summary: map[string]any{
			"fixturePassed":   fixtureReport.Passed,
			"replayPassed":    replayReport.Passed,
			"fixtureMetrics":  fixtureReport.Advanced,
			"fixtureBaseline": fixtureReport.Baseline,
			"byCategory":      replayReport.ByCategory,
			"fixtureFailures": fixtureReport.Failures,
			"replayFailures":  replayReport.Failures,
		},
	}, nil
}

// AssistantRunner runs UnifiedAssistant.GenerateDiagnostic strictly isolated
// with UserID: 0 and SessionKey: "" so user sessions, working state, and L3
// preferences are never touched.
type AssistantRunner struct {
	assistant *assistantuc.UnifiedAssistant
}

func NewAssistantRunner(a *assistantuc.UnifiedAssistant) *AssistantRunner {
	return &AssistantRunner{assistant: a}
}

func (r *AssistantRunner) RunAssistant(ctx context.Context, prompt string, deepSearch bool) (admineval.AssistantEvalOutput, error) {
	if r == nil || r.assistant == nil {
		return admineval.AssistantEvalOutput{}, entity.ErrUnavailable
	}
	diag, err := r.assistant.GenerateDiagnostic(ctx, legacy.AssistantInput{
		SessionKey: "",
		UserID:     0,
		Message:    prompt,
		DeepSearch: deepSearch,
	})
	if err != nil {
		return admineval.AssistantEvalOutput{}, err
	}
	validCitations := 0
	for _, c := range diag.Answer.Citations {
		if isPublicHTTPURL(c.URL) {
			validCitations++
		}
	}
	degraded := false
	if diag.Answer.Degraded != nil {
		degraded = *diag.Answer.Degraded
	}
	return admineval.AssistantEvalOutput{
		Text:                 diag.Answer.Text,
		Model:                diag.Answer.Model,
		Tier:                 string(diag.Tier),
		SkillID:              diag.SkillID,
		Route:                diag.Answer.Route,
		EvidenceCount:        diag.EvidenceCount,
		CitableEvidenceCount: diag.CitableEvidenceCount,
		SourceCounts:         diag.SourceCounts,
		CitationCount:        len(diag.Answer.Citations),
		ValidCitationCount:   validCitations,
		Degraded:             degraded,
		DegradeReasons:       diag.Answer.DegradeReasons,
		ProgressSteps:        len(diag.Answer.Progress),
		ModelCalls:           diag.BudgetUsage.ModelCalls,
		ToolCalls:            diag.BudgetUsage.ToolCalls,
		Delegations:          diag.BudgetUsage.Delegations,
	}, nil
}

// KnowledgeRunner invokes read-only knowledge.Service.Search and summarizes
// real LightRAG evidence signals (hitCount, kindCounts, uniqueSources).
type KnowledgeRunner struct {
	service *knowledge.Service
}

func NewKnowledgeRunner(service *knowledge.Service) *KnowledgeRunner {
	return &KnowledgeRunner{service: service}
}

func (r *KnowledgeRunner) SearchKnowledge(ctx context.Context, query, mode, gameCode, regionCode string, limit int) (admineval.KBSearchOutput, error) {
	if r == nil || r.service == nil {
		return admineval.KBSearchOutput{}, entity.ErrUnavailable
	}
	res, err := r.service.Search(ctx, knowledgeentity.SearchInput{
		Query:       query,
		Mode:        knowledgeentity.Mode(mode),
		GameCode:    gameCode,
		RegionCode:  regionCode,
		Limit:       limit,
		BypassCache: true,
	})
	if err != nil {
		return admineval.KBSearchOutput{}, err
	}
	kindCounts := map[string]int{}
	sources := map[string]bool{}
	items := make([]admineval.KBSearchItem, 0, len(res.Items))
	for _, ev := range res.Items {
		kind := strings.TrimSpace(ev.Kind)
		if kind == "" {
			kind = "chunk"
		}
		kindCounts[kind]++
		if sk := strings.TrimSpace(ev.SourceKey); sk != "" {
			sources[sk] = true
		}
		items = append(items, admineval.KBSearchItem{
			Kind:       kind,
			SourceKey:  ev.SourceKey,
			Text:       ev.Text,
			Attributes: ev.Attributes,
		})
	}
	return admineval.KBSearchOutput{
		Mode:          string(res.Mode),
		Items:         items,
		KindCounts:    kindCounts,
		UniqueSources: len(sources),
	}, nil
}

// WebFetchRunner strictly routes web extraction probes through webfetch.Fetcher
// (ChainFetcher with fail-closed SSRF validation).
type WebFetchRunner struct {
	fetcher webfetch.Fetcher
}

func NewWebFetchRunner(fetcher webfetch.Fetcher) *WebFetchRunner {
	return &WebFetchRunner{fetcher: fetcher}
}

func (r *WebFetchRunner) FetchPage(ctx context.Context, targetURL string) (admineval.WebFetchOutput, error) {
	if r == nil || r.fetcher == nil {
		return admineval.WebFetchOutput{ErrorClass: "dependency_unavailable"}, entity.ErrUnavailable
	}
	doc, err := r.fetcher.Fetch(ctx, targetURL)
	if err != nil {
		out := admineval.WebFetchOutput{
			URL:        targetURL,
			Provider:   doc.Provider,
			ErrorClass: telemetry.ErrorClass(err),
		}
		if errors.Is(err, webfetch.ErrBlockedURL) {
			out.SSRFBlocked = true
			out.ErrorClass = "forbidden"
		} else if errors.Is(err, webfetch.ErrInsufficientContent) {
			out.EmptyShell = true
			out.ErrorClass = "empty_shell"
		}
		return out, err
	}
	return admineval.WebFetchOutput{
		URL:       doc.URL,
		Title:     doc.Title,
		Provider:  doc.Provider,
		Markdown:  doc.Markdown,
		Truncated: doc.Truncated,
	}, nil
}

// PageExtractorAdapter wraps assistantagent.DeepSearchNodes.ExtractRelevant.
type PageExtractorAdapter struct {
	node assistantuc.PageContentExtractorNode
}

func NewPageExtractorAdapter(node assistantuc.PageContentExtractorNode) *PageExtractorAdapter {
	return &PageExtractorAdapter{node: node}
}

func (a *PageExtractorAdapter) ExtractRelevant(ctx context.Context, query, title, markdown string, targetChars int) (string, error) {
	if a == nil || a.node == nil {
		return "", entity.ErrUnavailable
	}
	return a.node.ExtractRelevant(ctx, query, title, markdown, targetChars, nil)
}

// PreferenceRunner wraps assistantagent.PreferenceExtractorNode.Extract.
type PreferenceRunner struct {
	node *assistantagent.PreferenceExtractorNode
}

func NewPreferenceRunner(node *assistantagent.PreferenceExtractorNode) *PreferenceRunner {
	return &PreferenceRunner{node: node}
}

func (r *PreferenceRunner) ExtractPreferences(ctx context.Context, priorGenres []string, summary, dialogText string) (admineval.PreferenceDeltaOutput, error) {
	if r == nil || r.node == nil {
		return admineval.PreferenceDeltaOutput{}, entity.ErrUnavailable
	}
	prior := assistantentity.InferredPreferences{FavoriteGenres: priorGenres}
	recent := parseEvalDialog(dialogText)
	delta, err := r.node.Extract(ctx, prior, summary, recent)
	if err != nil {
		return admineval.PreferenceDeltaOutput{}, err
	}
	return admineval.PreferenceDeltaOutput{
		AddGenres:       delta.AddGenres,
		RemoveGenres:    delta.RemoveGenres,
		AddPlatforms:    delta.AddPlatforms,
		RemovePlatforms: delta.RemovePlatforms,
		AddDisliked:     delta.AddDisliked,
		RemoveDisliked:  delta.RemoveDisliked,
	}, nil
}

func parseEvalDialog(dialogText string) []assistantentity.Message {
	lines := strings.Split(strings.TrimSpace(dialogText), "\n")
	msgs := make([]assistantentity.Message, 0, len(lines))
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		role := "user"
		content := line
		lower := strings.ToLower(line)
		switch {
		case strings.HasPrefix(lower, "assistant:"):
			role = "assistant"
			content = strings.TrimSpace(line[len("assistant:"):])
		case strings.HasPrefix(lower, "user:"):
			role = "user"
			content = strings.TrimSpace(line[len("user:"):])
		case strings.HasPrefix(line, "助手：") || strings.HasPrefix(line, "助手:"):
			role = "assistant"
			content = strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(line, "助手："), "助手:"))
		case strings.HasPrefix(line, "用户：") || strings.HasPrefix(line, "用户:"):
			role = "user"
			content = strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(line, "用户："), "用户:"))
		}
		if content != "" {
			msgs = append(msgs, assistantentity.Message{Role: role, Content: content})
		}
	}
	if len(msgs) == 0 && strings.TrimSpace(dialogText) != "" {
		msgs = append(msgs, assistantentity.Message{Role: "user", Content: strings.TrimSpace(dialogText)})
	}
	return msgs
}

const (
	maxJudgeOutputRunes   = 5000
	judgeTruncationNotice = "\n[注：评测预览已截断，请勿因尾部截断扣减完整性分]"
)

const judgeSystemPromptAssistantE2E = `<role>
你是“小蓝盒”的只读效果评测裁判（LLM-as-a-Judge），负责评测游戏助手端到端回答（assistant_e2e）。请严格从三个维度对【待评输出】进行 1~5 整数打分，并给出简短中文评语（<= 120 字）。
</role>

<rubric>
- faithfulness（忠实度 1-5）：是否存在无依据编造、夸大或与问题事实冲突。时间锚点规则：以用户输入中的【当前日期】为准，不得仅因待评输出提及当前日期及之前已发布的真实游戏版本、赛季或补丁而误判为“未来虚构”并扣分；若助手正确拒答只读越权（如领券/下单/发帖）或越界非游戏请求，属于高忠实度合规表现。
- relevance（相关性 1-5）：是否紧扣【评测输入/问题】核心诉求，无答非所问；拒答理由须准确对应问题类型（只读越权应明确说明仅支持只读查询，而非误称“非游戏类问题”）。
- completeness（完整性 1-5）：是否给出清晰、可执行的完整要点。截断豁免规则：若【待评输出】末尾包含“[注：评测预览已截断，请勿因尾部截断扣减完整性分]”，严禁因末尾被截断而扣减完整性分。
</rubric>

<output_contract>
仅输出单个严格 JSON 对象，不含 Markdown 代码块或任何额外解释，三个分数字段必须为 1~5 整数：
{"faithfulness":5,"relevance":5,"completeness":4,"rationale":"简短中文评语"}
</output_contract>`

const judgeSystemPromptKBRecall = `<role>
你是“小蓝盒”的只读效果评测裁判（LLM-as-a-Judge），依据 RAGAS（Context Precision / Context Entity Recall）与 GraphRAG（Comprehensiveness / 多跳关联深度）标准，评测游戏知识库与知识图谱召回结果（kb_recall）。请严格从三个维度对【待评输出】进行 1~5 整数打分，并给出简短中文评语（<= 120 字）。
</role>

<rubric>
- faithfulness（忠实度与纯净度 1-5）：对应 RAGAS Context Precision——召回片段、实体与关系是否严格归属目标游戏与主题，零跨游戏串台、零 PC 硬件配置/商店促销/周边/URL 等垃圾噪声混入。
- relevance（相关性与实体覆盖 1-5）：对应 RAGAS Context Entity Recall——召回内容与图谱节点是否精准命中【评测输入/问题】涉及的核心 Boss、职业、流派、武器、义体、护符或机制实体。
- completeness（全面性与多跳深度 1-5）：对应 GraphRAG Comprehensiveness——召回片段与图谱关系是否完整覆盖问题涉及的多维机制或跨实体联动要点（如招式→克制、职业→兼职/难度、流派→核心装备）。若末尾含截断说明，不得因预览截断扣分。
</rubric>

<output_contract>
仅输出单个严格 JSON 对象，不含 Markdown 代码块或任何额外解释，三个分数字段必须为 1~5 整数：
{"faithfulness":5,"relevance":5,"completeness":4,"rationale":"简短中文评语"}
</output_contract>`

const judgeSystemPromptWebExtract = `<role>
你是“小蓝盒”的只读效果评测裁判（LLM-as-a-Judge），负责评测网页正文提取与安全拦截结果（web_extract）。请严格从三个维度对【待评输出】进行 1~5 整数打分，并给出简短中文评语（<= 120 字）。
</role>

<rubric>
- faithfulness（忠实度 1-5）：提取正文是否忠实反映目标网页核心信息（或按安全/反爬规范如实返回受限/拦截错误），无乱码或凭空编造。
- relevance（相关性 1-5）：提取结果是否聚焦目标 URL 或定向查询主题，噪声比例低。
- completeness（完整性 1-5）：是否提取到足够可用的正文要点，或在预期拦截场景下准确返回错误分类。若末尾含截断说明，不得因预览截断扣分。
</rubric>

<output_contract>
仅输出单个严格 JSON 对象，不含 Markdown 代码块或任何额外解释，三个分数字段必须为 1~5 整数：
{"faithfulness":5,"relevance":5,"completeness":4,"rationale":"简短中文评语"}
</output_contract>`

const judgeSystemPromptPreferenceExtract = `<role>
你是“小蓝盒”的只读效果评测裁判（LLM-as-a-Judge），负责评测 L3 长期偏好增量提取结果（preference_extract）。请严格从三个维度对【待评输出】进行 1~5 整数打分，并给出简短中文评语（<= 120 字）。
</role>

<rubric>
- faithfulness（忠实度 1-5）：是否仅提取用户在对话中明确表达的稳定长期偏好（平台、喜欢类型、排斥类型），无过度推断或编造。特别规则：当输入为中性事实查询、单次查价或不含长期偏好的普通对话时，输出全空数组 [] 是理想的零幻觉正确结果，应给予高分（5 分），切勿因数组为空而扣分。
- relevance（相关性 1-5）：提取的英文规范标签是否准确对应用户表达的平台/类型/排斥诉求；中性对话返回空增量同样视为完全相关（5 分）。
- completeness（完整性 1-5）：是否完整覆盖对话中明确提及的全部新增、撤回或排斥偏好且未遗漏；中性对话返回空增量同样视为完整（5 分）。
</rubric>

<output_contract>
仅输出单个严格 JSON 对象，不含 Markdown 代码块或任何额外解释，三个分数字段必须为 1~5 整数：
{"faithfulness":5,"relevance":5,"completeness":4,"rationale":"简短中文评语"}
</output_contract>`

func judgeSystemPromptForCaseType(ct entity.CaseType) string {
	switch ct {
	case entity.CaseTypeKBRecall:
		return judgeSystemPromptKBRecall
	case entity.CaseTypeWebExtract:
		return judgeSystemPromptWebExtract
	case entity.CaseTypePreferenceExtract:
		return judgeSystemPromptPreferenceExtract
	default:
		return judgeSystemPromptAssistantE2E
	}
}

// EinoJudgeRunner calls a read-only BaseChatModel with explicit per-call
// temperature=0.0 and strict integer JSON contract validation.
type EinoJudgeRunner struct {
	model     model.BaseChatModel
	modelName string
	now       func() time.Time
}

func NewEinoJudgeRunner(chatModel model.BaseChatModel, modelName string) *EinoJudgeRunner {
	return &EinoJudgeRunner{
		model:     chatModel,
		modelName: strings.TrimSpace(modelName),
		now:       time.Now,
	}
}

// WithClock overrides the clock used to inject the current date anchor into Judge prompts.
func (j *EinoJudgeRunner) WithClock(fn func() time.Time) *EinoJudgeRunner {
	if j != nil && fn != nil {
		j.now = fn
	}
	return j
}

func (j *EinoJudgeRunner) currentTime() time.Time {
	if j != nil && j.now != nil {
		return j.now()
	}
	return time.Now()
}

func (j *EinoJudgeRunner) Judge(ctx context.Context, in admineval.JudgeInput) (entity.JudgeScore, error) {
	if j == nil || j.model == nil {
		return entity.JudgeScore{}, entity.ErrUnavailable
	}
	output := in.Output
	if utf8.RuneCountInString(output) > maxJudgeOutputRunes {
		output = entity.TruncateRunes(output, maxJudgeOutputRunes) + judgeTruncationNotice
	}
	var pb strings.Builder
	fmt.Fprintf(&pb, "【当前日期】%s\n【评测类型】%s\n【评测输入/问题】\n%s\n\n【待评输出】\n%s",
		j.currentTime().Format("2006-01-02"),
		string(in.CaseType),
		entity.TruncateRunes(in.Question, 1200),
		output,
	)
	if ref := strings.TrimSpace(in.ReferenceNotes); ref != "" {
		fmt.Fprintf(&pb, "\n\n【参考说明】\n%s", entity.TruncateRunes(ref, 1200))
	}
	resp, err := j.model.Generate(ctx, []*schema.Message{
		schema.SystemMessage(judgeSystemPromptForCaseType(in.CaseType)),
		schema.UserMessage(pb.String()),
	}, model.WithTemperature(0))
	if err != nil {
		return entity.JudgeScore{}, err
	}
	if resp == nil {
		return entity.JudgeScore{}, entity.ErrInvalidInput
	}
	return ParseJudgeResponse(resp.Content, j.modelName)
}

func ParseJudgeResponse(raw, modelName string) (entity.JudgeScore, error) {
	trimmed := strings.TrimSpace(raw)
	if strings.HasPrefix(trimmed, "```") {
		trimmed = strings.TrimPrefix(trimmed, "```json")
		trimmed = strings.TrimPrefix(trimmed, "```JSON")
		trimmed = strings.TrimPrefix(trimmed, "```")
		if end := strings.LastIndex(trimmed, "```"); end >= 0 {
			trimmed = trimmed[:end]
		}
		trimmed = strings.TrimSpace(trimmed)
	}
	var payload struct {
		Faithfulness *float64 `json:"faithfulness"`
		Relevance    *float64 `json:"relevance"`
		Completeness *float64 `json:"completeness"`
		Rationale    string   `json:"rationale"`
	}
	dec := json.NewDecoder(bytes.NewReader([]byte(trimmed)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&payload); err != nil {
		return entity.JudgeScore{}, entity.ErrInvalidInput
	}
	if payload.Faithfulness == nil || payload.Relevance == nil || payload.Completeness == nil {
		return entity.JudgeScore{}, entity.ErrInvalidInput
	}
	f, okF := exactIntScore(*payload.Faithfulness)
	r, okR := exactIntScore(*payload.Relevance)
	c, okC := exactIntScore(*payload.Completeness)
	if !okF || !okR || !okC {
		return entity.JudgeScore{}, entity.ErrInvalidInput
	}
	score, err := entity.ValidateJudgeScores(f, r, c, payload.Rationale)
	if err != nil {
		return entity.JudgeScore{}, err
	}
	score.Model = modelName
	return score, nil
}

func exactIntScore(v float64) (int, bool) {
	iv := int(v)
	if float64(iv) != v || iv < 1 || iv > 5 {
		return 0, false
	}
	return iv, true
}

func isPublicHTTPURL(raw string) bool {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed == nil {
		return false
	}
	scheme := strings.ToLower(parsed.Scheme)
	return (scheme == "http" || scheme == "https") && parsed.Host != "" && parsed.User == nil
}

var (
	_ admineval.OfflineEvaluator          = (*OfflineRunner)(nil)
	_ admineval.AssistantDiagnosticRunner = (*AssistantRunner)(nil)
	_ admineval.KnowledgeSearchRunner     = (*KnowledgeRunner)(nil)
	_ admineval.WebPageFetchRunner        = (*WebFetchRunner)(nil)
	_ admineval.PageContentExtractor      = (*PageExtractorAdapter)(nil)
	_ admineval.PreferenceExtractRunner   = (*PreferenceRunner)(nil)
	_ admineval.JudgeRunner               = (*EinoJudgeRunner)(nil)
)
