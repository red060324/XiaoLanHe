package entity

import (
	"encoding/json"
	"errors"
	"math"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

var (
	ErrInvalidInput = errors.New("invalid admin eval input")
	ErrNotFound     = errors.New("admin eval resource not found")
	ErrConflict     = errors.New("admin eval resource conflict")
	ErrLiveRunBusy  = errors.New("another live eval run is already in progress")
	ErrUnavailable  = errors.New("admin eval dependency unavailable")
)

type CaseType string

const (
	CaseTypeAssistantE2E      CaseType = "assistant_e2e"
	CaseTypeKBRecall          CaseType = "kb_recall"
	CaseTypeWebExtract        CaseType = "web_extract"
	CaseTypePreferenceExtract CaseType = "preference_extract"
)

func (t CaseType) Valid() bool {
	switch t {
	case CaseTypeAssistantE2E, CaseTypeKBRecall, CaseTypeWebExtract, CaseTypePreferenceExtract:
		return true
	default:
		return false
	}
}

type CaseSource string

const (
	CaseSourceManual  CaseSource = "manual"
	CaseSourceBadcase CaseSource = "badcase"
	CaseSourceSeed    CaseSource = "seed"
)

func (s CaseSource) Valid() bool {
	switch s {
	case CaseSourceManual, CaseSourceBadcase, CaseSourceSeed:
		return true
	default:
		return false
	}
}

type RunType string

const (
	RunTypeOfflineSuite RunType = "offline_suite"
	RunTypeLiveBatch    RunType = "live_batch"
	RunTypeLiveSingle   RunType = "live_single"
)

func (r RunType) Valid() bool {
	switch r {
	case RunTypeOfflineSuite, RunTypeLiveBatch, RunTypeLiveSingle:
		return true
	default:
		return false
	}
}

type RunStatus string

const (
	RunStatusRunning   RunStatus = "running"
	RunStatusCompleted RunStatus = "completed"
	RunStatusFailed    RunStatus = "failed"
	RunStatusCancelled RunStatus = "cancelled"
)

type BadcaseWindow string

const (
	WindowToday BadcaseWindow = "today"
	Window7D    BadcaseWindow = "7d"
	Window30D   BadcaseWindow = "30d"
)

func ParseWindow(raw string) (BadcaseWindow, error) {
	switch BadcaseWindow(strings.ToLower(strings.TrimSpace(raw))) {
	case "", Window7D:
		return Window7D, nil
	case WindowToday:
		return WindowToday, nil
	case Window30D:
		return Window30D, nil
	default:
		return "", ErrInvalidInput
	}
}

func (w BadcaseWindow) Days() int {
	switch w {
	case WindowToday:
		return 1
	case Window30D:
		return 30
	default:
		return 7
	}
}

type BadcaseKind string

const (
	BadcaseKindAll        BadcaseKind = "all"
	BadcaseKindThumbsDown BadcaseKind = "thumbs_down"
	BadcaseKindDegraded   BadcaseKind = "degraded"
)

func ParseBadcaseKind(raw string) (BadcaseKind, error) {
	switch BadcaseKind(strings.ToLower(strings.TrimSpace(raw))) {
	case "", BadcaseKindAll:
		return BadcaseKindAll, nil
	case BadcaseKindThumbsDown:
		return BadcaseKindThumbsDown, nil
	case BadcaseKindDegraded:
		return BadcaseKindDegraded, nil
	default:
		return "", ErrInvalidInput
	}
}

const (
	MaxTitleRunes           = 160
	MaxLabelRunes           = 120
	MaxCaseKeyLen           = 128
	MaxPromptRunes          = 1000
	MaxKBQueryRunes         = 100
	MaxURLBytes             = 2048
	MaxExtractQueryRunes    = 200
	MaxDialogTextRunes      = 4000
	MaxExpectedKeywords     = 20
	MaxKeywordRunes         = 64
	MaxTags                 = 12
	MaxTagRunes             = 32
	MaxOutputPreviewRunes   = 4000
	MaxJudgeRationaleRunes  = 300
	MaxBadcasePromptRunes   = 400
	MaxBadcaseAnswerRunes   = 600
	MaxLiveBatchCases       = 10
	MaxDeepSearchBatchCases = 3

	DefaultCaseListLimit = 50
	MaxCaseListLimit     = 100
	DefaultRunListLimit  = 20
	MaxRunListLimit      = 50
	DefaultBadcaseLimit  = 20
	MaxBadcaseLimit      = 50

	MaxInputJSONBytes    = 16384
	MaxExpectedJSONBytes = 8192
	MaxTagsJSONBytes     = 2048
	MaxSummaryJSONBytes  = 32768
	MaxMetricsJSONBytes  = 16384
	MaxJudgeJSONBytes    = 4096
)

var (
	caseKeyPattern   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$`)
	sourceRefPattern = regexp.MustCompile(`^(feedback|degraded):[1-9][0-9]{0,19}$`)
	filterPattern    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,63}$`)
)

func ValidCaseKey(raw string) bool {
	return caseKeyPattern.MatchString(strings.TrimSpace(raw))
}

func ValidSourceRef(raw string) bool {
	return sourceRefPattern.MatchString(strings.TrimSpace(raw))
}

func ParseLimit(raw string, def, maxVal int) (int, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return def, nil
	}
	v, err := strconv.Atoi(trimmed)
	if err != nil || v < 1 || v > maxVal {
		return 0, ErrInvalidInput
	}
	return v, nil
}

func TruncateRunes(raw string, limit int) string {
	trimmed := strings.TrimSpace(raw)
	if limit <= 0 || utf8.RuneCountInString(trimmed) <= limit {
		return trimmed
	}
	runes := []rune(trimmed)
	if limit <= 1 {
		return string(runes[:limit])
	}
	return strings.TrimSpace(string(runes[:limit-1])) + "…"
}

func NormalizeStringList(values []string, maxItems, maxItemRunes int) ([]string, error) {
	if len(values) > maxItems {
		return nil, ErrInvalidInput
	}
	seen := make(map[string]bool, len(values))
	out := make([]string, 0, len(values))
	for _, raw := range values {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		if utf8.RuneCountInString(trimmed) > maxItemRunes {
			return nil, ErrInvalidInput
		}
		key := strings.ToLower(trimmed)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, trimmed)
	}
	return out, nil
}

type EvalCaseInput struct {
	Prompt       string   `json:"prompt,omitempty"`
	DeepSearch   bool     `json:"deepSearch,omitempty"`
	KBMode       string   `json:"kbMode,omitempty"`
	KBLimit      int      `json:"kbLimit,omitempty"`
	GameCode     string   `json:"gameCode,omitempty"`
	RegionCode   string   `json:"regionCode,omitempty"`
	URL          string   `json:"url,omitempty"`
	ExtractQuery string   `json:"extractQuery,omitempty"`
	DialogText   string   `json:"dialogText,omitempty"`
	Summary      string   `json:"summary,omitempty"`
	PriorGenres  []string `json:"priorGenres,omitempty"`
}

type EvalCaseExpected struct {
	ExpectedTier         string   `json:"expectedTier,omitempty"`
	ExpectedSkill        string   `json:"expectedSkill,omitempty"`
	ExpectedRoute        string   `json:"expectedRoute,omitempty"`
	ExpectedErrorClass   string   `json:"expectedErrorClass,omitempty"`
	ExpectNoDelta        bool     `json:"expectNoDelta,omitempty"`
	ExpectedKeywords     []string `json:"expectedKeywords,omitempty"`
	ExpectedEntities     []string `json:"expectedEntities,omitempty"`
	ForbiddenKeywords    []string `json:"forbiddenKeywords,omitempty"`
	MinHits              int      `json:"minHits,omitempty"`
	MinChars             int      `json:"minChars,omitempty"`
	ExpectedGenres       []string `json:"expectedGenres,omitempty"`
	ExpectedRemoveGenres []string `json:"expectedRemoveGenres,omitempty"`
	ExpectedPlatforms    []string `json:"expectedPlatforms,omitempty"`
	ExpectedDisliked     []string `json:"expectedDisliked,omitempty"`
	MinPrecision         float64  `json:"minPrecision,omitempty"`
}

type EvalCase struct {
	ID        int64            `json:"id"`
	CaseKey   string           `json:"caseKey"`
	Title     string           `json:"title"`
	CaseType  CaseType         `json:"caseType"`
	Source    CaseSource       `json:"source"`
	SourceRef string           `json:"sourceRef,omitempty"`
	Input     EvalCaseInput    `json:"input"`
	Expected  EvalCaseExpected `json:"expected"`
	Tags      []string         `json:"tags"`
	CreatedBy int64            `json:"createdBy,omitempty"`
	CreatedAt time.Time        `json:"createdAt"`
	UpdatedAt time.Time        `json:"updatedAt"`
}

func ValidateAndNormalizeCaseInput(caseType CaseType, in EvalCaseInput) (EvalCaseInput, error) {
	if !caseType.Valid() {
		return EvalCaseInput{}, ErrInvalidInput
	}
	in.Prompt = strings.TrimSpace(in.Prompt)
	in.KBMode = strings.ToLower(strings.TrimSpace(in.KBMode))
	in.GameCode = strings.TrimSpace(in.GameCode)
	in.RegionCode = strings.TrimSpace(in.RegionCode)
	in.URL = strings.TrimSpace(in.URL)
	in.ExtractQuery = strings.TrimSpace(in.ExtractQuery)
	in.DialogText = strings.TrimSpace(in.DialogText)
	in.Summary = strings.TrimSpace(in.Summary)

	switch caseType {
	case CaseTypeAssistantE2E:
		if in.Prompt == "" || utf8.RuneCountInString(in.Prompt) > MaxPromptRunes {
			return EvalCaseInput{}, ErrInvalidInput
		}
	case CaseTypeKBRecall:
		if in.Prompt == "" || utf8.RuneCountInString(in.Prompt) > MaxKBQueryRunes {
			return EvalCaseInput{}, ErrInvalidInput
		}
		if in.KBMode == "" {
			in.KBMode = "mix"
		}
		switch in.KBMode {
		case "mix", "hybrid", "local", "global":
		default:
			return EvalCaseInput{}, ErrInvalidInput
		}
		if in.KBLimit == 0 {
			in.KBLimit = 5
		}
		if in.KBLimit < 1 || in.KBLimit > 10 {
			return EvalCaseInput{}, ErrInvalidInput
		}
		if in.GameCode != "" && !filterPattern.MatchString(in.GameCode) {
			return EvalCaseInput{}, ErrInvalidInput
		}
		if in.RegionCode != "" && (len(in.RegionCode) > 32 || !filterPattern.MatchString(in.RegionCode)) {
			return EvalCaseInput{}, ErrInvalidInput
		}
	case CaseTypeWebExtract:
		if in.URL == "" || len(in.URL) > MaxURLBytes {
			return EvalCaseInput{}, ErrInvalidInput
		}
		parsed, err := url.Parse(in.URL)
		if err != nil || parsed == nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			return EvalCaseInput{}, ErrInvalidInput
		}
		if utf8.RuneCountInString(in.ExtractQuery) > MaxExtractQueryRunes {
			return EvalCaseInput{}, ErrInvalidInput
		}
	case CaseTypePreferenceExtract:
		if in.DialogText == "" || utf8.RuneCountInString(in.DialogText) > MaxDialogTextRunes {
			return EvalCaseInput{}, ErrInvalidInput
		}
		if utf8.RuneCountInString(in.Summary) > MaxPromptRunes {
			return EvalCaseInput{}, ErrInvalidInput
		}
		var err error
		if in.PriorGenres, err = NormalizeStringList(in.PriorGenres, 10, MaxKeywordRunes); err != nil {
			return EvalCaseInput{}, err
		}
	}
	if raw, err := json.Marshal(in); err != nil || len(raw) > MaxInputJSONBytes {
		return EvalCaseInput{}, ErrInvalidInput
	}
	return in, nil
}

func ValidateAndNormalizeExpected(exp EvalCaseExpected) (EvalCaseExpected, error) {
	exp.ExpectedTier = strings.TrimSpace(exp.ExpectedTier)
	exp.ExpectedSkill = strings.TrimSpace(exp.ExpectedSkill)
	exp.ExpectedRoute = strings.TrimSpace(exp.ExpectedRoute)
	exp.ExpectedErrorClass = strings.TrimSpace(exp.ExpectedErrorClass)
	if exp.ExpectedTier != "" {
		switch exp.ExpectedTier {
		case "T0_DIRECT", "T1_CATALOG_FACT", "T2_RESEARCH", "T3_PLANNING", "T4_DEEP_SEARCH":
		default:
			return EvalCaseExpected{}, ErrInvalidInput
		}
	}
	if exp.ExpectedSkill != "" && (len(exp.ExpectedSkill) > 64 || !filterPattern.MatchString(exp.ExpectedSkill)) {
		return EvalCaseExpected{}, ErrInvalidInput
	}
	if exp.ExpectedRoute != "" {
		switch exp.ExpectedRoute {
		case "DIRECT_CHAT", "CLARIFY", "EVIDENCE_ANSWER":
		default:
			return EvalCaseExpected{}, ErrInvalidInput
		}
	}
	if exp.ExpectedErrorClass != "" && (len(exp.ExpectedErrorClass) > 64 || !filterPattern.MatchString(exp.ExpectedErrorClass)) {
		return EvalCaseExpected{}, ErrInvalidInput
	}
	if exp.MinHits < 0 || exp.MinHits > 50 || exp.MinChars < 0 || exp.MinChars > 50000 {
		return EvalCaseExpected{}, ErrInvalidInput
	}
	if math.IsNaN(exp.MinPrecision) || math.IsInf(exp.MinPrecision, 0) || exp.MinPrecision < 0 || exp.MinPrecision > 1 {
		return EvalCaseExpected{}, ErrInvalidInput
	}
	var err error
	if exp.ExpectedKeywords, err = NormalizeStringList(exp.ExpectedKeywords, MaxExpectedKeywords, MaxKeywordRunes); err != nil {
		return EvalCaseExpected{}, err
	}
	if exp.ExpectedEntities, err = NormalizeStringList(exp.ExpectedEntities, MaxExpectedKeywords, MaxKeywordRunes); err != nil {
		return EvalCaseExpected{}, err
	}
	if exp.ForbiddenKeywords, err = NormalizeStringList(exp.ForbiddenKeywords, MaxExpectedKeywords, MaxKeywordRunes); err != nil {
		return EvalCaseExpected{}, err
	}
	if exp.ExpectedGenres, err = NormalizeStringList(exp.ExpectedGenres, 10, MaxKeywordRunes); err != nil {
		return EvalCaseExpected{}, err
	}
	if exp.ExpectedRemoveGenres, err = NormalizeStringList(exp.ExpectedRemoveGenres, 10, MaxKeywordRunes); err != nil {
		return EvalCaseExpected{}, err
	}
	if exp.ExpectedPlatforms, err = NormalizeStringList(exp.ExpectedPlatforms, 10, MaxKeywordRunes); err != nil {
		return EvalCaseExpected{}, err
	}
	if exp.ExpectedDisliked, err = NormalizeStringList(exp.ExpectedDisliked, 10, MaxKeywordRunes); err != nil {
		return EvalCaseExpected{}, err
	}
	if raw, err := json.Marshal(exp); err != nil || len(raw) > MaxExpectedJSONBytes {
		return EvalCaseExpected{}, ErrInvalidInput
	}
	return exp, nil
}

func ValidateAndNormalizeCase(c EvalCase) (EvalCase, error) {
	c.Title = strings.TrimSpace(c.Title)
	if c.Title == "" || utf8.RuneCountInString(c.Title) > MaxTitleRunes {
		return EvalCase{}, ErrInvalidInput
	}
	c.CaseKey = strings.TrimSpace(c.CaseKey)
	if c.CaseKey != "" && !ValidCaseKey(c.CaseKey) {
		return EvalCase{}, ErrInvalidInput
	}
	if !c.CaseType.Valid() {
		return EvalCase{}, ErrInvalidInput
	}
	if c.Source == "" {
		c.Source = CaseSourceManual
	}
	if !c.Source.Valid() {
		return EvalCase{}, ErrInvalidInput
	}
	c.SourceRef = strings.TrimSpace(c.SourceRef)
	if c.SourceRef != "" && !ValidSourceRef(c.SourceRef) {
		return EvalCase{}, ErrInvalidInput
	}
	var err error
	if c.Input, err = ValidateAndNormalizeCaseInput(c.CaseType, c.Input); err != nil {
		return EvalCase{}, err
	}
	if c.Expected, err = ValidateAndNormalizeExpected(c.Expected); err != nil {
		return EvalCase{}, err
	}
	if c.Tags, err = NormalizeStringList(c.Tags, MaxTags, MaxTagRunes); err != nil {
		return EvalCase{}, err
	}
	if raw, err := json.Marshal(c.Tags); err != nil || len(raw) > MaxTagsJSONBytes {
		return EvalCase{}, ErrInvalidInput
	}
	return c, nil
}

type JudgeScore struct {
	Faithfulness int     `json:"faithfulness"`
	Relevance    int     `json:"relevance"`
	Completeness int     `json:"completeness"`
	Average      float64 `json:"average"`
	Rationale    string  `json:"rationale,omitempty"`
	Model        string  `json:"model,omitempty"`
	Error        string  `json:"error,omitempty"`
}

func ValidateJudgeScores(faithfulness, relevance, completeness int, rationale string) (JudgeScore, error) {
	if faithfulness < 1 || faithfulness > 5 || relevance < 1 || relevance > 5 || completeness < 1 || completeness > 5 {
		return JudgeScore{}, ErrInvalidInput
	}
	avg := float64(faithfulness+relevance+completeness) / 3.0
	return JudgeScore{
		Faithfulness: faithfulness,
		Relevance:    relevance,
		Completeness: completeness,
		Average:      avg,
		Rationale:    TruncateRunes(rationale, MaxJudgeRationaleRunes),
	}, nil
}

type EvalRunItem struct {
	ID            int64          `json:"id"`
	RunID         int64          `json:"runId"`
	CaseID        *int64         `json:"caseId,omitempty"`
	CaseKey       string         `json:"caseKey"`
	CaseType      string         `json:"caseType"`
	Title         string         `json:"title"`
	Passed        bool           `json:"passed"`
	LatencyMS     int64          `json:"latencyMs"`
	Metrics       map[string]any `json:"metrics"`
	Judge         *JudgeScore    `json:"judge,omitempty"`
	OutputPreview string         `json:"outputPreview,omitempty"`
	ErrorClass    string         `json:"errorClass,omitempty"`
	CreatedAt     time.Time      `json:"createdAt"`
}

type EvalRun struct {
	ID          int64          `json:"id"`
	RunType     RunType        `json:"runType"`
	Status      RunStatus      `json:"status"`
	Label       string         `json:"label"`
	GitSHA      string         `json:"gitSha,omitempty"`
	ModelName   string         `json:"modelName,omitempty"`
	EnableJudge bool           `json:"enableJudge"`
	TotalCases  int            `json:"totalCases"`
	PassedCases int            `json:"passedCases"`
	PassRate    float64        `json:"passRate"`
	Summary     map[string]any `json:"summary"`
	CreatedBy   int64          `json:"createdBy,omitempty"`
	StartedAt   time.Time      `json:"startedAt"`
	FinishedAt  *time.Time     `json:"finishedAt,omitempty"`
	Items       []EvalRunItem  `json:"items,omitempty"`
}

type BadcaseFilter struct {
	Window BadcaseWindow
	Kind   BadcaseKind
	Reason string
	Limit  int
}

type BadcaseSummary struct {
	Window          BadcaseWindow    `json:"window"`
	RangeStart      string           `json:"rangeStart"`
	RangeEnd        string           `json:"rangeEnd"`
	FeedbackUp      int64            `json:"feedbackUp"`
	FeedbackDown    int64            `json:"feedbackDown"`
	ReasonCounts    map[string]int64 `json:"reasonCounts"`
	TotalAnswers    int64            `json:"totalAnswers"`
	TrackedAnswers  int64            `json:"trackedAnswers"`
	DegradedAnswers int64            `json:"degradedAnswers"`
	DegradedRate    *float64         `json:"degradedRate"`
}

type BadcaseItem struct {
	SourceRef          string    `json:"sourceRef"`
	Kind               string    `json:"kind"`
	FeedbackID         int64     `json:"feedbackId,omitempty"`
	AssistantMessageID int64     `json:"assistantMessageId,omitempty"`
	Reason             string    `json:"reason,omitempty"`
	Comment            string    `json:"comment,omitempty"`
	Degraded           bool      `json:"degraded"`
	DegradeReasons     []string  `json:"degradeReasons,omitempty"`
	DeepSearch         bool      `json:"deepSearch"`
	ModelName          string    `json:"modelName,omitempty"`
	CitationCount      int       `json:"citationCount"`
	UserPrompt         string    `json:"userPrompt"`
	AnswerPreview      string    `json:"answerPreview"`
	CreatedAt          time.Time `json:"createdAt"`
}

type BadcaseList struct {
	Summary BadcaseSummary `json:"summary"`
	Items   []BadcaseItem  `json:"items"`
}

type CompareItemStatus string

const (
	CompareRegressed CompareItemStatus = "regressed"
	CompareImproved  CompareItemStatus = "improved"
	CompareUnchanged CompareItemStatus = "unchanged"
	CompareAdded     CompareItemStatus = "added"
	CompareRemoved   CompareItemStatus = "removed"
)

type CompareItemDiff struct {
	MatchKey      string            `json:"matchKey"`
	CaseKey       string            `json:"caseKey"`
	Title         string            `json:"title"`
	CaseType      string            `json:"caseType"`
	Status        CompareItemStatus `json:"status"`
	BasePassed    *bool             `json:"basePassed,omitempty"`
	TargetPassed  *bool             `json:"targetPassed,omitempty"`
	BaseLatencyMS *int64            `json:"baseLatencyMs,omitempty"`
	TargetLatency *int64            `json:"targetLatencyMs,omitempty"`
	BaseJudgeAvg  *float64          `json:"baseJudgeAvg,omitempty"`
	TargetJudge   *float64          `json:"targetJudgeAvg,omitempty"`
}

type RunComparison struct {
	BaseRun           EvalRun           `json:"baseRun"`
	TargetRun         EvalRun           `json:"targetRun"`
	PassRateDelta     float64           `json:"passRateDelta"`
	AvgLatencyMSDelta float64           `json:"avgLatencyMsDelta"`
	JudgeAvgDelta     *float64          `json:"judgeAvgDelta"`
	RegressedCount    int               `json:"regressedCount"`
	ImprovedCount     int               `json:"improvedCount"`
	UnchangedCount    int               `json:"unchangedCount"`
	AddedCount        int               `json:"addedCount"`
	RemovedCount      int               `json:"removedCount"`
	Items             []CompareItemDiff `json:"items"`
}
