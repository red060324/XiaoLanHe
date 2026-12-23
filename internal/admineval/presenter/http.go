package presenter

import (
	"strconv"
	"strings"

	"github.com/red060324/XiaoLanHe/internal/admineval/entity"
	admineval "github.com/red060324/XiaoLanHe/internal/admineval/usecase"
)

type CaseUpsertRequest struct {
	CaseKey  string                  `json:"caseKey"`
	Title    string                  `json:"title"`
	CaseType string                  `json:"caseType"`
	Input    entity.EvalCaseInput    `json:"input"`
	Expected entity.EvalCaseExpected `json:"expected"`
	Tags     []string                `json:"tags"`
}

func (r CaseUpsertRequest) ToEntity() entity.EvalCase {
	return entity.EvalCase{
		CaseKey:  strings.TrimSpace(r.CaseKey),
		Title:    strings.TrimSpace(r.Title),
		CaseType: entity.CaseType(strings.ToLower(strings.TrimSpace(r.CaseType))),
		Input:    r.Input,
		Expected: r.Expected,
		Tags:     r.Tags,
	}
}

type PromoteBadcaseRequest struct {
	SourceRef        string   `json:"sourceRef"`
	Title            string   `json:"title"`
	Prompt           string   `json:"prompt"`
	DeepSearch       bool     `json:"deepSearch"`
	ExpectedKeywords []string `json:"expectedKeywords"`
	Tags             []string `json:"tags"`
}

func (r PromoteBadcaseRequest) ToUsecase() admineval.PromoteBadcaseRequest {
	return admineval.PromoteBadcaseRequest{
		SourceRef:        strings.TrimSpace(r.SourceRef),
		Title:            strings.TrimSpace(r.Title),
		Prompt:           strings.TrimSpace(r.Prompt),
		DeepSearch:       r.DeepSearch,
		ExpectedKeywords: r.ExpectedKeywords,
		Tags:             r.Tags,
	}
}

type RunOfflineRequest struct {
	Label string `json:"label"`
}

type RunLiveRequest struct {
	Mode           string                  `json:"mode"`
	Label          string                  `json:"label"`
	EnableJudge    bool                    `json:"enableJudge"`
	CaseID         int64                   `json:"caseId"`
	CaseType       string                  `json:"caseType"`
	Title          string                  `json:"title"`
	Input          entity.EvalCaseInput    `json:"input"`
	Expected       entity.EvalCaseExpected `json:"expected"`
	CaseIDs        []int64                 `json:"caseIds"`
	FilterCaseType string                  `json:"filterCaseType"`
}

func (r RunLiveRequest) ToUsecase() admineval.LiveRunRequest {
	return admineval.LiveRunRequest{
		Mode:           strings.ToLower(strings.TrimSpace(r.Mode)),
		Label:          strings.TrimSpace(r.Label),
		EnableJudge:    r.EnableJudge,
		CaseID:         r.CaseID,
		CaseType:       entity.CaseType(strings.ToLower(strings.TrimSpace(r.CaseType))),
		Title:          strings.TrimSpace(r.Title),
		Input:          r.Input,
		Expected:       r.Expected,
		CaseIDs:        r.CaseIDs,
		FilterCaseType: entity.CaseType(strings.ToLower(strings.TrimSpace(r.FilterCaseType))),
	}
}

func ParsePositiveInt64(raw string) (int64, error) {
	v, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || v <= 0 {
		return 0, entity.ErrInvalidInput
	}
	return v, nil
}

func PresentCases(items []entity.EvalCase) map[string]any {
	if items == nil {
		items = []entity.EvalCase{}
	}
	return map[string]any{"items": items}
}

func PresentCase(item entity.EvalCase) map[string]any {
	return map[string]any{"item": item}
}

func PresentPromoteResult(item entity.EvalCase, alreadyExists bool) map[string]any {
	return map[string]any{
		"item":          item,
		"alreadyExists": alreadyExists,
	}
}

func PresentRuns(items []entity.EvalRun, liveRunActive bool) map[string]any {
	if items == nil {
		items = []entity.EvalRun{}
	}
	return map[string]any{
		"items":         items,
		"liveRunActive": liveRunActive,
	}
}

func PresentRun(run entity.EvalRun) map[string]any {
	if run.Items == nil {
		run.Items = []entity.EvalRunItem{}
	}
	return map[string]any{"run": run}
}

func PresentBadcases(list entity.BadcaseList) map[string]any {
	if list.Items == nil {
		list.Items = []entity.BadcaseItem{}
	}
	if list.Summary.ReasonCounts == nil {
		list.Summary.ReasonCounts = map[string]int64{}
	}
	return map[string]any{
		"summary": list.Summary,
		"items":   list.Items,
	}
}

func PresentComparison(comp entity.RunComparison) map[string]any {
	if comp.Items == nil {
		comp.Items = []entity.CompareItemDiff{}
	}
	return map[string]any{"comparison": comp}
}
