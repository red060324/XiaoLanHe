package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	adminevalentity "github.com/red060324/XiaoLanHe/internal/admineval/entity"
	"github.com/red060324/XiaoLanHe/internal/admineval/golden"
	admineval "github.com/red060324/XiaoLanHe/internal/admineval/usecase"
)

type fakeEvalService struct {
	cases       []adminevalentity.EvalCase
	nextCaseID  int64
	nextRunID   int64
	conflictKey string
	liveReqs    []admineval.LiveRunRequest
	runLiveFn   func(req admineval.LiveRunRequest, callIdx int) (adminevalentity.EvalRun, error)
}

func (f *fakeEvalService) ListCases(_ context.Context, caseType adminevalentity.CaseType, _ int) ([]adminevalentity.EvalCase, error) {
	var out []adminevalentity.EvalCase
	for _, c := range f.cases {
		if caseType == "" || c.CaseType == caseType {
			out = append(out, c)
		}
	}
	return out, nil
}

func (f *fakeEvalService) CreateCase(_ context.Context, _ int64, c adminevalentity.EvalCase) (adminevalentity.EvalCase, error) {
	if c.CaseKey == f.conflictKey {
		return adminevalentity.EvalCase{}, adminevalentity.ErrConflict
	}
	for _, existing := range f.cases {
		if existing.CaseKey == c.CaseKey {
			return adminevalentity.EvalCase{}, adminevalentity.ErrConflict
		}
	}
	f.nextCaseID++
	c.ID = f.nextCaseID
	f.cases = append(f.cases, c)
	return c, nil
}

func (f *fakeEvalService) UpdateCase(_ context.Context, id int64, item adminevalentity.EvalCase) (adminevalentity.EvalCase, error) {
	for i := range f.cases {
		if f.cases[i].ID == id {
			item.ID = id
			item.CaseKey = f.cases[i].CaseKey
			f.cases[i] = item
			return item, nil
		}
	}
	return adminevalentity.EvalCase{}, adminevalentity.ErrNotFound
}

func (f *fakeEvalService) RunOfflineSuite(_ context.Context, _ int64, label string) (adminevalentity.EvalRun, error) {
	f.nextRunID++
	return adminevalentity.EvalRun{
		ID:          f.nextRunID,
		RunType:     adminevalentity.RunTypeOfflineSuite,
		Status:      adminevalentity.RunStatusCompleted,
		Label:       label,
		TotalCases:  70,
		PassedCases: 70,
		PassRate:    1.0,
	}, nil
}

func (f *fakeEvalService) RunLive(_ context.Context, _ int64, req admineval.LiveRunRequest) (adminevalentity.EvalRun, error) {
	f.liveReqs = append(f.liveReqs, req)
	if f.runLiveFn != nil {
		return f.runLiveFn(req, len(f.liveReqs))
	}
	f.nextRunID++
	keyByID := make(map[int64]string, len(f.cases))
	for _, c := range f.cases {
		keyByID[c.ID] = c.CaseKey
	}
	items := make([]adminevalentity.EvalRunItem, 0, len(req.CaseIDs))
	for _, id := range req.CaseIDs {
		ck := keyByID[id]
		if ck == "" {
			ck = fmt.Sprintf("case-%d", id)
		}
		idCopy := id
		items = append(items, adminevalentity.EvalRunItem{
			RunID:     f.nextRunID,
			CaseID:    &idCopy,
			CaseKey:   ck,
			Passed:    true,
			LatencyMS: 120,
		})
	}
	return adminevalentity.EvalRun{
		ID:          f.nextRunID,
		RunType:     adminevalentity.RunTypeLiveBatch,
		Status:      adminevalentity.RunStatusCompleted,
		Label:       req.Label,
		EnableJudge: req.EnableJudge,
		TotalCases:  len(items),
		PassedCases: len(items),
		PassRate:    1.0,
		Items:       items,
	}, nil
}

func TestSeedGoldenCasesIdempotencyAndConflictRace(t *testing.T) {
	svc := &fakeEvalService{conflictKey: "golden-e2e-02"}
	defaults := golden.DefaultCases()

	s1, err := seedGoldenCases(context.Background(), svc, defaults)
	if err != nil {
		t.Fatalf("first seed err=%v", err)
	}
	if s1.Total != 32 || s1.Created != 31 || s1.Skipped != 1 {
		t.Fatalf("unexpected first seed summary: %+v", s1)
	}

	// Modify one existing title to ensure re-seeding does NOT overwrite custom edits.
	svc.cases[0].Title = "管理员定制标题"
	svc.conflictKey = ""
	s2, err := seedGoldenCases(context.Background(), svc, defaults)
	if err != nil {
		t.Fatalf("second seed err=%v", err)
	}
	if s2.Created != 1 || s2.Skipped != 31 {
		t.Fatalf("expected only missing golden-e2e-02 created on second seed, got %+v", s2)
	}
	if svc.cases[0].Title != "管理员定制标题" {
		t.Fatalf("seed overwrote existing custom case title: %q", svc.cases[0].Title)
	}

	s3, err := seedGoldenCases(context.Background(), svc, defaults)
	if err != nil || s3.Created != 0 || s3.Skipped != 32 {
		t.Fatalf("third seed must create 0, got %+v err=%v", s3, err)
	}
}

func TestPlanLiveBatchesGoldenAndSyntheticBoundaries(t *testing.T) {
	// 1. 24 golden cases
	cases := golden.DefaultCases()
	for i := range cases {
		cases[i].ID = int64(i + 1)
	}
	plans := planLiveBatches(cases, "baseline")
	total := 0
	for _, p := range plans {
		total += len(p.Cases)
		if len(p.Cases) == 0 || len(p.Cases) > adminevalentity.MaxLiveBatchCases {
			t.Fatalf("invalid batch size %d for %q", len(p.Cases), p.Label)
		}
		deepCount := 0
		for _, c := range p.Cases {
			if c.CaseType == adminevalentity.CaseTypeAssistantE2E && c.Input.DeepSearch {
				deepCount++
			}
		}
		if deepCount > adminevalentity.MaxDeepSearchBatchCases {
			t.Fatalf("batch %q exceeded deepSearch limit: %d", p.Label, deepCount)
		}
		if p.DeepSearch && deepCount != len(p.Cases) {
			t.Fatalf("deepSearch batch %q mixed non-deep cases", p.Label)
		}
		if !p.DeepSearch && deepCount > 0 {
			t.Fatalf("normal batch %q mixed deepSearch cases", p.Label)
		}
	}
	if total != 32 {
		t.Fatalf("expected 32 total planned cases, got %d", total)
	}

	// 2. Synthetic boundary: 5 deepSearch=true + 14 normal assistant_e2e + 13 kb_recall
	var synth []adminevalentity.EvalCase
	for i := 1; i <= 5; i++ {
		synth = append(synth, adminevalentity.EvalCase{
			ID: int64(i), CaseKey: fmt.Sprintf("golden-deep-%02d", i),
			CaseType: adminevalentity.CaseTypeAssistantE2E, Input: adminevalentity.EvalCaseInput{Prompt: "d", DeepSearch: true},
		})
	}
	for i := 1; i <= 14; i++ {
		synth = append(synth, adminevalentity.EvalCase{
			ID: int64(100 + i), CaseKey: fmt.Sprintf("golden-norm-%02d", i),
			CaseType: adminevalentity.CaseTypeAssistantE2E, Input: adminevalentity.EvalCaseInput{Prompt: "n"},
		})
	}
	for i := 1; i <= 13; i++ {
		synth = append(synth, adminevalentity.EvalCase{
			ID: int64(200 + i), CaseKey: fmt.Sprintf("golden-kb-%02d", i),
			CaseType: adminevalentity.CaseTypeKBRecall, Input: adminevalentity.EvalCaseInput{Prompt: "k"},
		})
	}
	synthPlans := planLiveBatches(synth, "synth")
	synthTotal := 0
	deepBatches := 0
	for _, p := range synthPlans {
		synthTotal += len(p.Cases)
		if len(p.Cases) > adminevalentity.MaxLiveBatchCases {
			t.Fatalf("synth batch %q exceeded max 10: %d", p.Label, len(p.Cases))
		}
		if p.DeepSearch {
			deepBatches++
			if len(p.Cases) > adminevalentity.MaxDeepSearchBatchCases {
				t.Fatalf("synth deep batch %q exceeded max 3: %d", p.Label, len(p.Cases))
			}
		}
	}
	if synthTotal != 32 || deepBatches != 3 {
		t.Fatalf("expected 32 total cases and 3 deep batches (2+2+1), got total=%d deepBatches=%d", synthTotal, deepBatches)
	}
}

func TestExecuteEvalCLIFilterJudgeAndJSON(t *testing.T) {
	svc := &fakeEvalService{}
	report, err := executeEvalCLI(context.Background(), svc, cliOptions{
		Seed:        true,
		RunOffline:  true,
		RunLive:     true,
		CaseType:    "kb_recall",
		EnableJudge: true,
		Label:       "v1",
	})
	if err != nil {
		t.Fatalf("executeEvalCLI err=%v", err)
	}
	if report.Seed == nil || report.Seed.Created != 32 {
		t.Fatalf("expected 32 seeded cases, got %+v", report.Seed)
	}
	if report.Offline == nil || report.Offline.TotalCases != 70 {
		t.Fatalf("expected offline run summary, got %+v", report.Offline)
	}
	if report.TotalLive != 12 || report.PassedLive != 12 || len(svc.liveReqs) != 2 {
		t.Fatalf("expected 12 kb_recall cases split into 2 batches (10+2), got total=%d batches=%d", report.TotalLive, len(svc.liveReqs))
	}
	if !svc.liveReqs[0].EnableJudge {
		t.Fatalf("expected EnableJudge=true forwarded to RunLive")
	}
	raw, err := json.Marshal(report)
	if err != nil || len(raw) == 0 {
		t.Fatalf("report JSON marshal failed: %v", err)
	}
}

func TestSyncGoldenCasesUpdatesOnlyGoldenInPlaceAndWorksStandalone(t *testing.T) {
	svc := &fakeEvalService{}
	// Seed custom non-golden case + outdated golden-web-01 case.
	customCase, _ := svc.CreateCase(context.Background(), 1, adminevalentity.EvalCase{
		CaseKey:  "custom-admin-01",
		Title:    "管理员自定义评测",
		CaseType: adminevalentity.CaseTypeWebExtract,
		Input:    adminevalentity.EvalCaseInput{URL: "https://example.com"},
	})
	oldWeb01, _ := svc.CreateCase(context.Background(), 1, adminevalentity.EvalCase{
		CaseKey:  "golden-web-01",
		Title:    "旧版标题",
		CaseType: adminevalentity.CaseTypeWebExtract,
		Input:    adminevalentity.EvalCaseInput{URL: "https://www.heishenhua.com/"},
	})

	svc.nextRunID = 14 // simulate existing baseline-v1 (1..7) + baseline-v2 (8..14) runs
	report, err := executeEvalCLI(context.Background(), svc, cliOptions{
		SyncGolden: true,
		Label:      "sync-only",
	})
	if err != nil {
		t.Fatalf("standalone --sync-golden err=%v", err)
	}
	if report.Seed == nil || report.Seed.Total != 32 || report.Seed.Updated != 1 || report.Seed.Created != 31 {
		t.Fatalf("unexpected sync summary: %+v", report.Seed)
	}
	if svc.nextRunID != 14 {
		t.Fatalf("standalone --sync-golden must never create or modify eval_run history, got nextRunID=%d", svc.nextRunID)
	}
	if len(svc.liveReqs) != 0 || report.Offline != nil {
		t.Fatalf("standalone --sync-golden should not run live or offline eval")
	}

	var gotCustom, gotWeb01, gotWeb03 adminevalentity.EvalCase
	for _, c := range svc.cases {
		switch c.CaseKey {
		case customCase.CaseKey:
			gotCustom = c
		case "golden-web-01":
			gotWeb01 = c
		case "golden-web-03":
			gotWeb03 = c
		}
	}
	if gotCustom.Title != "管理员自定义评测" {
		t.Fatalf("sync-golden modified non-golden case: %+v", gotCustom)
	}
	if gotWeb01.ID != oldWeb01.ID || gotWeb01.Input.URL != "https://store.steampowered.com/app/2358720/Black_Myth_Wukong/" {
		t.Fatalf("golden-web-01 was not updated in place: %+v", gotWeb01)
	}
	if gotWeb03.Input.URL != "https://www.heishenhua.com/" || gotWeb03.Expected.ExpectedErrorClass != "empty_shell" {
		t.Fatalf("golden-web-03 mismatch: %+v", gotWeb03)
	}
}

func TestEvalLiveSuiteIsolationTrialsAndGuards(t *testing.T) {
	t.Run("suite isolation for seed, sync-golden, and run-live", func(t *testing.T) {
		svc := &fakeEvalService{}
		// Seed capability suite only -> 12 cap-* cases, 0 golden-* cases.
		repCap, err := executeEvalCLI(context.Background(), svc, cliOptions{
			Seed:    true,
			RunLive: true,
			Suite:   suiteCapability,
			Label:   "cap-v1",
		})
		if err != nil {
			t.Fatalf("capability run err=%v", err)
		}
		if repCap.Seed.Created != 12 || repCap.TotalLive != 12 || repCap.TrialStats == nil || repCap.TrialStats.TotalCases != 12 {
			t.Fatalf("unexpected capability report: %+v", repCap)
		}
		// Seed regression suite and modify one cap-* title -> sync-golden --suite=regression must NOT touch cap-*.
		_, err = executeEvalCLI(context.Background(), svc, cliOptions{Seed: true, Suite: suiteRegression, Label: "reg"})
		if err != nil {
			t.Fatal(err)
		}
		for i := range svc.cases {
			if svc.cases[i].CaseKey == "cap-kb-01" {
				svc.cases[i].Title = "能力集自定义保留标题"
			}
		}
		repSyncReg, err := executeEvalCLI(context.Background(), svc, cliOptions{SyncGolden: true, Suite: suiteRegression, Label: "sync-reg"})
		if err != nil || repSyncReg.Seed.Updated != 32 {
			t.Fatalf("sync regression failed: rep=%+v err=%v", repSyncReg, err)
		}
		for _, c := range svc.cases {
			if c.CaseKey == "cap-kb-01" && c.Title != "能力集自定义保留标题" {
				t.Fatalf("regression sync overwrote cap-* case: %q", c.Title)
			}
		}
		// Run --suite=all -> 32 + 12 = 44 cases.
		repAll, err := executeEvalCLI(context.Background(), svc, cliOptions{RunLive: true, Suite: suiteAll, Label: "all-v1"})
		if err != nil || repAll.TotalLive != 44 || repAll.TrialStats.PlannedSlots != 44 {
			t.Fatalf("suite=all want 44 cases, got total=%d err=%v", repAll.TotalLive, err)
		}
	})

	t.Run("trials=3 mixed fixture (3/3, 1/3, 0/3) distinguishes pass@1, pass@k, pass^k and counts timed-out slots", func(t *testing.T) {
		svc := &fakeEvalService{}
		for _, key := range []string{"cap-kb-01", "cap-kb-02", "cap-kb-03"} {
			_, _ = svc.CreateCase(context.Background(), 0, adminevalentity.EvalCase{
				CaseKey:  key,
				Title:    key,
				CaseType: adminevalentity.CaseTypeKBRecall,
				Input:    adminevalentity.EvalCaseInput{Prompt: "q"},
			})
		}
		// Trial 1: cap-kb-01 PASS, cap-kb-02 PASS, cap-kb-03 FAIL
		// Trial 2: cap-kb-01 PASS, cap-kb-02 FAIL, cap-kb-03 FAIL
		// Trial 3: cap-kb-01 PASS, cap-kb-02 omitted (timeout!), cap-kb-03 omitted (timeout!)
		// Totals across 9 planned slots: cap-kb-01=3/3, cap-kb-02=1/3, cap-kb-03=0/3
		// pass@1 = 4/9 = 0.4444, pass@k = 2/3 = 0.6667, pass^k = 1/3 = 0.3333
		var seenLabels []string
		svc.runLiveFn = func(req admineval.LiveRunRequest, callIdx int) (adminevalentity.EvalRun, error) {
			seenLabels = append(seenLabels, req.Label)
			switch callIdx {
			case 1:
				return adminevalentity.EvalRun{
					ID: 1, Status: adminevalentity.RunStatusCompleted, Label: req.Label, TotalCases: 3, PassedCases: 2,
					Items: []adminevalentity.EvalRunItem{
						{CaseKey: "cap-kb-01", Passed: true},
						{CaseKey: "cap-kb-02", Passed: true},
						{CaseKey: "cap-kb-03", Passed: false},
					},
				}, nil
			case 2:
				return adminevalentity.EvalRun{
					ID: 2, Status: adminevalentity.RunStatusCompleted, Label: req.Label, TotalCases: 3, PassedCases: 1,
					Items: []adminevalentity.EvalRunItem{
						{CaseKey: "cap-kb-01", Passed: true},
						{CaseKey: "cap-kb-02", Passed: false},
						{CaseKey: "cap-kb-03", Passed: false},
					},
				}, nil
			default:
				return adminevalentity.EvalRun{
					ID: 3, Status: adminevalentity.RunStatusFailed, Label: req.Label, TotalCases: 3, PassedCases: 1,
					Items: []adminevalentity.EvalRunItem{
						{CaseKey: "cap-kb-01", Passed: true},
					},
				}, nil
			}
		}

		rep, err := executeEvalCLI(context.Background(), svc, cliOptions{
			RunLive: true,
			Suite:   suiteCapability,
			Trials:  3,
			Label:   "multi",
		})
		if err != nil {
			t.Fatalf("trials=3 err=%v", err)
		}
		if len(seenLabels) != 3 || seenLabels[0] != "multi-t1-kb" || seenLabels[1] != "multi-t2-kb" || seenLabels[2] != "multi-t3-kb" {
			t.Fatalf("unexpected trial labels: %v", seenLabels)
		}
		ts := rep.TrialStats
		if ts == nil || ts.PlannedSlots != 9 || ts.CompletedSlots != 7 || ts.IncompleteBatches != 1 {
			t.Fatalf("unexpected slots/batches: %+v", ts)
		}
		if ts.PassAt1 != 0.4444 || ts.PassAtK != 0.6667 || ts.PassPowK != 0.3333 {
			t.Fatalf("expected distinct pass@1=0.4444 pass@k=0.6667 pass^k=0.3333, got %+v", ts)
		}
	})

	t.Run("runCLI invalid flags exit 2 with zero runtime calls, lock conflict fail-closed, partial JSON on mid-run error", func(t *testing.T) {
		badArgSets := [][]string{
			{"--run-live", "--trials=0"},
			{"--run-live", "--trials=6"},
			{"--run-live", "--suite=unknown"},
			{"--run-live", "--label=" + strings.Repeat("字", maxEvalLabelRunes+1)},
		}
		for _, args := range badArgSets {
			called := false
			var out, errBuf bytes.Buffer
			code := runCLI(context.Background(), args, &out, &errBuf, func(context.Context, bool) (evalRuntime, error) {
				called = true
				return evalRuntime{}, nil
			})
			if code != 2 || called {
				t.Fatalf("args=%v want exit 2 + zero calls, got code=%d called=%v stderr=%s", args, code, called, errBuf.String())
			}
		}

		// Advisory lock busy -> exit 1 with zero RunLive calls.
		svcBusy := &fakeEvalService{}
		var out, errBuf bytes.Buffer
		code := runCLI(context.Background(), []string{"--run-live", "--suite=capability"}, &out, &errBuf,
			func(context.Context, bool) (evalRuntime, error) {
				return evalRuntime{
					svc: svcBusy,
					acquireLiveLock: func(context.Context) (func(), bool, error) {
						return nil, false, nil
					},
				}, nil
			})
		if code != 1 || len(svcBusy.liveReqs) != 0 {
			t.Fatalf("busy lock want exit 1 + zero RunLive, got code=%d reqs=%d", code, len(svcBusy.liveReqs))
		}

		// Mid-trial error still outputs partial JSON report to stdout.
		svcErr := &fakeEvalService{}
		_, _ = svcErr.CreateCase(context.Background(), 0, adminevalentity.EvalCase{
			CaseKey: "cap-kb-01", Title: "t", CaseType: adminevalentity.CaseTypeKBRecall, Input: adminevalentity.EvalCaseInput{Prompt: "q"},
		})
		svcErr.runLiveFn = func(req admineval.LiveRunRequest, callIdx int) (adminevalentity.EvalRun, error) {
			if callIdx == 1 {
				return adminevalentity.EvalRun{
					ID: 1, Status: adminevalentity.RunStatusCompleted, Label: req.Label, TotalCases: 1, PassedCases: 1,
					Items: []adminevalentity.EvalRunItem{{CaseKey: "cap-kb-01", Passed: true}},
				}, nil
			}
			return adminevalentity.EvalRun{}, errors.New("upstream unavailable")
		}
		out.Reset()
		errBuf.Reset()
		code = runCLI(context.Background(), []string{"--run-live", "--suite=capability", "--trials=2", "--label=part"}, &out, &errBuf,
			func(context.Context, bool) (evalRuntime, error) {
				return evalRuntime{
					svc:             svcErr,
					acquireLiveLock: func(context.Context) (func(), bool, error) { return func() {}, true, nil },
				}, nil
			})
		if code != 1 {
			t.Fatalf("mid-trial error want exit 1, got %d", code)
		}
		var partial evalCLIReport
		if err := json.Unmarshal(out.Bytes(), &partial); err != nil {
			t.Fatalf("expected valid partial JSON report on stdout, err=%v raw=%s", err, out.String())
		}
		if partial.TrialStats == nil || partial.TrialStats.CompletedSlots != 1 || partial.TrialStats.PlannedSlots != 2 {
			t.Fatalf("unexpected partial trialStats: %+v", partial.TrialStats)
		}
	})
}
