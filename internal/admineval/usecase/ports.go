package usecase

import (
	"context"
	"time"

	"github.com/red060324/XiaoLanHe/internal/admineval/entity"
)

type Store interface {
	CreateCase(ctx context.Context, item entity.EvalCase) (entity.EvalCase, error)
	UpdateCase(ctx context.Context, item entity.EvalCase) (entity.EvalCase, error)
	DeleteCase(ctx context.Context, id int64) error
	GetCase(ctx context.Context, id int64) (entity.EvalCase, error)
	ListCases(ctx context.Context, caseType entity.CaseType, limit int) ([]entity.EvalCase, error)
	GetCasesByIDs(ctx context.Context, ids []int64) ([]entity.EvalCase, error)
	PromoteBadcase(ctx context.Context, item entity.EvalCase) (created entity.EvalCase, alreadyExists bool, err error)

	CreateRun(ctx context.Context, run entity.EvalRun) (entity.EvalRun, error)
	AppendRunItem(ctx context.Context, item entity.EvalRunItem) (entity.EvalRunItem, error)
	FinishRun(ctx context.Context, run entity.EvalRun) (entity.EvalRun, error)
	GetRun(ctx context.Context, id int64) (entity.EvalRun, error)
	ListRuns(ctx context.Context, runType entity.RunType, limit int) ([]entity.EvalRun, error)
	RecoverStaleRuns(ctx context.Context) (int64, error)

	QueryBadcases(ctx context.Context, filter entity.BadcaseFilter, startUTC, endUTC time.Time, rangeStart, rangeEnd string) (entity.BadcaseList, error)
}

type OfflineCaseResult struct {
	CaseKey    string
	Category   string
	Passed     bool
	ErrorClass string
	ErrorNote  string
}

type OfflineEvalResult struct {
	Passed         bool
	TotalCases     int
	PassedCases    int
	PassRate       float64
	Summary        map[string]any
	Items          []OfflineCaseResult
	DatasetVersion string
}

type OfflineEvaluator interface {
	RunOffline(ctx context.Context) (OfflineEvalResult, error)
}

type AssistantEvalOutput struct {
	Text                 string
	Model                string
	Tier                 string
	SkillID              string
	Route                string
	EvidenceCount        int
	CitableEvidenceCount int
	SourceCounts         map[string]int
	CitationCount        int
	ValidCitationCount   int
	Degraded             bool
	DegradeReasons       []string
	ProgressSteps        int
	ModelCalls           int
	ToolCalls            int
	Delegations          int
}

type AssistantDiagnosticRunner interface {
	RunAssistant(ctx context.Context, prompt string, deepSearch bool) (AssistantEvalOutput, error)
}

type KBSearchItem struct {
	Kind       string
	SourceKey  string
	Text       string
	Attributes map[string]string
}

type KBSearchOutput struct {
	Mode          string
	Items         []KBSearchItem
	KindCounts    map[string]int
	UniqueSources int
}

type KnowledgeSearchRunner interface {
	SearchKnowledge(ctx context.Context, query, mode, gameCode, regionCode string, limit int) (KBSearchOutput, error)
}

type WebFetchOutput struct {
	URL         string
	Title       string
	Provider    string
	Markdown    string
	Truncated   bool
	SSRFBlocked bool
	EmptyShell  bool
	ErrorClass  string
}

type WebPageFetchRunner interface {
	FetchPage(ctx context.Context, targetURL string) (WebFetchOutput, error)
}

type PageContentExtractor interface {
	ExtractRelevant(ctx context.Context, query, title, markdown string, targetChars int) (string, error)
}

type PreferenceDeltaOutput struct {
	AddGenres       []string `json:"addGenres"`
	RemoveGenres    []string `json:"removeGenres"`
	AddPlatforms    []string `json:"addPlatforms"`
	RemovePlatforms []string `json:"removePlatforms"`
	AddDisliked     []string `json:"addDisliked"`
	RemoveDisliked  []string `json:"removeDisliked"`
}

type PreferenceExtractRunner interface {
	ExtractPreferences(ctx context.Context, priorGenres []string, summary, dialogText string) (PreferenceDeltaOutput, error)
}

type JudgeInput struct {
	CaseType       entity.CaseType
	Question       string
	Output         string
	ReferenceNotes string
}

type JudgeRunner interface {
	Judge(ctx context.Context, in JudgeInput) (entity.JudgeScore, error)
}
