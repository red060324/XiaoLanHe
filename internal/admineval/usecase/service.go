package usecase

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/red060324/XiaoLanHe/internal/admineval/entity"
	knowledgeentity "github.com/red060324/XiaoLanHe/internal/knowledge/entity"
	"github.com/red060324/XiaoLanHe/internal/platform/aiusage"
	"github.com/red060324/XiaoLanHe/internal/platform/telemetry"
)

const (
	defaultSingleOverallTimeout = 120 * time.Second
	defaultBatchOverallTimeout  = 180 * time.Second
	defaultAssistantTimeout     = 45 * time.Second
	defaultDeepSearchTimeout    = 90 * time.Second
	defaultKBRecallTimeout      = 8 * time.Second
	defaultWebExtractTimeout    = 12 * time.Second
	defaultPageExtractTimeout   = 15 * time.Second
	defaultPrefExtractTimeout   = 12 * time.Second
	defaultJudgeTimeout         = 15 * time.Second
	defaultPersistTimeout       = 3 * time.Second
)

type ServiceConfig struct {
	GitSHA               string
	ModelName            string
	SingleOverallTimeout time.Duration
	BatchOverallTimeout  time.Duration
	AssistantTimeout     time.Duration
	DeepSearchTimeout    time.Duration
	KBRecallTimeout      time.Duration
	WebExtractTimeout    time.Duration
	PageExtractTimeout   time.Duration
	PrefExtractTimeout   time.Duration
	JudgeTimeout         time.Duration
}

func (c ServiceConfig) withDefaults() ServiceConfig {
	if c.SingleOverallTimeout <= 0 {
		c.SingleOverallTimeout = defaultSingleOverallTimeout
	}
	if c.BatchOverallTimeout <= 0 {
		c.BatchOverallTimeout = defaultBatchOverallTimeout
	}
	if c.AssistantTimeout <= 0 {
		c.AssistantTimeout = defaultAssistantTimeout
	}
	if c.DeepSearchTimeout <= 0 {
		c.DeepSearchTimeout = defaultDeepSearchTimeout
	}
	if c.KBRecallTimeout <= 0 {
		c.KBRecallTimeout = defaultKBRecallTimeout
	}
	if c.WebExtractTimeout <= 0 {
		c.WebExtractTimeout = defaultWebExtractTimeout
	}
	if c.PageExtractTimeout <= 0 {
		c.PageExtractTimeout = defaultPageExtractTimeout
	}
	if c.PrefExtractTimeout <= 0 {
		c.PrefExtractTimeout = defaultPrefExtractTimeout
	}
	if c.JudgeTimeout <= 0 {
		c.JudgeTimeout = defaultJudgeTimeout
	}
	return c
}

type Service struct {
	store     Store
	offline   OfflineEvaluator
	assistant AssistantDiagnosticRunner
	knowledge KnowledgeSearchRunner
	webFetch  WebPageFetchRunner
	pageExt   PageContentExtractor
	prefExt   PreferenceExtractRunner
	judge     JudgeRunner
	cfg       ServiceConfig
	now       func() time.Time
	loc       *time.Location
	liveBusy  atomic.Bool
}

func NewService(store Store, cfg ServiceConfig) *Service {
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		loc = time.FixedZone("CST", 8*3600)
	}
	return &Service{
		store: store,
		cfg:   cfg.withDefaults(),
		now:   time.Now,
		loc:   loc,
	}
}

func (s *Service) WithOfflineEvaluator(e OfflineEvaluator) *Service { s.offline = e; return s }
func (s *Service) WithAssistantRunner(r AssistantDiagnosticRunner) *Service {
	s.assistant = r
	return s
}
func (s *Service) WithKnowledgeRunner(r KnowledgeSearchRunner) *Service    { s.knowledge = r; return s }
func (s *Service) WithWebFetchRunner(r WebPageFetchRunner) *Service        { s.webFetch = r; return s }
func (s *Service) WithPageExtractor(e PageContentExtractor) *Service       { s.pageExt = e; return s }
func (s *Service) WithPreferenceRunner(r PreferenceExtractRunner) *Service { s.prefExt = r; return s }
func (s *Service) WithJudgeRunner(r JudgeRunner) *Service                  { s.judge = r; return s }
func (s *Service) WithClock(fn func() time.Time) *Service {
	if fn != nil {
		s.now = fn
	}
	return s
}

func (s *Service) LiveRunActive() bool {
	if s == nil {
		return false
	}
	return s.liveBusy.Load()
}

func (s *Service) RecoverStaleRuns(ctx context.Context) (int64, error) {
	if s == nil || s.store == nil {
		return 0, entity.ErrUnavailable
	}
	return s.store.RecoverStaleRuns(ctx)
}

// --- Eval Cases CRUD ---

func (s *Service) CreateCase(ctx context.Context, actorID int64, item entity.EvalCase) (entity.EvalCase, error) {
	if s == nil || s.store == nil {
		return entity.EvalCase{}, entity.ErrUnavailable
	}
	item.Source = entity.CaseSourceManual
	item.SourceRef = ""
	if strings.TrimSpace(item.CaseKey) == "" {
		item.CaseKey = generateCaseKey(string(item.CaseType))
	}
	item.CreatedBy = actorID
	valid, err := entity.ValidateAndNormalizeCase(item)
	if err != nil {
		return entity.EvalCase{}, err
	}
	return s.store.CreateCase(ctx, valid)
}

func (s *Service) UpdateCase(ctx context.Context, id int64, item entity.EvalCase) (entity.EvalCase, error) {
	if s == nil || s.store == nil {
		return entity.EvalCase{}, entity.ErrUnavailable
	}
	if id <= 0 {
		return entity.EvalCase{}, entity.ErrInvalidInput
	}
	existing, err := s.store.GetCase(ctx, id)
	if err != nil {
		return entity.EvalCase{}, err
	}
	item.ID = id
	item.CaseKey = existing.CaseKey
	item.Source = existing.Source
	item.SourceRef = existing.SourceRef
	item.CreatedBy = existing.CreatedBy
	valid, err := entity.ValidateAndNormalizeCase(item)
	if err != nil {
		return entity.EvalCase{}, err
	}
	return s.store.UpdateCase(ctx, valid)
}

func (s *Service) DeleteCase(ctx context.Context, id int64) error {
	if s == nil || s.store == nil {
		return entity.ErrUnavailable
	}
	if id <= 0 {
		return entity.ErrInvalidInput
	}
	return s.store.DeleteCase(ctx, id)
}

func (s *Service) ListCases(ctx context.Context, caseType entity.CaseType, limit int) ([]entity.EvalCase, error) {
	if s == nil || s.store == nil {
		return nil, entity.ErrUnavailable
	}
	if caseType != "" && !caseType.Valid() {
		return nil, entity.ErrInvalidInput
	}
	if limit <= 0 {
		limit = entity.DefaultCaseListLimit
	}
	if limit > entity.MaxCaseListLimit {
		return nil, entity.ErrInvalidInput
	}
	return s.store.ListCases(ctx, caseType, limit)
}

// --- Badcases Pool & Idempotent Promote ---

func (s *Service) QueryBadcases(ctx context.Context, filter entity.BadcaseFilter) (entity.BadcaseList, error) {
	if s == nil || s.store == nil {
		return entity.BadcaseList{}, entity.ErrUnavailable
	}
	if filter.Window == "" {
		filter.Window = entity.Window7D
	}
	if filter.Kind == "" {
		filter.Kind = entity.BadcaseKindAll
	}
	if filter.Limit <= 0 {
		filter.Limit = entity.DefaultBadcaseLimit
	}
	if filter.Limit > entity.MaxBadcaseLimit {
		return entity.BadcaseList{}, entity.ErrInvalidInput
	}
	filter.Reason = strings.TrimSpace(filter.Reason)
	if len(filter.Reason) > 64 {
		return entity.BadcaseList{}, entity.ErrInvalidInput
	}

	nowLocal := s.now().In(s.loc)
	todayStart := time.Date(nowLocal.Year(), nowLocal.Month(), nowLocal.Day(), 0, 0, 0, 0, s.loc)
	days := filter.Window.Days()
	startLocal := todayStart.AddDate(0, 0, -(days - 1))
	endLocal := todayStart.AddDate(0, 0, 1)
	rangeStart := startLocal.Format("2006-01-02")
	rangeEnd := todayStart.Format("2006-01-02")

	return s.store.QueryBadcases(ctx, filter, startLocal.UTC(), endLocal.UTC(), rangeStart, rangeEnd)
}

type PromoteBadcaseRequest struct {
	SourceRef        string
	Title            string
	Prompt           string
	DeepSearch       bool
	ExpectedKeywords []string
	Tags             []string
}

func (s *Service) PromoteBadcase(ctx context.Context, actorID int64, req PromoteBadcaseRequest) (entity.EvalCase, bool, error) {
	if s == nil || s.store == nil {
		return entity.EvalCase{}, false, entity.ErrUnavailable
	}
	sourceRef := strings.TrimSpace(req.SourceRef)
	if !entity.ValidSourceRef(sourceRef) {
		return entity.EvalCase{}, false, entity.ErrInvalidInput
	}
	prompt := strings.TrimSpace(req.Prompt)
	if prompt == "" || utf8.RuneCountInString(prompt) > entity.MaxPromptRunes {
		return entity.EvalCase{}, false, entity.ErrInvalidInput
	}
	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = entity.TruncateRunes("Badcase: "+prompt, entity.MaxTitleRunes)
	}
	caseKey := "badcase-" + strings.ReplaceAll(sourceRef, ":", "-")
	tags := append([]string{"badcase"}, req.Tags...)
	item, err := entity.ValidateAndNormalizeCase(entity.EvalCase{
		CaseKey:   caseKey,
		Title:     title,
		CaseType:  entity.CaseTypeAssistantE2E,
		Source:    entity.CaseSourceBadcase,
		SourceRef: sourceRef,
		Input: entity.EvalCaseInput{
			Prompt:     prompt,
			DeepSearch: req.DeepSearch,
		},
		Expected: entity.EvalCaseExpected{
			ExpectedKeywords: req.ExpectedKeywords,
		},
		Tags:      tags,
		CreatedBy: actorID,
	})
	if err != nil {
		return entity.EvalCase{}, false, err
	}
	return s.store.PromoteBadcase(ctx, item)
}

// --- Offline Suite Run ---

func (s *Service) RunOfflineSuite(ctx context.Context, actorID int64, label string) (entity.EvalRun, error) {
	if s == nil || s.store == nil || s.offline == nil {
		return entity.EvalRun{}, entity.ErrUnavailable
	}
	label = strings.TrimSpace(label)
	if label == "" {
		label = "离线确定性回放基线"
	}
	if utf8.RuneCountInString(label) > entity.MaxLabelRunes {
		return entity.EvalRun{}, entity.ErrInvalidInput
	}

	started := s.now()
	res, err := s.offline.RunOffline(ctx)
	if err != nil {
		return entity.EvalRun{}, err
	}

	run, err := s.store.CreateRun(ctx, entity.EvalRun{
		RunType:     entity.RunTypeOfflineSuite,
		Status:      entity.RunStatusRunning,
		Label:       label,
		GitSHA:      s.cfg.GitSHA,
		ModelName:   "deterministic-offline",
		EnableJudge: false,
		TotalCases:  res.TotalCases,
		PassedCases: res.PassedCases,
		PassRate:    res.PassRate,
		Summary:     map[string]any{},
		CreatedBy:   actorID,
	})
	if err != nil {
		return entity.EvalRun{}, err
	}

	items := make([]entity.EvalRunItem, 0, len(res.Items))
	for _, it := range res.Items {
		saved, appendErr := s.store.AppendRunItem(ctx, entity.EvalRunItem{
			RunID:         run.ID,
			CaseKey:       it.CaseKey,
			CaseType:      it.Category,
			Title:         it.CaseKey,
			Passed:        it.Passed,
			LatencyMS:     0,
			Metrics:       map[string]any{"category": it.Category},
			OutputPreview: entity.TruncateRunes(it.ErrorNote, entity.MaxOutputPreviewRunes),
			ErrorClass:    it.ErrorClass,
		})
		if appendErr != nil {
			run.Status = entity.RunStatusFailed
			run.Summary = map[string]any{"error": "item_persist_failed"}
			_, _ = s.store.FinishRun(context.WithoutCancel(ctx), run)
			return entity.EvalRun{}, appendErr
		}
		items = append(items, saved)
	}

	summary := res.Summary
	if summary == nil {
		summary = map[string]any{}
	}
	summary["datasetVersion"] = res.DatasetVersion
	summary["durationMs"] = s.now().Sub(started).Milliseconds()
	summary["passed"] = res.Passed

	run.Status = entity.RunStatusCompleted
	run.TotalCases = res.TotalCases
	run.PassedCases = res.PassedCases
	run.PassRate = res.PassRate
	run.Summary = summary
	finished, err := s.store.FinishRun(ctx, run)
	if err != nil {
		return entity.EvalRun{}, err
	}
	finished.Items = items
	return finished, nil
}

// --- Bounded Live Single / Batch Eval ---

type LiveRunRequest struct {
	Mode        string // "single" | "batch"
	Label       string
	EnableJudge bool
	// Single ad-hoc probe fields (when CaseID == 0 and Mode == "single"):
	CaseID   int64
	CaseType entity.CaseType
	Title    string
	Input    entity.EvalCaseInput
	Expected entity.EvalCaseExpected
	// Batch selector fields (when Mode == "batch"):
	CaseIDs        []int64
	FilterCaseType entity.CaseType
}

func (s *Service) RunLive(ctx context.Context, actorID int64, req LiveRunRequest) (entity.EvalRun, error) {
	ctx = telemetry.WithAISource(ctx, aiusage.LiveEval)
	if s == nil || s.store == nil {
		return entity.EvalRun{}, entity.ErrUnavailable
	}
	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	if mode == "" {
		mode = "single"
	}
	if mode != "single" && mode != "batch" {
		return entity.EvalRun{}, entity.ErrInvalidInput
	}
	label := strings.TrimSpace(req.Label)
	if utf8.RuneCountInString(label) > entity.MaxLabelRunes {
		return entity.EvalRun{}, entity.ErrInvalidInput
	}

	// Build target case list BEFORE acquiring liveBusy so bad input returns 400 immediately.
	cases, runType, err := s.resolveLiveCases(ctx, mode, req)
	if err != nil {
		return entity.EvalRun{}, err
	}
	if len(cases) == 0 {
		return entity.EvalRun{}, entity.ErrInvalidInput
	}
	if len(cases) > entity.MaxLiveBatchCases {
		return entity.EvalRun{}, entity.ErrInvalidInput
	}
	deepCount := 0
	for _, c := range cases {
		if c.CaseType == entity.CaseTypeAssistantE2E && c.Input.DeepSearch {
			deepCount++
		}
	}
	if runType == entity.RunTypeLiveBatch && deepCount > entity.MaxDeepSearchBatchCases {
		return entity.EvalRun{}, entity.ErrInvalidInput
	}
	if label == "" {
		if runType == entity.RunTypeLiveSingle {
			label = entity.TruncateRunes("单次诊断 · "+cases[0].Title, entity.MaxLabelRunes)
		} else {
			label = fmt.Sprintf("批量实测（%d 题）", len(cases))
		}
	}

	// Single-active concurrency gate: reject parallel live evals with 409 Conflict
	// without inserting any dirty eval_run row.
	if !s.liveBusy.CompareAndSwap(false, true) {
		return entity.EvalRun{}, entity.ErrLiveRunBusy
	}
	defer s.liveBusy.Store(false)

	overallBudget := s.cfg.SingleOverallTimeout
	if runType == entity.RunTypeLiveBatch {
		overallBudget = s.cfg.BatchOverallTimeout
	}
	batchCtx, batchCancel := context.WithTimeout(ctx, overallBudget)
	defer batchCancel()

	run, err := s.store.CreateRun(ctx, entity.EvalRun{
		RunType:     runType,
		Status:      entity.RunStatusRunning,
		Label:       label,
		GitSHA:      s.cfg.GitSHA,
		ModelName:   s.cfg.ModelName,
		EnableJudge: req.EnableJudge,
		TotalCases:  len(cases),
		Summary:     map[string]any{},
		CreatedBy:   actorID,
	})
	if err != nil {
		return entity.EvalRun{}, err
	}

	var (
		items          = make([]entity.EvalRunItem, 0, len(cases))
		passedCount    int
		totalLatencyMS int64
		judgeSum       float64
		judgeCount     int
		detectedModel  = s.cfg.ModelName
		finalStatus    = entity.RunStatusCompleted
		summaryErr     = ""
	)

	for _, tc := range cases {
		if ctx.Err() != nil {
			finalStatus = entity.RunStatusCancelled
			summaryErr = "client_cancelled"
			break
		}
		if batchCtx.Err() != nil {
			finalStatus = entity.RunStatusFailed
			summaryErr = "batch_timeout"
			break
		}

		item, itemModel := s.executeLiveCase(batchCtx, run.ID, tc, req.EnableJudge)
		if itemModel != "" {
			detectedModel = itemModel
		}

		// Check if client disconnected or overall batch deadline elapsed during this item.
		if ctx.Err() != nil {
			finalStatus = entity.RunStatusCancelled
			summaryErr = "client_cancelled"
			if item.ErrorClass != "cancelled" {
				persistCtx, cancelPersist := context.WithTimeout(context.WithoutCancel(ctx), defaultPersistTimeout)
				if saved, saveErr := s.store.AppendRunItem(persistCtx, item); saveErr == nil {
					items = append(items, saved)
					totalLatencyMS += saved.LatencyMS
					if saved.Passed {
						passedCount++
					}
					if saved.Judge != nil && saved.Judge.Error == "" && saved.Judge.Average > 0 {
						judgeSum += saved.Judge.Average
						judgeCount++
					}
				}
				cancelPersist()
			}
			break
		}

		persistCtx, cancelPersist := context.WithTimeout(context.WithoutCancel(ctx), defaultPersistTimeout)
		saved, saveErr := s.store.AppendRunItem(persistCtx, item)
		cancelPersist()
		if saveErr != nil {
			finalStatus = entity.RunStatusFailed
			summaryErr = "persist_error"
			break
		}
		items = append(items, saved)
		totalLatencyMS += saved.LatencyMS
		if saved.Passed {
			passedCount++
		}
		if saved.Judge != nil && saved.Judge.Error == "" && saved.Judge.Average > 0 {
			judgeSum += saved.Judge.Average
			judgeCount++
		}

		if batchCtx.Err() != nil {
			finalStatus = entity.RunStatusFailed
			summaryErr = "batch_timeout"
			break
		}
	}

	completedTotal := len(items)
	passRate := 0.0
	if completedTotal > 0 {
		passRate = float64(passedCount) / float64(completedTotal)
	}
	avgLatency := 0.0
	if completedTotal > 0 {
		avgLatency = float64(totalLatencyMS) / float64(completedTotal)
	}
	summary := map[string]any{
		"plannedCases":   len(cases),
		"completedCases": completedTotal,
		"avgLatencyMs":   math.Round(avgLatency*10) / 10,
	}
	if judgeCount > 0 {
		summary["judgeAvg"] = math.Round((judgeSum/float64(judgeCount))*100) / 100
		summary["judgeScoredCases"] = judgeCount
	}
	if summaryErr != "" {
		summary["error"] = summaryErr
	}

	run.Status = finalStatus
	run.ModelName = detectedModel
	run.TotalCases = completedTotal
	run.PassedCases = passedCount
	run.PassRate = passRate
	run.Summary = summary

	finishCtx, cancelFinish := context.WithTimeout(context.WithoutCancel(ctx), defaultPersistTimeout)
	defer cancelFinish()
	finished, err := s.store.FinishRun(finishCtx, run)
	if err != nil {
		return entity.EvalRun{}, err
	}
	finished.Items = items
	if finalStatus == entity.RunStatusCancelled && ctx.Err() != nil {
		return finished, ctx.Err()
	}
	return finished, nil
}

func (s *Service) resolveLiveCases(ctx context.Context, mode string, req LiveRunRequest) ([]entity.EvalCase, entity.RunType, error) {
	if mode == "single" {
		if req.CaseID > 0 {
			c, err := s.store.GetCase(ctx, req.CaseID)
			if err != nil {
				return nil, "", err
			}
			return []entity.EvalCase{c}, entity.RunTypeLiveSingle, nil
		}
		in, err := entity.ValidateAndNormalizeCaseInput(req.CaseType, req.Input)
		if err != nil {
			return nil, "", err
		}
		exp, err := entity.ValidateAndNormalizeExpected(req.Expected)
		if err != nil {
			return nil, "", err
		}
		title := strings.TrimSpace(req.Title)
		if title == "" {
			switch req.CaseType {
			case entity.CaseTypeWebExtract:
				title = entity.TruncateRunes(in.URL, entity.MaxTitleRunes)
			case entity.CaseTypePreferenceExtract:
				title = entity.TruncateRunes(in.DialogText, entity.MaxTitleRunes)
			default:
				title = entity.TruncateRunes(in.Prompt, entity.MaxTitleRunes)
			}
		}
		return []entity.EvalCase{{
			CaseKey:  "adhoc-" + string(req.CaseType),
			Title:    title,
			CaseType: req.CaseType,
			Input:    in,
			Expected: exp,
		}}, entity.RunTypeLiveSingle, nil
	}

	// Batch mode.
	if len(req.CaseIDs) > entity.MaxLiveBatchCases {
		return nil, "", entity.ErrInvalidInput
	}
	if len(req.CaseIDs) > 0 {
		seen := make(map[int64]bool, len(req.CaseIDs))
		ids := make([]int64, 0, len(req.CaseIDs))
		for _, id := range req.CaseIDs {
			if id <= 0 {
				return nil, "", entity.ErrInvalidInput
			}
			if !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
		cases, err := s.store.GetCasesByIDs(ctx, ids)
		if err != nil {
			return nil, "", err
		}
		if len(cases) == 0 {
			return nil, "", entity.ErrNotFound
		}
		return cases, entity.RunTypeLiveBatch, nil
	}
	if req.FilterCaseType != "" && !req.FilterCaseType.Valid() {
		return nil, "", entity.ErrInvalidInput
	}
	cases, err := s.store.ListCases(ctx, req.FilterCaseType, entity.MaxLiveBatchCases)
	if err != nil {
		return nil, "", err
	}
	if len(cases) == 0 {
		return nil, "", entity.ErrNotFound
	}
	return cases, entity.RunTypeLiveBatch, nil
}

func (s *Service) executeLiveCase(ctx context.Context, runID int64, tc entity.EvalCase, enableJudge bool) (entity.EvalRunItem, string) {
	started := s.now()
	var caseIDPtr *int64
	if tc.ID > 0 {
		id := tc.ID
		caseIDPtr = &id
	}
	item := entity.EvalRunItem{
		RunID:    runID,
		CaseID:   caseIDPtr,
		CaseKey:  tc.CaseKey,
		CaseType: string(tc.CaseType),
		Title:    tc.Title,
		Metrics:  map[string]any{},
	}

	var (
		judgeQuestion string
		judgeOutput   string
		judgeRefNotes string
		detectedModel string
	)

	switch tc.CaseType {
	case entity.CaseTypeAssistantE2E:
		judgeQuestion = tc.Input.Prompt
		if s.assistant == nil {
			item.ErrorClass = "dependency_unavailable"
			break
		}
		timeout := s.cfg.AssistantTimeout
		if tc.Input.DeepSearch {
			timeout = s.cfg.DeepSearchTimeout
		}
		cCtx, cancel := context.WithTimeout(ctx, timeout)
		out, err := s.assistant.RunAssistant(cCtx, tc.Input.Prompt, tc.Input.DeepSearch)
		cancel()
		if err != nil {
			item.ErrorClass = telemetry.ErrorClass(err)
			break
		}
		detectedModel = out.Model
		judgeOutput = out.Text
		item.OutputPreview = entity.TruncateRunes(out.Text, entity.MaxOutputPreviewRunes)

		tierMatch := tc.Expected.ExpectedTier == "" || strings.EqualFold(tc.Expected.ExpectedTier, out.Tier)
		skillMatch := tc.Expected.ExpectedSkill == "" || strings.EqualFold(tc.Expected.ExpectedSkill, out.SkillID)
		routeMatch := tc.Expected.ExpectedRoute == "" || strings.EqualFold(tc.Expected.ExpectedRoute, out.Route)
		kwCoverage := computeKeywordCoverage(out.Text, tc.Expected.ExpectedKeywords)
		forbiddenHitCount := countMatchedKeywords(out.Text, tc.Expected.ForbiddenKeywords)
		citationApplicable := out.CitableEvidenceCount > 0
		citationValid := true
		if citationApplicable {
			if out.CitationCount > 0 {
				citationValid = out.ValidCitationCount == out.CitationCount
			} else {
				// Internal evidence (catalog/forum/lightrag) is never cited inline.
				// Only exempt 0 external citations when T3_PLANNING was served with local catalog matches.
				citationValid = strings.EqualFold(out.Tier, "T3_PLANNING") && out.SourceCounts["catalog"] > 0 && out.ValidCitationCount == out.CitationCount
			}
		}
		answerChars := utf8.RuneCountInString(strings.TrimSpace(out.Text))
		minCharsOK := tc.Expected.MinChars == 0 || answerChars >= tc.Expected.MinChars

		item.Metrics = map[string]any{
			"tier":                 out.Tier,
			"skillId":              out.SkillID,
			"route":                out.Route,
			"model":                out.Model,
			"deepSearch":           tc.Input.DeepSearch,
			"tierMatch":            tierMatch,
			"skillMatch":           skillMatch,
			"routeMatch":           routeMatch,
			"evidenceCount":        out.EvidenceCount,
			"citableEvidenceCount": out.CitableEvidenceCount,
			"sourceCounts":         out.SourceCounts,
			"citationApplicable":   citationApplicable,
			"citationCount":        out.CitationCount,
			"validCitationCount":   out.ValidCitationCount,
			"citationValid":        citationValid,
			"keywordCoverage":      kwCoverage,
			"forbiddenHitCount":    forbiddenHitCount,
			"answerChars":          answerChars,
			"degraded":             out.Degraded,
			"degradeReasons":       out.DegradeReasons,
			"progressSteps":        out.ProgressSteps,
			"modelCalls":           out.ModelCalls,
			"toolCalls":            out.ToolCalls,
			"delegations":          out.Delegations,
		}
		item.Passed = answerChars > 0 && minCharsOK && tierMatch && skillMatch && routeMatch && citationValid && kwCoverage >= 1.0 && forbiddenHitCount == 0

	case entity.CaseTypeKBRecall:
		judgeQuestion = tc.Input.Prompt
		if s.knowledge == nil {
			item.ErrorClass = "dependency_unavailable"
			break
		}
		cCtx, cancel := context.WithTimeout(ctx, s.cfg.KBRecallTimeout)
		out, err := s.knowledge.SearchKnowledge(cCtx, tc.Input.Prompt, tc.Input.KBMode, tc.Input.GameCode, tc.Input.RegionCode, tc.Input.KBLimit)
		cancel()
		if err != nil {
			item.ErrorClass = telemetry.ErrorClass(err)
			break
		}
		var combined strings.Builder
		previews := make([]map[string]any, 0, len(out.Items))
		wantGame := strings.ToLower(strings.TrimSpace(tc.Input.GameCode))
		crossGameLeakCount := 0
		for _, chunk := range out.Items {
			if name := strings.TrimSpace(chunk.Attributes["name"]); name != "" {
				combined.WriteString(name)
				combined.WriteString(": ")
			} else if src := strings.TrimSpace(chunk.Attributes["source"]); src != "" {
				tgt := strings.TrimSpace(chunk.Attributes["target"])
				combined.WriteString(src)
				if tgt != "" {
					combined.WriteString(" -> ")
					combined.WriteString(tgt)
				}
				combined.WriteString(": ")
			}
			combined.WriteString(chunk.Text)
			combined.WriteByte('\n')

			if wantGame != "" {
				leaked := knowledgeentity.SourceKeyConflictsGame(chunk.SourceKey, wantGame)
				if !leaked {
					_, _, envGame := knowledgeentity.ParseEnvelopeMetadata(chunk.Text)
					if envGame != "" && !strings.EqualFold(envGame, wantGame) {
						leaked = true
					}
				}
				if leaked {
					crossGameLeakCount++
				}
			}

			preview := map[string]any{
				"kind":      chunk.Kind,
				"sourceKey": chunk.SourceKey,
				"snippet":   entity.TruncateRunes(chunk.Text, 400),
			}
			if len(chunk.Attributes) > 0 {
				preview["attributes"] = chunk.Attributes
			}
			previews = append(previews, preview)
		}
		combinedText := combined.String()
		judgeOutput = combinedText
		item.OutputPreview = entity.TruncateRunes(combinedText, entity.MaxOutputPreviewRunes)

		kwCoverage := computeKeywordCoverage(combinedText, tc.Expected.ExpectedKeywords)
		entityRecall := computeKeywordCoverage(combinedText, tc.Expected.ExpectedEntities)
		mrr := computeKBRecallMRR(out.Items, tc.Expected.ExpectedEntities, tc.Expected.ExpectedKeywords)
		forbiddenHitCount := countMatchedKeywords(combinedText, tc.Expected.ForbiddenKeywords)
		cleanlinessRate := 0.0
		if len(out.Items) > 0 {
			cleanlinessRate = math.Round((1.0-float64(crossGameLeakCount)/float64(len(out.Items)))*1000) / 1000
		}
		graphSignalCount := out.KindCounts["entity"] + out.KindCounts["relationship"]
		minHits := tc.Expected.MinHits
		if minHits <= 0 {
			minHits = 1
		}
		item.Metrics = map[string]any{
			"mode":               out.Mode,
			"hitCount":           len(out.Items),
			"kindCounts":         out.KindCounts,
			"uniqueSources":      out.UniqueSources,
			"keywordCoverage":    kwCoverage,
			"entityRecall":       entityRecall,
			"mrr":                mrr,
			"crossGameLeakCount": crossGameLeakCount,
			"cleanlinessRate":    cleanlinessRate,
			"forbiddenHitCount":  forbiddenHitCount,
			"graphSignalCount":   graphSignalCount,
			"items":              previews,
		}
		item.Passed = len(out.Items) >= minHits && kwCoverage >= 1.0 && entityRecall >= 0.8 && crossGameLeakCount == 0 && forbiddenHitCount == 0

	case entity.CaseTypeWebExtract:
		judgeQuestion = tc.Input.ExtractQuery
		if judgeQuestion == "" {
			judgeQuestion = tc.Input.URL
		}
		if s.webFetch == nil {
			item.ErrorClass = "dependency_unavailable"
			break
		}
		cCtx, cancel := context.WithTimeout(ctx, s.cfg.WebExtractTimeout)
		fetched, err := s.webFetch.FetchPage(cCtx, tc.Input.URL)
		cancel()
		if err != nil {
			errClass := fetched.ErrorClass
			if errClass == "" {
				errClass = telemetry.ErrorClass(err)
			}
			item.ErrorClass = errClass
			metrics := map[string]any{
				"url":         tc.Input.URL,
				"ssrfBlocked": fetched.SSRFBlocked,
				"emptyShell":  fetched.EmptyShell,
				"provider":    fetched.Provider,
			}
			if tc.Expected.ExpectedErrorClass != "" {
				matched := strings.EqualFold(errClass, tc.Expected.ExpectedErrorClass)
				metrics["expectedErrorMatched"] = matched
				item.Passed = matched
			}
			item.Metrics = metrics
			break
		}
		mdChars := utf8.RuneCountInString(strings.TrimSpace(fetched.Markdown))
		effectiveText := fetched.Markdown
		metrics := map[string]any{
			"url":           fetched.URL,
			"title":         fetched.Title,
			"provider":      fetched.Provider,
			"markdownChars": mdChars,
			"truncated":     fetched.Truncated,
			"ssrfBlocked":   false,
			"emptyShell":    false,
		}
		if tc.Input.ExtractQuery != "" && s.pageExt != nil && mdChars > 0 {
			eCtx, eCancel := context.WithTimeout(ctx, s.cfg.PageExtractTimeout)
			extracted, extErr := s.pageExt.ExtractRelevant(eCtx, tc.Input.ExtractQuery, fetched.Title, fetched.Markdown, 2500)
			eCancel()
			if extErr != nil {
				metrics["extractError"] = telemetry.ErrorClass(extErr)
			} else if strings.TrimSpace(extracted) != "" {
				extChars := utf8.RuneCountInString(strings.TrimSpace(extracted))
				metrics["extractedChars"] = extChars
				metrics["compressionRatio"] = math.Round((float64(extChars)/float64(mdChars))*1000) / 1000
				effectiveText = extracted
			}
		}
		judgeOutput = effectiveText
		item.OutputPreview = entity.TruncateRunes(effectiveText, entity.MaxOutputPreviewRunes)
		kwCoverage := computeKeywordCoverage(effectiveText, tc.Expected.ExpectedKeywords)
		metrics["keywordCoverage"] = kwCoverage
		minChars := tc.Expected.MinChars
		if minChars <= 0 {
			minChars = 120
		}
		item.Metrics = metrics
		if tc.Expected.ExpectedErrorClass != "" {
			metrics["expectedErrorMatched"] = false
			item.Passed = false
		} else {
			item.Passed = utf8.RuneCountInString(strings.TrimSpace(effectiveText)) >= minChars && kwCoverage >= 1.0
		}

	case entity.CaseTypePreferenceExtract:
		judgeQuestion = tc.Input.DialogText
		if s.prefExt == nil {
			item.ErrorClass = "dependency_unavailable"
			break
		}
		cCtx, cancel := context.WithTimeout(ctx, s.cfg.PrefExtractTimeout)
		delta, err := s.prefExt.ExtractPreferences(cCtx, tc.Input.PriorGenres, tc.Input.Summary, tc.Input.DialogText)
		cancel()
		if err != nil {
			item.ErrorClass = telemetry.ErrorClass(err)
			break
		}
		genreP, genreR := computeSetMetrics(tc.Expected.ExpectedGenres, delta.AddGenres)
		removeGenreP, removeGenreR := computeSetMetrics(tc.Expected.ExpectedRemoveGenres, delta.RemoveGenres)
		platP, platR := computeSetMetrics(tc.Expected.ExpectedPlatforms, delta.AddPlatforms)
		disP, disR := computeSetMetrics(tc.Expected.ExpectedDisliked, delta.AddDisliked)
		overallPrecision := computeOverallPreferencePrecision(tc.Expected, delta)

		preview := fmt.Sprintf("addGenres=%v removeGenres=%v addPlatforms=%v removePlatforms=%v addDisliked=%v removeDisliked=%v",
			delta.AddGenres, delta.RemoveGenres, delta.AddPlatforms, delta.RemovePlatforms, delta.AddDisliked, delta.RemoveDisliked)
		judgeOutput = preview
		item.OutputPreview = entity.TruncateRunes(preview, entity.MaxOutputPreviewRunes)
		noDelta := len(delta.AddGenres) == 0 && len(delta.RemoveGenres) == 0 &&
			len(delta.AddPlatforms) == 0 && len(delta.RemovePlatforms) == 0 &&
			len(delta.AddDisliked) == 0 && len(delta.RemoveDisliked) == 0
		item.Metrics = map[string]any{
			"delta":                delta,
			"genrePrecision":       genreP,
			"genreRecall":          genreR,
			"removeGenrePrecision": removeGenreP,
			"removeGenreRecall":    removeGenreR,
			"platformPrecision":    platP,
			"platformRecall":       platR,
			"dislikedPrecision":    disP,
			"dislikedRecall":       disR,
			"overallPrecision":     overallPrecision,
			"noDeltaPassed":        noDelta,
		}
		if tc.Expected.ExpectNoDelta {
			item.Passed = noDelta
		} else {
			precisionOK := tc.Expected.MinPrecision <= 0 || overallPrecision >= tc.Expected.MinPrecision
			item.Passed = genreR >= 1.0 && removeGenreR >= 1.0 && platR >= 1.0 && disR >= 1.0 && precisionOK
		}
	}

	// Optional LLM-as-a-Judge: skipped on empty primary output; failures record
	// judgeError without blocking or overriding primary deterministic metrics.
	if enableJudge && strings.TrimSpace(judgeOutput) != "" && ctx.Err() == nil {
		if s.judge == nil {
			item.Judge = &entity.JudgeScore{Error: "dependency_unavailable"}
		} else {
			jCtx, jCancel := context.WithTimeout(ctx, s.cfg.JudgeTimeout)
			js, jErr := s.judge.Judge(jCtx, JudgeInput{
				CaseType:       tc.CaseType,
				Question:       judgeQuestion,
				Output:         judgeOutput,
				ReferenceNotes: judgeRefNotes,
			})
			jCancel()
			if jErr != nil {
				item.Judge = &entity.JudgeScore{Error: telemetry.ErrorClass(jErr)}
			} else {
				valid, vErr := entity.ValidateJudgeScores(js.Faithfulness, js.Relevance, js.Completeness, js.Rationale)
				if vErr != nil {
					item.Judge = &entity.JudgeScore{Error: "invalid_input"}
				} else {
					valid.Model = js.Model
					item.Judge = &valid
				}
			}
		}
	}

	item.LatencyMS = s.now().Sub(started).Milliseconds()
	return item, detectedModel
}

// --- Runs History & Cross-Run Comparison ---

func (s *Service) ListRuns(ctx context.Context, runType entity.RunType, limit int) ([]entity.EvalRun, error) {
	if s == nil || s.store == nil {
		return nil, entity.ErrUnavailable
	}
	if runType != "" && !runType.Valid() {
		return nil, entity.ErrInvalidInput
	}
	if limit <= 0 {
		limit = entity.DefaultRunListLimit
	}
	if limit > entity.MaxRunListLimit {
		return nil, entity.ErrInvalidInput
	}
	return s.store.ListRuns(ctx, runType, limit)
}

func (s *Service) GetRun(ctx context.Context, id int64) (entity.EvalRun, error) {
	if s == nil || s.store == nil {
		return entity.EvalRun{}, entity.ErrUnavailable
	}
	if id <= 0 {
		return entity.EvalRun{}, entity.ErrInvalidInput
	}
	return s.store.GetRun(ctx, id)
}

func (s *Service) CompareRuns(ctx context.Context, baseRunID, targetRunID int64) (entity.RunComparison, error) {
	if s == nil || s.store == nil {
		return entity.RunComparison{}, entity.ErrUnavailable
	}
	if baseRunID <= 0 || targetRunID <= 0 {
		return entity.RunComparison{}, entity.ErrInvalidInput
	}
	baseRun, err := s.store.GetRun(ctx, baseRunID)
	if err != nil {
		return entity.RunComparison{}, err
	}
	targetRun, err := s.store.GetRun(ctx, targetRunID)
	if err != nil {
		return entity.RunComparison{}, err
	}
	if baseRun.RunType != targetRun.RunType {
		return entity.RunComparison{}, entity.ErrInvalidInput
	}

	itemKey := func(it entity.EvalRunItem) string {
		if it.CaseID != nil && *it.CaseID > 0 {
			return fmt.Sprintf("case:%d", *it.CaseID)
		}
		if strings.TrimSpace(it.CaseKey) != "" {
			return "key:" + strings.TrimSpace(it.CaseKey)
		}
		return "title:" + strings.TrimSpace(it.Title)
	}

	baseMap := make(map[string]entity.EvalRunItem, len(baseRun.Items))
	order := make([]string, 0, len(baseRun.Items)+len(targetRun.Items))
	seenOrder := make(map[string]bool, len(baseRun.Items)+len(targetRun.Items))
	for _, it := range baseRun.Items {
		k := itemKey(it)
		baseMap[k] = it
		if !seenOrder[k] {
			seenOrder[k] = true
			order = append(order, k)
		}
	}
	targetMap := make(map[string]entity.EvalRunItem, len(targetRun.Items))
	for _, it := range targetRun.Items {
		k := itemKey(it)
		targetMap[k] = it
		if !seenOrder[k] {
			seenOrder[k] = true
			order = append(order, k)
		}
	}
	sort.Strings(order)

	comp := entity.RunComparison{
		BaseRun:           stripRunItems(baseRun),
		TargetRun:         stripRunItems(targetRun),
		PassRateDelta:     math.Round((targetRun.PassRate-baseRun.PassRate)*10000) / 10000,
		AvgLatencyMSDelta: math.Round((avgItemLatency(targetRun.Items)-avgItemLatency(baseRun.Items))*10) / 10,
		Items:             make([]entity.CompareItemDiff, 0, len(order)),
	}
	if baseJudge, okB := avgItemJudge(baseRun.Items); okB {
		if targetJudge, okT := avgItemJudge(targetRun.Items); okT {
			delta := math.Round((targetJudge-baseJudge)*100) / 100
			comp.JudgeAvgDelta = &delta
		}
	}

	for _, k := range order {
		bItem, inBase := baseMap[k]
		tItem, inTarget := targetMap[k]
		diff := entity.CompareItemDiff{MatchKey: k}
		switch {
		case inBase && inTarget:
			diff.CaseKey = tItem.CaseKey
			diff.Title = tItem.Title
			diff.CaseType = tItem.CaseType
			bp, tp := bItem.Passed, tItem.Passed
			bl, tl := bItem.LatencyMS, tItem.LatencyMS
			diff.BasePassed = &bp
			diff.TargetPassed = &tp
			diff.BaseLatencyMS = &bl
			diff.TargetLatency = &tl
			if bItem.Judge != nil && bItem.Judge.Error == "" && bItem.Judge.Average > 0 {
				v := bItem.Judge.Average
				diff.BaseJudgeAvg = &v
			}
			if tItem.Judge != nil && tItem.Judge.Error == "" && tItem.Judge.Average > 0 {
				v := tItem.Judge.Average
				diff.TargetJudge = &v
			}
			switch {
			case bp && !tp:
				diff.Status = entity.CompareRegressed
				comp.RegressedCount++
			case !bp && tp:
				diff.Status = entity.CompareImproved
				comp.ImprovedCount++
			default:
				diff.Status = entity.CompareUnchanged
				comp.UnchangedCount++
			}
		case !inBase && inTarget:
			diff.CaseKey = tItem.CaseKey
			diff.Title = tItem.Title
			diff.CaseType = tItem.CaseType
			tp, tl := tItem.Passed, tItem.LatencyMS
			diff.TargetPassed = &tp
			diff.TargetLatency = &tl
			diff.Status = entity.CompareAdded
			comp.AddedCount++
		default:
			diff.CaseKey = bItem.CaseKey
			diff.Title = bItem.Title
			diff.CaseType = bItem.CaseType
			bp, bl := bItem.Passed, bItem.LatencyMS
			diff.BasePassed = &bp
			diff.BaseLatencyMS = &bl
			diff.Status = entity.CompareRemoved
			comp.RemovedCount++
		}
		comp.Items = append(comp.Items, diff)
	}
	return comp, nil
}

func stripRunItems(r entity.EvalRun) entity.EvalRun {
	r.Items = nil
	return r
}

func avgItemLatency(items []entity.EvalRunItem) float64 {
	if len(items) == 0 {
		return 0
	}
	var sum int64
	for _, it := range items {
		sum += it.LatencyMS
	}
	return float64(sum) / float64(len(items))
}

func avgItemJudge(items []entity.EvalRunItem) (float64, bool) {
	var sum float64
	var cnt int
	for _, it := range items {
		if it.Judge != nil && it.Judge.Error == "" && it.Judge.Average > 0 {
			sum += it.Judge.Average
			cnt++
		}
	}
	if cnt == 0 {
		return 0, false
	}
	return sum / float64(cnt), true
}

func computeKeywordCoverage(text string, keywords []string) float64 {
	if len(keywords) == 0 {
		return 1.0
	}
	matched := countMatchedKeywords(text, keywords)
	return math.Round((float64(matched)/float64(len(keywords)))*1000) / 1000
}

func countMatchedKeywords(text string, keywords []string) int {
	if len(keywords) == 0 {
		return 0
	}
	lower := strings.ToLower(text)
	matched := 0
	for _, kw := range keywords {
		trimmed := strings.ToLower(strings.TrimSpace(kw))
		if trimmed != "" && strings.Contains(lower, trimmed) {
			matched++
		}
	}
	return matched
}

func computeKBRecallMRR(items []KBSearchItem, expectedEntities, expectedKeywords []string) float64 {
	rawTargets := expectedEntities
	if len(rawTargets) == 0 {
		rawTargets = expectedKeywords
	}
	targets := make([]string, 0, len(rawTargets))
	for _, raw := range rawTargets {
		if trimmed := strings.ToLower(strings.TrimSpace(raw)); trimmed != "" {
			targets = append(targets, trimmed)
		}
	}
	if len(targets) == 0 || len(items) == 0 {
		return 0
	}
	for i, chunk := range items {
		var sb strings.Builder
		if name := strings.TrimSpace(chunk.Attributes["name"]); name != "" {
			sb.WriteString(name)
			sb.WriteString(": ")
		} else if src := strings.TrimSpace(chunk.Attributes["source"]); src != "" {
			tgt := strings.TrimSpace(chunk.Attributes["target"])
			sb.WriteString(src)
			if tgt != "" {
				sb.WriteString(" -> ")
				sb.WriteString(tgt)
			}
			sb.WriteString(": ")
		}
		sb.WriteString(chunk.Text)
		lower := strings.ToLower(sb.String())
		for _, t := range targets {
			if strings.Contains(lower, t) {
				return math.Round((1.0/float64(i+1))*1000) / 1000
			}
		}
	}
	return 0
}

func normalizeLowerSet(values []string) map[string]bool {
	set := make(map[string]bool, len(values))
	for _, v := range values {
		if t := strings.ToLower(strings.TrimSpace(v)); t != "" {
			set[t] = true
		}
	}
	return set
}

func computeSetMetrics(expected, actual []string) (precision, recall float64) {
	expSet := normalizeLowerSet(expected)
	actSet := normalizeLowerSet(actual)
	if len(expSet) == 0 {
		if len(actSet) == 0 {
			return 1.0, 1.0
		}
		return 0.0, 1.0
	}
	hits := 0
	for k := range expSet {
		if actSet[k] {
			hits++
		}
	}
	recall = math.Round((float64(hits)/float64(len(expSet)))*1000) / 1000
	if len(actSet) == 0 {
		precision = 0
	} else {
		precision = math.Round((float64(hits)/float64(len(actSet)))*1000) / 1000
	}
	return precision, recall
}

// computeOverallPreferencePrecision computes 6-dimension micro-averaged
// precision across all PreferenceDeltaOutput fields (AddGenres, RemoveGenres,
// AddPlatforms, RemovePlatforms, AddDisliked, RemoveDisliked). RemovePlatforms
// and RemoveDisliked expect empty sets so any hallucinated emission counts
// against precision.
func computeOverallPreferencePrecision(exp entity.EvalCaseExpected, delta PreferenceDeltaOutput) float64 {
	dims := []struct {
		expected []string
		actual   []string
	}{
		{exp.ExpectedGenres, delta.AddGenres},
		{exp.ExpectedRemoveGenres, delta.RemoveGenres},
		{exp.ExpectedPlatforms, delta.AddPlatforms},
		{nil, delta.RemovePlatforms},
		{exp.ExpectedDisliked, delta.AddDisliked},
		{nil, delta.RemoveDisliked},
	}
	totalExpected := 0
	totalActual := 0
	totalHits := 0
	for _, d := range dims {
		expSet := normalizeLowerSet(d.expected)
		actSet := normalizeLowerSet(d.actual)
		totalExpected += len(expSet)
		totalActual += len(actSet)
		for k := range actSet {
			if expSet[k] {
				totalHits++
			}
		}
	}
	if totalExpected == 0 && totalActual == 0 {
		return 1.0
	}
	if totalActual == 0 {
		return 0.0
	}
	return math.Round((float64(totalHits)/float64(totalActual))*1000) / 1000
}

func generateCaseKey(prefix string) string {
	var buf [6]byte
	_, _ = rand.Read(buf[:])
	clean := strings.ReplaceAll(strings.TrimSpace(prefix), "_", "-")
	if clean == "" {
		clean = "eval"
	}
	return clean + "-" + hex.EncodeToString(buf[:])
}

var _ = errors.Is
