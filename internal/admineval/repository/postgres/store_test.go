package postgres

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	pgadapter "github.com/red060324/XiaoLanHe/internal/adapter/postgres"
	"github.com/red060324/XiaoLanHe/internal/admineval/entity"
	pgmigrations "github.com/red060324/XiaoLanHe/migrations/postgres"
)

func TestMapQueryError57014(t *testing.T) {
	pgTimeout := &pgconn.PgError{Code: pgCodeQueryCanceled, Message: "canceling statement due to statement timeout"}
	got := mapQueryError("query badcases", pgTimeout)
	if !errors.Is(got, context.DeadlineExceeded) {
		t.Fatalf("expected context.DeadlineExceeded for SQLSTATE 57014, got %v", got)
	}
	other := mapQueryError("query badcases", &pgconn.PgError{Code: "42P01", Message: "undefined table"})
	if errors.Is(other, context.DeadlineExceeded) {
		t.Fatalf("did not expect DeadlineExceeded for non-57014 error: %v", other)
	}
}

func openIsolatedAdminEvalDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := strings.TrimSpace(os.Getenv("XLH_POSTGRES_TEST_DSN"))
	if dsn == "" {
		t.Skip("XLH_POSTGRES_TEST_DSN is not set")
	}
	ctx := context.Background()
	pool, err := pgadapter.Open(ctx, dsn, pgadapter.Options{AllowInsecure: true})
	if err != nil {
		t.Fatalf("open postgres: %v", err)
	}
	t.Cleanup(pool.Close)
	if err := pgadapter.Migrate(ctx, pool, pgmigrations.Files, pgadapter.MigrationOptions{}); err != nil {
		t.Fatalf("first migrate: %v", err)
	}
	if err := pgadapter.Migrate(ctx, pool, pgmigrations.Files, pgadapter.MigrationOptions{}); err != nil {
		t.Fatalf("second idempotent migrate: %v", err)
	}
	return pool
}

func TestAdminEvalMigrationAndStoreIntegration(t *testing.T) {
	pool := openIsolatedAdminEvalDB(t)
	ctx := context.Background()

	// Directly re-execute 006_admin_eval.sql DDL against the already-migrated DB
	// to prove IF NOT EXISTS idempotency (not skipped by schema_migration).
	ddl, err := pgmigrations.Files.ReadFile("006_admin_eval.sql")
	if err != nil {
		t.Fatalf("read 006_admin_eval.sql: %v", err)
	}
	if _, err := pool.Exec(ctx, string(ddl)); err != nil {
		t.Fatalf("direct DDL re-execution must be idempotent, got %v", err)
	}

	_, err = pool.Exec(ctx, `TRUNCATE TABLE eval_run_item, eval_run, eval_case RESTART IDENTITY CASCADE`)
	if err != nil {
		t.Fatalf("truncate eval tables: %v", err)
	}

	store := NewStore(pool)

	// DB CHECK constraint rejects oversized JSONB and output_preview directly.
	oversized := `{"k":"` + strings.Repeat("a", 17000) + `"}`
	if _, err := pool.Exec(ctx, `INSERT INTO eval_case(case_key, title, case_type, input_json) VALUES ('ov-1', 'ov', 'assistant_e2e', $1::jsonb)`, oversized); err == nil {
		t.Fatal("expected DB CHECK constraint to reject >16384 byte input_json")
	}

	// RecoverStaleRuns transitions ONLY running -> failed and leaves completed/cancelled untouched.
	runRunning, err := store.CreateRun(ctx, entity.EvalRun{RunType: entity.RunTypeLiveBatch, Status: entity.RunStatusRunning, Label: "stale"})
	if err != nil {
		t.Fatalf("create running run: %v", err)
	}
	runDone, err := store.CreateRun(ctx, entity.EvalRun{RunType: entity.RunTypeOfflineSuite, Status: entity.RunStatusCompleted, Label: "done"})
	if err != nil {
		t.Fatalf("create completed run: %v", err)
	}
	runCancel, err := store.CreateRun(ctx, entity.EvalRun{RunType: entity.RunTypeLiveSingle, Status: entity.RunStatusCancelled, Label: "cancel"})
	if err != nil {
		t.Fatalf("create cancelled run: %v", err)
	}

	// DB CHECK constraint rejects >4000-char output_preview directly.
	if _, err := pool.Exec(ctx, `INSERT INTO eval_run_item(run_id, case_type, output_preview) VALUES ($1, 'assistant_e2e', $2)`, runDone.ID, strings.Repeat("x", 4001)); err == nil {
		t.Fatal("expected DB CHECK constraint to reject >4000 char output_preview")
	}

	recovered, err := store.RecoverStaleRuns(ctx)
	if err != nil || recovered != 1 {
		t.Fatalf("RecoverStaleRuns recovered=%d err=%v, want 1", recovered, err)
	}
	gotRunning, _ := store.GetRun(ctx, runRunning.ID)
	gotDone, _ := store.GetRun(ctx, runDone.ID)
	gotCancel, _ := store.GetRun(ctx, runCancel.ID)
	if gotRunning.Status != entity.RunStatusFailed || gotRunning.Summary["error"] != "interrupted_by_restart" {
		t.Fatalf("stale run not recovered cleanly: %+v", gotRunning)
	}
	if gotDone.Status != entity.RunStatusCompleted || gotCancel.Status != entity.RunStatusCancelled {
		t.Fatalf("terminal runs were mutated: done=%s cancel=%s", gotDone.Status, gotCancel.Status)
	}
}

func TestAdminEvalBadcaseAndPromoteIntegration(t *testing.T) {
	pool := openIsolatedAdminEvalDB(t)
	ctx := context.Background()

	_, err := pool.Exec(ctx, `TRUNCATE TABLE eval_run_item, eval_run, eval_case, chat_feedback, conversation_message, conversation_session RESTART IDENTITY CASCADE`)
	if err != nil {
		t.Fatalf("truncate tables: %v", err)
	}

	now := time.Now().UTC().Truncate(time.Second)

	// Session 1: exact message_key priority over a newer assistant message within +2s, plus client-UUID fallback & thumbs-up exclusion.
	var sess1 int64
	if err := pool.QueryRow(ctx, `INSERT INTO conversation_session(session_key, title) VALUES ('sess-1', 'Apex') RETURNING id`).Scan(&sess1); err != nil {
		t.Fatalf("insert sess1: %v", err)
	}
	longPrompt := strings.Repeat("问", 450)
	longAnswer := strings.Repeat("答", 650)
	if _, err := pool.Exec(ctx, `INSERT INTO conversation_message(session_id, message_key, role, content, model_name, metadata, created_at) VALUES ($1, 'u1', 'user', $2, '', '{}'::jsonb, $3)`, sess1, longPrompt, now.Add(-10*time.Second)); err != nil {
		t.Fatal(err)
	}
	var amExact int64
	if err := pool.QueryRow(ctx, `INSERT INTO conversation_message(session_id, message_key, role, content, model_name, metadata, created_at) VALUES ($1, 'exact-srv-key', 'assistant', 'exact answer', 'qwen', '{"degraded":true,"degradeReasons":["retrieval_partial"]}'::jsonb, $2) RETURNING id`, sess1, now.Add(-8*time.Second)).Scan(&amExact); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO conversation_message(session_id, message_key, role, content, model_name, metadata, created_at) VALUES ($1, 'u2', 'user', 'second user question', '', '{}'::jsonb, $2)`, sess1, now.Add(-6*time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO conversation_message(session_id, message_key, role, content, model_name, metadata, created_at) VALUES ($1, 'srv-uuid-2', 'assistant', $2, 'qwen', '{}'::jsonb, $3)`, sess1, longAnswer, now.Add(-5*time.Second)); err != nil {
		t.Fatal(err)
	}
	// Exact match feedback (also degraded -> must deduplicate degraded row in kind='all'!)
	if _, err := pool.Exec(ctx, `INSERT INTO chat_feedback(session_key, message_id, user_id, rating, reason, created_at) VALUES ('sess-1', 'exact-srv-key', 42, 'down', 'inaccurate', $1)`, now.Add(-7*time.Second)); err != nil {
		t.Fatal(err)
	}
	// Client UUID feedback (mismatches srv-uuid-2 -> falls back to nearest preceding assistant + user!)
	if _, err := pool.Exec(ctx, `INSERT INTO chat_feedback(session_key, message_id, user_id, rating, reason, created_at) VALUES ('sess-1', 'client-local-uuid-999', 42, 'down', 'missing_source', $1)`, now.Add(-4*time.Second)); err != nil {
		t.Fatal(err)
	}
	// Thumbs-up feedback (must count in summary.FeedbackUp and NEVER appear in badcase items)
	if _, err := pool.Exec(ctx, `INSERT INTO chat_feedback(session_key, message_id, user_id, rating, reason, created_at) VALUES ('sess-1', 'client-up-1', 42, 'up', '', $1)`, now.Add(-3*time.Second)); err != nil {
		t.Fatal(err)
	}

	// Session 2: standalone degraded assistant message with NO preceding user row (no NULL scan error).
	var sess2 int64
	if err := pool.QueryRow(ctx, `INSERT INTO conversation_session(session_key, title) VALUES ('sess-2', 'NoUser') RETURNING id`).Scan(&sess2); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO conversation_message(session_id, message_key, role, content, model_name, metadata, created_at) VALUES ($1, 'deg-only', 'assistant', 'degraded only', 'qwen', '{"degraded":true,"degradeReasons":["triage_fallback"]}'::jsonb, $2)`, sess2, now.Add(-2*time.Second)); err != nil {
		t.Fatal(err)
	}

	store := NewStore(pool)
	list, err := store.QueryBadcases(ctx, entity.BadcaseFilter{
		Window: entity.Window7D,
		Kind:   entity.BadcaseKindAll,
		Limit:  20,
	}, now.Add(-time.Hour), now.Add(time.Hour), "2026-12-17", "2026-12-23")
	if err != nil {
		t.Fatalf("QueryBadcases err=%v", err)
	}

	// Summary checks: 1 up, 2 down; 3 assistant answers, 2 tracked (legacy '{}' untracked), 2 degraded.
	if list.Summary.FeedbackUp != 1 || list.Summary.FeedbackDown != 2 {
		t.Fatalf("unexpected feedback summary: %+v", list.Summary)
	}
	if list.Summary.TotalAnswers != 3 || list.Summary.TrackedAnswers != 2 || list.Summary.DegradedAnswers != 2 {
		t.Fatalf("unexpected degradation summary: %+v", list.Summary)
	}
	// Items: 2 feedback rows + 1 standalone degraded row = 3 (amExact degraded row merged into exact feedback!).
	if len(list.Items) != 3 {
		t.Fatalf("expected 3 deduplicated badcase items, got %d: %+v", len(list.Items), list.Items)
	}
	var sawExact, sawClientFallback, sawDegradedNoUser bool
	for _, it := range list.Items {
		if utf8.RuneCountInString(it.UserPrompt) > entity.MaxBadcasePromptRunes {
			t.Fatalf("userPrompt exceeded 400 runes: %d", utf8.RuneCountInString(it.UserPrompt))
		}
		if utf8.RuneCountInString(it.AnswerPreview) > entity.MaxBadcaseAnswerRunes {
			t.Fatalf("answerPreview exceeded 600 runes: %d", utf8.RuneCountInString(it.AnswerPreview))
		}
		if it.AssistantMessageID == amExact && it.Kind == "thumbs_down" && it.Degraded && strings.Contains(it.AnswerPreview, "exact answer") {
			sawExact = true
		}
		if it.Reason == "missing_source" && it.UserPrompt == "second user question" && len(it.AnswerPreview) > 0 {
			sawClientFallback = true
		}
		if it.Kind == "degraded" && it.UserPrompt == "" && it.AnswerPreview == "degraded only" {
			sawDegradedNoUser = true
		}
	}
	if !sawExact || !sawClientFallback || !sawDegradedNoUser {
		t.Fatalf("missing expected badcase pairing behaviors: exact=%v fallback=%v degradedNoUser=%v items=%+v", sawExact, sawClientFallback, sawDegradedNoUser, list.Items)
	}

	// PromoteBadcase idempotency via uk_eval_case_source_ref.
	c1, exists1, err := store.PromoteBadcase(ctx, entity.EvalCase{
		CaseKey: "badcase-feedback-1", Title: "Apex test", CaseType: entity.CaseTypeAssistantE2E,
		Source: entity.CaseSourceBadcase, SourceRef: "feedback:1",
		Input: entity.EvalCaseInput{Prompt: "second user question"}, Tags: []string{"badcase"},
	})
	if err != nil || exists1 || c1.ID <= 0 {
		t.Fatalf("first promote failed: c=%+v exists=%v err=%v", c1, exists1, err)
	}
	c2, exists2, err := store.PromoteBadcase(ctx, entity.EvalCase{
		CaseKey: "badcase-feedback-1", Title: "Apex dup", CaseType: entity.CaseTypeAssistantE2E,
		Source: entity.CaseSourceBadcase, SourceRef: "feedback:1",
		Input: entity.EvalCaseInput{Prompt: "second user question"}, Tags: []string{"badcase"},
	})
	if err != nil || !exists2 || c2.ID != c1.ID {
		t.Fatalf("second promote must be idempotent: c2=%+v exists=%v err=%v", c2, exists2, err)
	}
}
