package entry

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/ut"

	"github.com/red060324/XiaoLanHe/internal/admineval/entity"
	admineval "github.com/red060324/XiaoLanHe/internal/admineval/usecase"
	"github.com/red060324/XiaoLanHe/internal/platform/auth"
)

type stubAuth struct{}

func (stubAuth) Authenticate(_ context.Context, token string) (auth.Principal, error) {
	switch token {
	case "admin-tok":
		return auth.Principal{UserID: 1, Role: auth.RoleAdmin, Username: "admin"}, nil
	case "user-tok":
		return auth.Principal{UserID: 2, Role: auth.RoleUser, Username: "player"}, nil
	default:
		return auth.Principal{}, auth.ErrUnauthenticated
	}
}

type httpTestStore struct {
	mu       sync.Mutex
	failNext error
	nextCase int64
	nextRun  int64
	cases    map[int64]entity.EvalCase
	runs     map[int64]entity.EvalRun
	items    map[int64][]entity.EvalRunItem
}

func newHTTPTestStore() *httpTestStore {
	return &httpTestStore{
		cases: map[int64]entity.EvalCase{},
		runs:  map[int64]entity.EvalRun{},
		items: map[int64][]entity.EvalRunItem{},
	}
}

func (s *httpTestStore) CreateCase(_ context.Context, item entity.EvalCase) (entity.EvalCase, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failNext != nil {
		err := s.failNext
		s.failNext = nil
		return entity.EvalCase{}, err
	}
	s.nextCase++
	item.ID = s.nextCase
	s.cases[item.ID] = item
	return item, nil
}
func (s *httpTestStore) UpdateCase(_ context.Context, item entity.EvalCase) (entity.EvalCase, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.cases[item.ID]; !ok {
		return entity.EvalCase{}, entity.ErrNotFound
	}
	s.cases[item.ID] = item
	return item, nil
}
func (s *httpTestStore) DeleteCase(_ context.Context, id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.cases[id]; !ok {
		return entity.ErrNotFound
	}
	delete(s.cases, id)
	return nil
}
func (s *httpTestStore) GetCase(_ context.Context, id int64) (entity.EvalCase, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.cases[id]
	if !ok {
		return entity.EvalCase{}, entity.ErrNotFound
	}
	return c, nil
}
func (s *httpTestStore) ListCases(_ context.Context, _ entity.CaseType, _ int) ([]entity.EvalCase, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failNext != nil {
		err := s.failNext
		s.failNext = nil
		return nil, err
	}
	out := make([]entity.EvalCase, 0, len(s.cases))
	for _, c := range s.cases {
		out = append(out, c)
	}
	return out, nil
}
func (s *httpTestStore) GetCasesByIDs(_ context.Context, ids []int64) ([]entity.EvalCase, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []entity.EvalCase
	for _, id := range ids {
		if c, ok := s.cases[id]; ok {
			out = append(out, c)
		}
	}
	return out, nil
}
func (s *httpTestStore) PromoteBadcase(_ context.Context, item entity.EvalCase) (entity.EvalCase, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range s.cases {
		if c.SourceRef == item.SourceRef {
			return c, true, nil
		}
	}
	s.nextCase++
	item.ID = s.nextCase
	s.cases[item.ID] = item
	return item, false, nil
}
func (s *httpTestStore) CreateRun(_ context.Context, run entity.EvalRun) (entity.EvalRun, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.nextRun++
	run.ID = s.nextRun
	s.runs[run.ID] = run
	return run, nil
}
func (s *httpTestStore) AppendRunItem(_ context.Context, item entity.EvalRunItem) (entity.EvalRunItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item.ID = int64(len(s.items[item.RunID]) + 1)
	s.items[item.RunID] = append(s.items[item.RunID], item)
	return item, nil
}
func (s *httpTestStore) FinishRun(_ context.Context, run entity.EvalRun) (entity.EvalRun, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.runs[run.ID] = run
	return run, nil
}
func (s *httpTestStore) GetRun(_ context.Context, id int64) (entity.EvalRun, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.runs[id]
	if !ok {
		return entity.EvalRun{}, entity.ErrNotFound
	}
	r.Items = append([]entity.EvalRunItem(nil), s.items[id]...)
	return r, nil
}
func (s *httpTestStore) ListRuns(_ context.Context, _ entity.RunType, _ int) ([]entity.EvalRun, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []entity.EvalRun
	for _, r := range s.runs {
		out = append(out, r)
	}
	return out, nil
}
func (s *httpTestStore) RecoverStaleRuns(_ context.Context) (int64, error) { return 0, nil }
func (s *httpTestStore) QueryBadcases(_ context.Context, filter entity.BadcaseFilter, _, _ time.Time, start, end string) (entity.BadcaseList, error) {
	return entity.BadcaseList{Summary: entity.BadcaseSummary{Window: filter.Window, RangeStart: start, RangeEnd: end, ReasonCounts: map[string]int64{}}}, nil
}

type stubOffline struct{}

func (stubOffline) RunOffline(_ context.Context) (admineval.OfflineEvalResult, error) {
	return admineval.OfflineEvalResult{
		Passed: true, TotalCases: 70, PassedCases: 70, PassRate: 1.0, DatasetVersion: "v1",
		Items: []admineval.OfflineCaseResult{{CaseKey: "c1", Category: "inline_citations", Passed: true}},
	}, nil
}

type blockingAssistantRunner struct {
	started chan struct{}
	release chan struct{}
}

func (b *blockingAssistantRunner) RunAssistant(ctx context.Context, _ string, _ bool) (admineval.AssistantEvalOutput, error) {
	select {
	case b.started <- struct{}{}:
	default:
	}
	select {
	case <-b.release:
		return admineval.AssistantEvalOutput{Text: "ok", Tier: "T2_RESEARCH", Route: "EVIDENCE_ANSWER"}, nil
	case <-ctx.Done():
		return admineval.AssistantEvalOutput{}, ctx.Err()
	}
}

func TestAdminEvalHTTPSecurityOriginNoStoreAndCRUD(t *testing.T) {
	store := newHTTPTestStore()
	blocker := &blockingAssistantRunner{started: make(chan struct{}, 1), release: make(chan struct{})}
	svc := admineval.NewService(store, admineval.ServiceConfig{}).
		WithOfflineEvaluator(stubOffline{}).
		WithAssistantRunner(blocker)
	h := server.Default()
	NewHTTP(svc, stubAuth{}, "https://admin.xiaolanhe.test").Register(h)

	assertNoStore := func(t *testing.T, resp *ut.ResponseRecorder, wantCode int) {
		t.Helper()
		if resp.Code != wantCode {
			t.Fatalf("status=%d want=%d body=%s", resp.Code, wantCode, resp.Body.String())
		}
		if cc := string(resp.Header().Peek("Cache-Control")); cc != "no-store" {
			t.Fatalf("Cache-Control=%q, want no-store (code=%d)", cc, resp.Code)
		}
	}

	// 1. Anonymous gets 401 + no-store on both read and write (even without Origin!).
	assertNoStore(t, ut.PerformRequest(h.Engine, "GET", "/api/admin/eval/runs", nil), 401)
	assertNoStore(t, ut.PerformRequest(h.Engine, "POST", "/api/admin/eval/cases", &ut.Body{Body: bytes.NewBufferString(`{}`), Len: 2}), 401)

	// 2. Non-admin gets 403 + no-store.
	userCookie := ut.Header{Key: "Cookie", Value: "xlh_session=user-tok"}
	assertNoStore(t, ut.PerformRequest(h.Engine, "GET", "/api/admin/eval/runs", nil, userCookie), 403)
	assertNoStore(t, ut.PerformRequest(h.Engine, "POST", "/api/admin/eval/cases", &ut.Body{Body: bytes.NewBufferString(`{}`), Len: 2}, userCookie), 403)

	// 3. Authenticated admin missing Origin or mismatched Origin gets 403 + no-store with ZERO side effects.
	adminCookie := ut.Header{Key: "Cookie", Value: "xlh_session=admin-tok"}
	validBody := `{"title":"Apex E2E","caseType":"assistant_e2e","input":{"prompt":"Apex 最新赛季"}}`
	assertNoStore(t, ut.PerformRequest(h.Engine, "POST", "/api/admin/eval/cases", &ut.Body{Body: bytes.NewBufferString(validBody), Len: len(validBody)}, adminCookie), 403)
	assertNoStore(t, ut.PerformRequest(h.Engine, "POST", "/api/admin/eval/cases", &ut.Body{Body: bytes.NewBufferString(validBody), Len: len(validBody)}, adminCookie, ut.Header{Key: "Origin", Value: "https://evil.example"}), 403)
	if len(store.cases) != 0 {
		t.Fatalf("rejected Origin requests must have zero side effects, got %d cases", len(store.cases))
	}

	// 4. Authenticated admin with valid Origin completes CRUD + offline + compare + 400/404/503 with no-store & error redaction.
	okOrigin := ut.Header{Key: "Origin", Value: "https://admin.xiaolanhe.test"}
	createResp := ut.PerformRequest(h.Engine, "POST", "/api/admin/eval/cases", &ut.Body{Body: bytes.NewBufferString(validBody), Len: len(validBody)}, adminCookie, okOrigin)
	assertNoStore(t, createResp, 201)

	var created struct {
		Item entity.EvalCase `json:"item"`
	}
	_ = json.Unmarshal(createResp.Body.Bytes(), &created)
	if created.Item.ID <= 0 {
		t.Fatalf("missing created case ID: %s", createResp.Body.String())
	}

	assertNoStore(t, ut.PerformRequest(h.Engine, "GET", "/api/admin/eval/cases", nil, adminCookie), 200)
	assertNoStore(t, ut.PerformRequest(h.Engine, "GET", "/api/admin/eval/runs/9999", nil, adminCookie), 404)
	assertNoStore(t, ut.PerformRequest(h.Engine, "GET", "/api/admin/eval/badcases?window=invalid", nil, adminCookie), 400)

	// Offline runs & compare
	r1 := ut.PerformRequest(h.Engine, "POST", "/api/admin/eval/runs/offline", &ut.Body{Body: bytes.NewBufferString(`{"label":"r1"}`), Len: 14}, adminCookie, okOrigin)
	assertNoStore(t, r1, 200)
	r2 := ut.PerformRequest(h.Engine, "POST", "/api/admin/eval/runs/offline", &ut.Body{Body: bytes.NewBufferString(`{"label":"r2"}`), Len: 14}, adminCookie, okOrigin)
	assertNoStore(t, r2, 200)
	assertNoStore(t, ut.PerformRequest(h.Engine, "GET", "/api/admin/eval/compare?baseRunId=1&targetRunId=2", nil, adminCookie), 200)

	// 503 dependency error redacts raw secret DB string & keeps no-store.
	store.failNext = errors.New("postgres://xlh:super_secret_password@db:5432/xlh connection refused")
	err503 := ut.PerformRequest(h.Engine, "GET", "/api/admin/eval/cases", nil, adminCookie)
	assertNoStore(t, err503, 503)
	if strings.Contains(err503.Body.String(), "super_secret_password") {
		t.Fatalf("503 response leaked raw dependency secret: %s", err503.Body.String())
	}

	// 409 Conflict (live_eval_busy) keeps Cache-Control: no-store while first live run is active.
	livePayload := `{"caseType":"assistant_e2e","input":{"prompt":"Apex 最新赛季"}}`
	firstDone := make(chan *ut.ResponseRecorder, 1)
	go func() {
		firstDone <- ut.PerformRequest(h.Engine, "POST", "/api/admin/eval/runs/live", &ut.Body{Body: bytes.NewBufferString(livePayload), Len: len(livePayload)}, adminCookie, okOrigin)
	}()
	<-blocker.started
	busyResp := ut.PerformRequest(h.Engine, "POST", "/api/admin/eval/runs/live", &ut.Body{Body: bytes.NewBufferString(livePayload), Len: len(livePayload)}, adminCookie, okOrigin)
	assertNoStore(t, busyResp, 409)
	if !strings.Contains(busyResp.Body.String(), "live_eval_busy") {
		t.Fatalf("expected live_eval_busy code in 409 response, got %s", busyResp.Body.String())
	}
	close(blocker.release)
	assertNoStore(t, <-firstDone, 200)
}
