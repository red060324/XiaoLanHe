package usecase

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/red060324/XiaoLanHe/internal/admineval/entity"
)

type memEvalStore struct {
	mu       sync.Mutex
	nextCase int64
	nextRun  int64
	nextItem int64
	cases    map[int64]entity.EvalCase
	runs     map[int64]entity.EvalRun
	items    map[int64][]entity.EvalRunItem
}

func newMemEvalStore() *memEvalStore {
	return &memEvalStore{
		cases: map[int64]entity.EvalCase{},
		runs:  map[int64]entity.EvalRun{},
		items: map[int64][]entity.EvalRunItem{},
	}
}

func (m *memEvalStore) CreateCase(_ context.Context, item entity.EvalCase) (entity.EvalCase, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.nextCase++
	item.ID = m.nextCase
	m.cases[item.ID] = item
	return item, nil
}
func (m *memEvalStore) UpdateCase(_ context.Context, item entity.EvalCase) (entity.EvalCase, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.cases[item.ID]; !ok {
		return entity.EvalCase{}, entity.ErrNotFound
	}
	m.cases[item.ID] = item
	return item, nil
}
func (m *memEvalStore) DeleteCase(_ context.Context, id int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.cases[id]; !ok {
		return entity.ErrNotFound
	}
	delete(m.cases, id)
	return nil
}
func (m *memEvalStore) GetCase(_ context.Context, id int64) (entity.EvalCase, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.cases[id]
	if !ok {
		return entity.EvalCase{}, entity.ErrNotFound
	}
	return c, nil
}
func (m *memEvalStore) ListCases(_ context.Context, caseType entity.CaseType, limit int) ([]entity.EvalCase, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []entity.EvalCase
	for _, c := range m.cases {
		if caseType == "" || c.CaseType == caseType {
			out = append(out, c)
		}
	}
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}
func (m *memEvalStore) GetCasesByIDs(_ context.Context, ids []int64) ([]entity.EvalCase, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []entity.EvalCase
	for _, id := range ids {
		if c, ok := m.cases[id]; ok {
			out = append(out, c)
		}
	}
	return out, nil
}
func (m *memEvalStore) PromoteBadcase(_ context.Context, item entity.EvalCase) (entity.EvalCase, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, c := range m.cases {
		if c.Source == item.Source && c.SourceRef == item.SourceRef {
			return c, true, nil
		}
	}
	m.nextCase++
	item.ID = m.nextCase
	m.cases[item.ID] = item
	return item, false, nil
}
func (m *memEvalStore) CreateRun(_ context.Context, run entity.EvalRun) (entity.EvalRun, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.nextRun++
	run.ID = m.nextRun
	m.runs[run.ID] = run
	return run, nil
}
func (m *memEvalStore) AppendRunItem(_ context.Context, item entity.EvalRunItem) (entity.EvalRunItem, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.nextItem++
	item.ID = m.nextItem
	m.items[item.RunID] = append(m.items[item.RunID], item)
	return item, nil
}
func (m *memEvalStore) FinishRun(_ context.Context, run entity.EvalRun) (entity.EvalRun, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	run.FinishedAt = &now
	m.runs[run.ID] = run
	return run, nil
}
func (m *memEvalStore) GetRun(_ context.Context, id int64) (entity.EvalRun, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.runs[id]
	if !ok {
		return entity.EvalRun{}, entity.ErrNotFound
	}
	r.Items = append([]entity.EvalRunItem(nil), m.items[id]...)
	return r, nil
}
func (m *memEvalStore) ListRuns(_ context.Context, runType entity.RunType, limit int) ([]entity.EvalRun, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []entity.EvalRun
	for _, r := range m.runs {
		if runType == "" || r.RunType == runType {
			out = append(out, r)
		}
	}
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}
func (m *memEvalStore) RecoverStaleRuns(_ context.Context) (int64, error) { return 0, nil }
func (m *memEvalStore) QueryBadcases(_ context.Context, _ entity.BadcaseFilter, _, _ time.Time, _, _ string) (entity.BadcaseList, error) {
	return entity.BadcaseList{}, nil
}

type stubAssistantRunner struct {
	fn func(ctx context.Context, prompt string, deepSearch bool) (AssistantEvalOutput, error)
}

func (s stubAssistantRunner) RunAssistant(ctx context.Context, prompt string, deepSearch bool) (AssistantEvalOutput, error) {
	return s.fn(ctx, prompt, deepSearch)
}

type stubKBRunner struct {
	fn func(ctx context.Context, query, mode, gameCode, regionCode string, limit int) (KBSearchOutput, error)
}

func (s stubKBRunner) SearchKnowledge(ctx context.Context, query, mode, gameCode, regionCode string, limit int) (KBSearchOutput, error) {
	return s.fn(ctx, query, mode, gameCode, regionCode, limit)
}

type stubWebRunner struct {
	fn func(ctx context.Context, targetURL string) (WebFetchOutput, error)
}

func (s stubWebRunner) FetchPage(ctx context.Context, targetURL string) (WebFetchOutput, error) {
	return s.fn(ctx, targetURL)
}

type stubPageExt struct {
	fn func(ctx context.Context, query, title, markdown string, targetChars int) (string, error)
}

func (s stubPageExt) ExtractRelevant(ctx context.Context, query, title, markdown string, targetChars int) (string, error) {
	return s.fn(ctx, query, title, markdown, targetChars)
}

type stubPrefRunner struct {
	fn func(ctx context.Context, priorGenres []string, summary, dialogText string) (PreferenceDeltaOutput, error)
}

func (s stubPrefRunner) ExtractPreferences(ctx context.Context, priorGenres []string, summary, dialogText string) (PreferenceDeltaOutput, error) {
	return s.fn(ctx, priorGenres, summary, dialogText)
}

type stubJudgeRunner struct {
	calls atomic.Int32
	fn    func(ctx context.Context, in JudgeInput) (entity.JudgeScore, error)
}

func (s *stubJudgeRunner) Judge(ctx context.Context, in JudgeInput) (entity.JudgeScore, error) {
	s.calls.Add(1)
	return s.fn(ctx, in)
}

func TestServiceLiveEvalScenariosAndGuardrails(t *testing.T) {
	t.Run("assistant_e2e source-aware citation checks (internal passes, uncited web fails)", func(t *testing.T) {
		store := newMemEvalStore()
		svc := NewService(store, ServiceConfig{}).WithAssistantRunner(stubAssistantRunner{
			fn: func(_ context.Context, prompt string, _ bool) (AssistantEvalOutput, error) {
				if strings.Contains(prompt, "价格") {
					return AssistantEvalOutput{
						Text: "国区现价 268 元", Tier: "T1_CATALOG_FACT", SkillID: "generic_qa", Route: "EVIDENCE_ANSWER",
						EvidenceCount: 1, CitableEvidenceCount: 0, SourceCounts: map[string]int{"catalog": 1},
					}, nil
				}
				return AssistantEvalOutput{
					Text: "未附引用的外网回答", Tier: "T2_RESEARCH", SkillID: "research_guide", Route: "EVIDENCE_ANSWER",
					EvidenceCount: 2, CitableEvidenceCount: 2, SourceCounts: map[string]int{"web": 2},
					CitationCount: 0, ValidCitationCount: 0,
				}, nil
			},
		})

		// Pure catalog answer (CitableEvidenceCount == 0): citationApplicable=false -> PASS
		run1, err := svc.RunLive(context.Background(), 1, LiveRunRequest{
			Mode: "single", CaseType: entity.CaseTypeAssistantE2E,
			Input: entity.EvalCaseInput{Prompt: "黑神话价格"}, Expected: entity.EvalCaseExpected{ExpectedTier: "T1_CATALOG_FACT", ExpectedKeywords: []string{"268"}},
		})
		if err != nil || !run1.Items[0].Passed || run1.Items[0].Metrics["citationApplicable"] != false {
			t.Fatalf("pure internal answer should pass without web citations: run=%+v err=%v", run1, err)
		}

		// Citable web answer with 0 citations: citationApplicable=true -> citationValid=false -> FAIL
		run2, err := svc.RunLive(context.Background(), 1, LiveRunRequest{
			Mode: "single", CaseType: entity.CaseTypeAssistantE2E,
			Input: entity.EvalCaseInput{Prompt: "Apex 最新赛季"},
		})
		if err != nil || run2.Items[0].Passed || run2.Items[0].Metrics["citationApplicable"] != true || run2.Items[0].Metrics["citationValid"] != false {
			t.Fatalf("uncited web answer must fail citationValid: run=%+v err=%v", run2, err)
		}
	})

	t.Run("kb_recall reports hitCount, kindCounts, uniqueSources and respects 8s timeout", func(t *testing.T) {
		store := newMemEvalStore()
		svc := NewService(store, ServiceConfig{KBRecallTimeout: 50 * time.Millisecond}).WithKnowledgeRunner(stubKBRunner{
			fn: func(ctx context.Context, query, mode, _, _ string, _ int) (KBSearchOutput, error) {
				if strings.Contains(query, "slow") {
					<-ctx.Done()
					return KBSearchOutput{}, ctx.Err()
				}
				return KBSearchOutput{
					Mode: mode,
					Items: []KBSearchItem{
						{Kind: "chunk", SourceKey: "doc-1", Text: "紫云山先打黑手道人"},
						{Kind: "entity", SourceKey: "doc-2", Text: "黑手道人"},
					},
					KindCounts:    map[string]int{"chunk": 1, "entity": 1},
					UniqueSources: 2,
				}, nil
			},
		})

		run, err := svc.RunLive(context.Background(), 1, LiveRunRequest{
			Mode: "single", CaseType: entity.CaseTypeKBRecall,
			Input: entity.EvalCaseInput{Prompt: "紫云山", KBMode: "mix", KBLimit: 5}, Expected: entity.EvalCaseExpected{ExpectedKeywords: []string{"黑手道人"}},
		})
		if err != nil || !run.Items[0].Passed || run.Items[0].Metrics["hitCount"] != 2 || run.Items[0].Metrics["uniqueSources"] != 2 {
			t.Fatalf("unexpected kb_recall result: %+v err=%v", run, err)
		}

		timeoutRun, err := svc.RunLive(context.Background(), 1, LiveRunRequest{
			Mode: "single", CaseType: entity.CaseTypeKBRecall,
			Input: entity.EvalCaseInput{Prompt: "slow query", KBMode: "mix"},
		})
		if err != nil || timeoutRun.Items[0].Passed || timeoutRun.Items[0].ErrorClass != "deadline" {
			t.Fatalf("expected deadline errorClass on slow kb_recall: %+v err=%v", timeoutRun, err)
		}
	})

	t.Run("web_extract handles SSRF, empty_shell, optional extractQuery and preference_extract", func(t *testing.T) {
		store := newMemEvalStore()
		svc := NewService(store, ServiceConfig{}).
			WithWebFetchRunner(stubWebRunner{
				fn: func(_ context.Context, targetURL string) (WebFetchOutput, error) {
					switch {
					case strings.Contains(targetURL, "169.254.169.254"):
						return WebFetchOutput{SSRFBlocked: true, ErrorClass: "forbidden"}, errors.New("blocked")
					case strings.Contains(targetURL, "shell"):
						return WebFetchOutput{EmptyShell: true, ErrorClass: "empty_shell"}, errors.New("empty")
					default:
						return WebFetchOutput{URL: targetURL, Title: "EA", Provider: "tavily", Markdown: strings.Repeat("Season 31 ranked patch notes. ", 20)}, nil
					}
				},
			}).
			WithPageExtractor(stubPageExt{
				fn: func(_ context.Context, _, _, _ string, _ int) (string, error) {
					return strings.Repeat("Season 31 ranked changes summary. ", 6), nil
				},
			}).
			WithPreferenceRunner(stubPrefRunner{
				fn: func(_ context.Context, _ []string, _, _ string) (PreferenceDeltaOutput, error) {
					return PreferenceDeltaOutput{AddGenres: []string{"roguelike"}, AddPlatforms: []string{"Steam"}, AddDisliked: []string{"soulslike"}}, nil
				},
			})

		ssrfRun, _ := svc.RunLive(context.Background(), 1, LiveRunRequest{Mode: "single", CaseType: entity.CaseTypeWebExtract, Input: entity.EvalCaseInput{URL: "http://169.254.169.254/latest"}})
		if ssrfRun.Items[0].ErrorClass != "forbidden" || ssrfRun.Items[0].Metrics["ssrfBlocked"] != true {
			t.Fatalf("expected SSRF forbidden: %+v", ssrfRun.Items[0])
		}
		shellRun, _ := svc.RunLive(context.Background(), 1, LiveRunRequest{Mode: "single", CaseType: entity.CaseTypeWebExtract, Input: entity.EvalCaseInput{URL: "https://shell.example/a"}})
		if shellRun.Items[0].ErrorClass != "empty_shell" || shellRun.Items[0].Metrics["emptyShell"] != true {
			t.Fatalf("expected empty_shell: %+v", shellRun.Items[0])
		}
		okWebRun, _ := svc.RunLive(context.Background(), 1, LiveRunRequest{
			Mode: "single", CaseType: entity.CaseTypeWebExtract,
			Input:    entity.EvalCaseInput{URL: "https://ea.example/news", ExtractQuery: "Season 31"},
			Expected: entity.EvalCaseExpected{ExpectedKeywords: []string{"Season 31"}},
		})
		if !okWebRun.Items[0].Passed || okWebRun.Items[0].Metrics["extractedChars"] == nil {
			t.Fatalf("expected web_extract with page extraction to pass: %+v", okWebRun.Items[0])
		}

		prefRun, _ := svc.RunLive(context.Background(), 1, LiveRunRequest{
			Mode: "single", CaseType: entity.CaseTypePreferenceExtract,
			Input:    entity.EvalCaseInput{DialogText: "用户：喜欢 Steam 肉鸽，不想玩魂类"},
			Expected: entity.EvalCaseExpected{ExpectedGenres: []string{"roguelike"}, ExpectedPlatforms: []string{"Steam"}, ExpectedDisliked: []string{"soulslike"}},
		})
		if !prefRun.Items[0].Passed {
			t.Fatalf("expected preference_extract to pass: %+v", prefRun.Items[0])
		}
	})

	t.Run("LLM-as-a-Judge default off, valid 1-5 + >300 truncation, error degradation, and empty-output skip", func(t *testing.T) {
		store := newMemEvalStore()
		judge := &stubJudgeRunner{}
		svc := NewService(store, ServiceConfig{}).
			WithAssistantRunner(stubAssistantRunner{
				fn: func(_ context.Context, prompt string, _ bool) (AssistantEvalOutput, error) {
					if prompt == "empty" {
						return AssistantEvalOutput{Text: "", Tier: "T0_DIRECT", Route: "DIRECT_CHAT"}, nil
					}
					return AssistantEvalOutput{Text: "完整回答内容", Tier: "T0_DIRECT", Route: "DIRECT_CHAT"}, nil
				},
			}).
			WithJudgeRunner(judge)

		// Default off -> 0 judge calls.
		_, _ = svc.RunLive(context.Background(), 1, LiveRunRequest{Mode: "single", CaseType: entity.CaseTypeAssistantE2E, Input: entity.EvalCaseInput{Prompt: "hello"}})
		if judge.calls.Load() != 0 {
			t.Fatalf("expected 0 judge calls when enableJudge=false, got %d", judge.calls.Load())
		}

		// Empty output -> skips judge even when enableJudge=true.
		_, _ = svc.RunLive(context.Background(), 1, LiveRunRequest{Mode: "single", EnableJudge: true, CaseType: entity.CaseTypeAssistantE2E, Input: entity.EvalCaseInput{Prompt: "empty"}})
		if judge.calls.Load() != 0 {
			t.Fatalf("expected judge skipped on empty output, got %d", judge.calls.Load())
		}

		// Judge failure degrades to judgeError without failing primary Passed=true.
		judge.fn = func(_ context.Context, _ JudgeInput) (entity.JudgeScore, error) {
			return entity.JudgeScore{}, errors.New("upstream unavailable")
		}
		errRun, _ := svc.RunLive(context.Background(), 1, LiveRunRequest{Mode: "single", EnableJudge: true, CaseType: entity.CaseTypeAssistantE2E, Input: entity.EvalCaseInput{Prompt: "hello"}})
		if !errRun.Items[0].Passed || errRun.Items[0].Judge == nil || errRun.Items[0].Judge.Error == "" {
			t.Fatalf("judge error must not fail primary deterministic result: %+v", errRun.Items[0])
		}

		// Out-of-range judge score (6) degrades to invalid_input judgeError.
		judge.fn = func(_ context.Context, _ JudgeInput) (entity.JudgeScore, error) {
			return entity.JudgeScore{Faithfulness: 6, Relevance: 5, Completeness: 5}, nil
		}
		badScoreRun, _ := svc.RunLive(context.Background(), 1, LiveRunRequest{Mode: "single", EnableJudge: true, CaseType: entity.CaseTypeAssistantE2E, Input: entity.EvalCaseInput{Prompt: "hello"}})
		if !badScoreRun.Items[0].Passed || badScoreRun.Items[0].Judge == nil || badScoreRun.Items[0].Judge.Error != "invalid_input" {
			t.Fatalf("out-of-range judge score must record judgeError=invalid_input: %+v", badScoreRun.Items[0])
		}

		// Valid judge score truncates rationale >300 runes.
		judge.fn = func(_ context.Context, _ JudgeInput) (entity.JudgeScore, error) {
			return entity.JudgeScore{Faithfulness: 5, Relevance: 4, Completeness: 5, Rationale: strings.Repeat("评", 350), Model: "qwen-fast"}, nil
		}
		goodRun, _ := svc.RunLive(context.Background(), 1, LiveRunRequest{Mode: "single", EnableJudge: true, CaseType: entity.CaseTypeAssistantE2E, Input: entity.EvalCaseInput{Prompt: "hello"}})
		if goodRun.Items[0].Judge == nil || goodRun.Items[0].Judge.Error != "" || utf8.RuneCountInString(goodRun.Items[0].Judge.Rationale) > entity.MaxJudgeRationaleRunes {
			t.Fatalf("unexpected valid judge result: %+v", goodRun.Items[0].Judge)
		}

		// Long primary output (>4000 runes) passes untruncated to JudgeRunner while DB OutputPreview stays capped at 4000.
		longAnswer := strings.Repeat("详", 4500)
		var capturedJudgeOutput string
		longSvc := NewService(newMemEvalStore(), ServiceConfig{}).
			WithAssistantRunner(stubAssistantRunner{
				fn: func(_ context.Context, _ string, _ bool) (AssistantEvalOutput, error) {
					return AssistantEvalOutput{Text: longAnswer, Tier: "T4_DEEP_SEARCH", Route: "EVIDENCE_ANSWER"}, nil
				},
			}).
			WithJudgeRunner(&stubJudgeRunner{
				fn: func(_ context.Context, in JudgeInput) (entity.JudgeScore, error) {
					capturedJudgeOutput = in.Output
					return entity.JudgeScore{Faithfulness: 5, Relevance: 5, Completeness: 5, Rationale: "完整无截断", Model: "qwen-fast"}, nil
				},
			})
		longRun, err := longSvc.RunLive(context.Background(), 1, LiveRunRequest{Mode: "single", EnableJudge: true, CaseType: entity.CaseTypeAssistantE2E, Input: entity.EvalCaseInput{Prompt: "深度对比"}})
		if err != nil {
			t.Fatalf("longRun err=%v", err)
		}
		if utf8.RuneCountInString(capturedJudgeOutput) != 4500 {
			t.Fatalf("expected untruncated 4500-rune output passed to JudgeRunner, got %d runes", utf8.RuneCountInString(capturedJudgeOutput))
		}
		if utf8.RuneCountInString(longRun.Items[0].OutputPreview) != entity.MaxOutputPreviewRunes {
			t.Fatalf("expected persisted OutputPreview capped at %d runes, got %d", entity.MaxOutputPreviewRunes, utf8.RuneCountInString(longRun.Items[0].OutputPreview))
		}
	})

	t.Run("batch caps (>10 and deepSearch>3), sequential max concurrency=1, output_preview<=4000, 409 lock + release, cancel & batch_timeout", func(t *testing.T) {
		store := newMemEvalStore()
		var ids []int64
		var deepIDs []int64
		for i := 0; i < 11; i++ {
			c, _ := store.CreateCase(context.Background(), entity.EvalCase{
				CaseKey: "c-" + string(rune('a'+i)), Title: "case", CaseType: entity.CaseTypeAssistantE2E,
				Input: entity.EvalCaseInput{Prompt: "q"},
			})
			ids = append(ids, c.ID)
		}
		for i := 0; i < 4; i++ {
			c, _ := store.CreateCase(context.Background(), entity.EvalCase{
				CaseKey: "ds-" + string(rune('a'+i)), Title: "deep", CaseType: entity.CaseTypeAssistantE2E,
				Input: entity.EvalCaseInput{Prompt: "q", DeepSearch: true},
			})
			deepIDs = append(deepIDs, c.ID)
		}

		var inflight atomic.Int32
		var maxInflight atomic.Int32
		blockCh := make(chan struct{})
		startedCh := make(chan struct{}, 1)
		svc := NewService(store, ServiceConfig{BatchOverallTimeout: 80 * time.Millisecond}).WithAssistantRunner(stubAssistantRunner{
			fn: func(ctx context.Context, prompt string, _ bool) (AssistantEvalOutput, error) {
				cur := inflight.Add(1)
				for {
					prev := maxInflight.Load()
					if cur <= prev || maxInflight.CompareAndSwap(prev, cur) {
						break
					}
				}
				defer inflight.Add(-1)
				if prompt == "block" {
					select {
					case startedCh <- struct{}{}:
					default:
					}
					select {
					case <-blockCh:
					case <-ctx.Done():
						return AssistantEvalOutput{}, ctx.Err()
					}
				}
				if prompt == "slow_batch" {
					select {
					case <-time.After(60 * time.Millisecond):
					case <-ctx.Done():
						return AssistantEvalOutput{}, ctx.Err()
					}
				}
				return AssistantEvalOutput{Text: strings.Repeat("长", 4500), Tier: "T0_DIRECT", Route: "DIRECT_CHAT"}, nil
			},
		})

		// >10 batch rejected with ErrInvalidInput
		if _, err := svc.RunLive(context.Background(), 1, LiveRunRequest{Mode: "batch", CaseIDs: ids}); !errors.Is(err, entity.ErrInvalidInput) {
			t.Fatalf("expected ErrInvalidInput for 11 cases, got %v", err)
		}
		// >3 deepSearch batch rejected with ErrInvalidInput
		if _, err := svc.RunLive(context.Background(), 1, LiveRunRequest{Mode: "batch", CaseIDs: deepIDs}); !errors.Is(err, entity.ErrInvalidInput) {
			t.Fatalf("expected ErrInvalidInput for 4 deepSearch cases, got %v", err)
		}

		// Valid 3-case sequential batch: maxInflight == 1, output_preview <= 4000
		batchRun, err := svc.RunLive(context.Background(), 1, LiveRunRequest{Mode: "batch", CaseIDs: ids[:3]})
		if err != nil || len(batchRun.Items) != 3 || maxInflight.Load() != 1 {
			t.Fatalf("sequential batch failed: err=%v items=%d maxInflight=%d", err, len(batchRun.Items), maxInflight.Load())
		}
		if utf8.RuneCountInString(batchRun.Items[0].OutputPreview) > entity.MaxOutputPreviewRunes {
			t.Fatalf("output_preview exceeded 4000 runes: %d", utf8.RuneCountInString(batchRun.Items[0].OutputPreview))
		}

		// Single-active lock: concurrent live run returns ErrLiveRunBusy without creating a dirty run row; lock released on cancel.
		runsBefore := len(store.runs)
		cancelCtx, cancelFirst := context.WithCancel(context.Background())
		doneFirst := make(chan entity.EvalRun, 1)
		go func() {
			r, _ := svc.RunLive(cancelCtx, 1, LiveRunRequest{Mode: "single", CaseType: entity.CaseTypeAssistantE2E, Input: entity.EvalCaseInput{Prompt: "block"}})
			doneFirst <- r
		}()
		<-startedCh
		if _, busyErr := svc.RunLive(context.Background(), 1, LiveRunRequest{Mode: "single", CaseType: entity.CaseTypeAssistantE2E, Input: entity.EvalCaseInput{Prompt: "q"}}); !errors.Is(busyErr, entity.ErrLiveRunBusy) {
			t.Fatalf("expected ErrLiveRunBusy on concurrent live run, got %v", busyErr)
		}
		if len(store.runs) != runsBefore+1 {
			t.Fatalf("rejected 409 run must not create dirty eval_run row: before=%d now=%d", runsBefore, len(store.runs))
		}
		cancelFirst()
		cancelledRun := <-doneFirst
		if cancelledRun.Status != entity.RunStatusCancelled {
			t.Fatalf("cancelled run status=%s, want cancelled", cancelledRun.Status)
		}
		// Lock must be released so subsequent run succeeds!
		afterRun, afterErr := svc.RunLive(context.Background(), 1, LiveRunRequest{Mode: "single", CaseType: entity.CaseTypeAssistantE2E, Input: entity.EvalCaseInput{Prompt: "q"}})
		if afterErr != nil || afterRun.Status != entity.RunStatusCompleted {
			t.Fatalf("expected lock released after cancel: run=%+v err=%v", afterRun, afterErr)
		}

		// Batch overall timeout -> status=failed, summary.error=batch_timeout, completed items preserved!
		slow1, _ := store.CreateCase(context.Background(), entity.EvalCase{CaseKey: "s1", Title: "s1", CaseType: entity.CaseTypeAssistantE2E, Input: entity.EvalCaseInput{Prompt: "slow_batch"}})
		slow2, _ := store.CreateCase(context.Background(), entity.EvalCase{CaseKey: "s2", Title: "s2", CaseType: entity.CaseTypeAssistantE2E, Input: entity.EvalCaseInput{Prompt: "slow_batch"}})
		slow3, _ := store.CreateCase(context.Background(), entity.EvalCase{CaseKey: "s3", Title: "s3", CaseType: entity.CaseTypeAssistantE2E, Input: entity.EvalCaseInput{Prompt: "slow_batch"}})
		timedOutRun, err := svc.RunLive(context.Background(), 1, LiveRunRequest{Mode: "batch", CaseIDs: []int64{slow1.ID, slow2.ID, slow3.ID}})
		if err != nil || timedOutRun.Status != entity.RunStatusFailed || timedOutRun.Summary["error"] != "batch_timeout" || len(timedOutRun.Items) == 0 {
			t.Fatalf("expected partial failed batch_timeout run: run=%+v err=%v", timedOutRun, err)
		}
	})
}

func TestCompareRunsDiffAndValidation(t *testing.T) {
	store := newMemEvalStore()
	svc := NewService(store, ServiceConfig{})
	rBase, _ := store.CreateRun(context.Background(), entity.EvalRun{RunType: entity.RunTypeLiveBatch, Status: entity.RunStatusCompleted, PassRate: 0.5})
	rTarget, _ := store.CreateRun(context.Background(), entity.EvalRun{RunType: entity.RunTypeLiveBatch, Status: entity.RunStatusCompleted, PassRate: 0.75})
	rOtherType, _ := store.CreateRun(context.Background(), entity.EvalRun{RunType: entity.RunTypeOfflineSuite, Status: entity.RunStatusCompleted, PassRate: 1.0})

	_, _ = store.AppendRunItem(context.Background(), entity.EvalRunItem{RunID: rBase.ID, CaseKey: "k-reg", Title: "reg", Passed: true, LatencyMS: 100, Judge: &entity.JudgeScore{Average: 4.5}})
	_, _ = store.AppendRunItem(context.Background(), entity.EvalRunItem{RunID: rBase.ID, CaseKey: "k-imp", Title: "imp", Passed: false, LatencyMS: 200})
	_, _ = store.AppendRunItem(context.Background(), entity.EvalRunItem{RunID: rBase.ID, CaseKey: "k-same", Title: "same", Passed: true, LatencyMS: 100})
	_, _ = store.AppendRunItem(context.Background(), entity.EvalRunItem{RunID: rBase.ID, CaseKey: "k-rem", Title: "rem", Passed: true, LatencyMS: 100})

	_, _ = store.AppendRunItem(context.Background(), entity.EvalRunItem{RunID: rTarget.ID, CaseKey: "k-reg", Title: "reg", Passed: false, LatencyMS: 120})
	_, _ = store.AppendRunItem(context.Background(), entity.EvalRunItem{RunID: rTarget.ID, CaseKey: "k-imp", Title: "imp", Passed: true, LatencyMS: 150})
	_, _ = store.AppendRunItem(context.Background(), entity.EvalRunItem{RunID: rTarget.ID, CaseKey: "k-same", Title: "same", Passed: true, LatencyMS: 100})
	_, _ = store.AppendRunItem(context.Background(), entity.EvalRunItem{RunID: rTarget.ID, CaseKey: "k-add", Title: "add", Passed: true, LatencyMS: 90})

	// Cross run_type comparison rejected with ErrInvalidInput (400).
	if _, err := svc.CompareRuns(context.Background(), rBase.ID, rOtherType.ID); !errors.Is(err, entity.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput on cross run_type compare, got %v", err)
	}
	// Missing run rejected with ErrNotFound (404).
	if _, err := svc.CompareRuns(context.Background(), rBase.ID, 9999); !errors.Is(err, entity.ErrNotFound) {
		t.Fatalf("expected ErrNotFound on missing run, got %v", err)
	}

	comp, err := svc.CompareRuns(context.Background(), rBase.ID, rTarget.ID)
	if err != nil {
		t.Fatalf("CompareRuns err=%v", err)
	}
	if comp.RegressedCount != 1 || comp.ImprovedCount != 1 || comp.UnchangedCount != 1 || comp.AddedCount != 1 || comp.RemovedCount != 1 {
		t.Fatalf("unexpected compare counts: %+v", comp)
	}
	// Only base run had Judge scores -> JudgeAvgDelta must be nil!
	if comp.JudgeAvgDelta != nil {
		t.Fatalf("expected JudgeAvgDelta=nil when only one run has Judge scores, got %v", *comp.JudgeAvgDelta)
	}
}
