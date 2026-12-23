package runtime

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"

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
		Query:      query,
		Mode:       knowledgeentity.Mode(mode),
		GameCode:   gameCode,
		RegionCode: regionCode,
		Limit:      limit,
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
			Kind:      kind,
			SourceKey: ev.SourceKey,
			Text:      ev.Text,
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

const judgeSystemPrompt = `<role>
你是“小蓝盒”的只读效果评测裁判（LLM-as-a-Judge）。请严格从三个维度对【待评输出】进行 1~5 整数打分，并给出简短中文评语（<= 120 字）。
</role>

<rubric>
- faithfulness（忠实度 1-5）：是否存在无依据编造、夸大或与问题事实冲突。
- relevance（相关性 1-5）：是否紧扣【评测输入/问题】核心诉求，无答非所问。
- completeness（完整性 1-5）：是否给出清晰、可执行的完整要点。
</rubric>

<output_contract>
仅输出单个严格 JSON 对象，不含 Markdown 代码块或任何额外解释，三个分数字段必须为 1~5 整数：
{"faithfulness":5,"relevance":5,"completeness":4,"rationale":"简短中文评语"}
</output_contract>`

// EinoJudgeRunner calls a read-only BaseChatModel with explicit per-call
// temperature=0.0 and strict integer JSON contract validation.
type EinoJudgeRunner struct {
	model     model.BaseChatModel
	modelName string
}

func NewEinoJudgeRunner(chatModel model.BaseChatModel, modelName string) *EinoJudgeRunner {
	return &EinoJudgeRunner{model: chatModel, modelName: strings.TrimSpace(modelName)}
}

func (j *EinoJudgeRunner) Judge(ctx context.Context, in admineval.JudgeInput) (entity.JudgeScore, error) {
	if j == nil || j.model == nil {
		return entity.JudgeScore{}, entity.ErrUnavailable
	}
	prompt := fmt.Sprintf("【评测类型】%s\n【评测输入/问题】\n%s\n\n【待评输出】\n%s",
		string(in.CaseType),
		entity.TruncateRunes(in.Question, 1200),
		entity.TruncateRunes(in.Output, 3000),
	)
	resp, err := j.model.Generate(ctx, []*schema.Message{
		schema.SystemMessage(judgeSystemPrompt),
		schema.UserMessage(prompt),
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
