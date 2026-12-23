package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/red060324/XiaoLanHe/internal/admineval/entity"
	admineval "github.com/red060324/XiaoLanHe/internal/admineval/usecase"
)

const (
	defaultStatementTimeout = 3 * time.Second
	pgCodeQueryCanceled     = "57014"
	pgCodeUniqueViolation   = "23505"
	pgCodeCheckViolation    = "23514"
)

type Store struct {
	pool             *pgxpool.Pool
	statementTimeout time.Duration
}

func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{
		pool:             pool,
		statementTimeout: defaultStatementTimeout,
	}
}

func (s *Store) WithStatementTimeout(timeout time.Duration) *Store {
	if timeout > 0 {
		s.statementTimeout = timeout
	}
	return s
}

func (s *Store) CreateCase(ctx context.Context, item entity.EvalCase) (entity.EvalCase, error) {
	if s == nil || s.pool == nil {
		return entity.EvalCase{}, entity.ErrUnavailable
	}
	inputJSON, expectedJSON, tagsJSON, err := marshalCasePayloads(item)
	if err != nil {
		return entity.EvalCase{}, err
	}
	row := s.pool.QueryRow(ctx, `
		INSERT INTO eval_case(case_key, title, case_type, source, source_ref, input_json, expected_json, tags, created_by)
		VALUES ($1, $2, $3, $4, $5, $6::jsonb, $7::jsonb, $8::jsonb, $9)
		RETURNING id, case_key, title, case_type, source, source_ref, input_json, expected_json, tags, created_by, created_at, updated_at`,
		item.CaseKey, item.Title, string(item.CaseType), string(item.Source), item.SourceRef,
		inputJSON, expectedJSON, tagsJSON, item.CreatedBy,
	)
	out, scanErr := scanEvalCase(row)
	if scanErr != nil {
		return entity.EvalCase{}, mapWriteError("create eval case", scanErr)
	}
	return out, nil
}

func (s *Store) PromoteBadcase(ctx context.Context, item entity.EvalCase) (entity.EvalCase, bool, error) {
	if s == nil || s.pool == nil {
		return entity.EvalCase{}, false, entity.ErrUnavailable
	}
	inputJSON, expectedJSON, tagsJSON, err := marshalCasePayloads(item)
	if err != nil {
		return entity.EvalCase{}, false, err
	}
	row := s.pool.QueryRow(ctx, `
		INSERT INTO eval_case(case_key, title, case_type, source, source_ref, input_json, expected_json, tags, created_by)
		VALUES ($1, $2, $3, $4, $5, $6::jsonb, $7::jsonb, $8::jsonb, $9)
		ON CONFLICT (source, source_ref) WHERE source_ref <> '' DO NOTHING
		RETURNING id, case_key, title, case_type, source, source_ref, input_json, expected_json, tags, created_by, created_at, updated_at`,
		item.CaseKey, item.Title, string(item.CaseType), string(item.Source), item.SourceRef,
		inputJSON, expectedJSON, tagsJSON, item.CreatedBy,
	)
	created, scanErr := scanEvalCase(row)
	if scanErr == nil {
		return created, false, nil
	}
	if !errors.Is(scanErr, pgx.ErrNoRows) {
		return entity.EvalCase{}, false, mapWriteError("promote badcase", scanErr)
	}
	// Already promoted with the same (source, source_ref): return existing case idempotently.
	existingRow := s.pool.QueryRow(ctx, `
		SELECT id, case_key, title, case_type, source, source_ref, input_json, expected_json, tags, created_by, created_at, updated_at
		FROM eval_case
		WHERE source = $1 AND source_ref = $2`,
		string(item.Source), item.SourceRef,
	)
	existing, fetchErr := scanEvalCase(existingRow)
	if fetchErr != nil {
		return entity.EvalCase{}, false, mapQueryError("load existing promoted badcase", fetchErr)
	}
	return existing, true, nil
}

func (s *Store) UpdateCase(ctx context.Context, item entity.EvalCase) (entity.EvalCase, error) {
	if s == nil || s.pool == nil {
		return entity.EvalCase{}, entity.ErrUnavailable
	}
	inputJSON, expectedJSON, tagsJSON, err := marshalCasePayloads(item)
	if err != nil {
		return entity.EvalCase{}, err
	}
	row := s.pool.QueryRow(ctx, `
		UPDATE eval_case
		SET title = $2, case_type = $3, input_json = $4::jsonb, expected_json = $5::jsonb, tags = $6::jsonb, updated_at = NOW()
		WHERE id = $1
		RETURNING id, case_key, title, case_type, source, source_ref, input_json, expected_json, tags, created_by, created_at, updated_at`,
		item.ID, item.Title, string(item.CaseType), inputJSON, expectedJSON, tagsJSON,
	)
	out, scanErr := scanEvalCase(row)
	if scanErr != nil {
		if errors.Is(scanErr, pgx.ErrNoRows) {
			return entity.EvalCase{}, entity.ErrNotFound
		}
		return entity.EvalCase{}, mapWriteError("update eval case", scanErr)
	}
	return out, nil
}

func (s *Store) DeleteCase(ctx context.Context, id int64) error {
	if s == nil || s.pool == nil {
		return entity.ErrUnavailable
	}
	tag, err := s.pool.Exec(ctx, `DELETE FROM eval_case WHERE id = $1`, id)
	if err != nil {
		return mapQueryError("delete eval case", err)
	}
	if tag.RowsAffected() == 0 {
		return entity.ErrNotFound
	}
	return nil
}

func (s *Store) GetCase(ctx context.Context, id int64) (entity.EvalCase, error) {
	if s == nil || s.pool == nil {
		return entity.EvalCase{}, entity.ErrUnavailable
	}
	row := s.pool.QueryRow(ctx, `
		SELECT id, case_key, title, case_type, source, source_ref, input_json, expected_json, tags, created_by, created_at, updated_at
		FROM eval_case WHERE id = $1`, id)
	out, err := scanEvalCase(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return entity.EvalCase{}, entity.ErrNotFound
		}
		return entity.EvalCase{}, mapQueryError("get eval case", err)
	}
	return out, nil
}

func (s *Store) ListCases(ctx context.Context, caseType entity.CaseType, limit int) ([]entity.EvalCase, error) {
	if s == nil || s.pool == nil {
		return nil, entity.ErrUnavailable
	}
	var (
		rows pgx.Rows
		err  error
	)
	if caseType != "" {
		rows, err = s.pool.Query(ctx, `
			SELECT id, case_key, title, case_type, source, source_ref, input_json, expected_json, tags, created_by, created_at, updated_at
			FROM eval_case
			WHERE case_type = $1
			ORDER BY updated_at DESC, id DESC
			LIMIT $2`, string(caseType), limit)
	} else {
		rows, err = s.pool.Query(ctx, `
			SELECT id, case_key, title, case_type, source, source_ref, input_json, expected_json, tags, created_by, created_at, updated_at
			FROM eval_case
			ORDER BY updated_at DESC, id DESC
			LIMIT $1`, limit)
	}
	if err != nil {
		return nil, mapQueryError("list eval cases", err)
	}
	defer rows.Close()
	out := make([]entity.EvalCase, 0, limit)
	for rows.Next() {
		item, scanErr := scanEvalCase(rows)
		if scanErr != nil {
			return nil, mapQueryError("scan eval case", scanErr)
		}
		out = append(out, item)
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		return nil, mapQueryError("iterate eval cases", rowsErr)
	}
	return out, nil
}

func (s *Store) GetCasesByIDs(ctx context.Context, ids []int64) ([]entity.EvalCase, error) {
	if s == nil || s.pool == nil {
		return nil, entity.ErrUnavailable
	}
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, case_key, title, case_type, source, source_ref, input_json, expected_json, tags, created_by, created_at, updated_at
		FROM eval_case
		WHERE id = ANY($1)
		ORDER BY id ASC`, ids)
	if err != nil {
		return nil, mapQueryError("get eval cases by ids", err)
	}
	defer rows.Close()
	byID := make(map[int64]entity.EvalCase, len(ids))
	for rows.Next() {
		item, scanErr := scanEvalCase(rows)
		if scanErr != nil {
			return nil, mapQueryError("scan eval case by id", scanErr)
		}
		byID[item.ID] = item
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		return nil, mapQueryError("iterate eval cases by id", rowsErr)
	}
	out := make([]entity.EvalCase, 0, len(byID))
	for _, id := range ids {
		if item, ok := byID[id]; ok {
			out = append(out, item)
		}
	}
	return out, nil
}

func (s *Store) CreateRun(ctx context.Context, run entity.EvalRun) (entity.EvalRun, error) {
	if s == nil || s.pool == nil {
		return entity.EvalRun{}, entity.ErrUnavailable
	}
	summaryBytes, err := marshalBoundedJSON(run.Summary, entity.MaxSummaryJSONBytes)
	if err != nil {
		return entity.EvalRun{}, err
	}
	row := s.pool.QueryRow(ctx, `
		INSERT INTO eval_run(run_type, status, label, git_sha, model_name, enable_judge, total_cases, passed_cases, pass_rate, summary_json, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10::jsonb, $11)
		RETURNING id, run_type, status, label, git_sha, model_name, enable_judge, total_cases, passed_cases, pass_rate, summary_json, created_by, started_at, finished_at`,
		string(run.RunType), string(run.Status), entity.TruncateRunes(run.Label, entity.MaxLabelRunes),
		run.GitSHA, run.ModelName, run.EnableJudge, run.TotalCases, run.PassedCases, run.PassRate,
		string(summaryBytes), run.CreatedBy,
	)
	out, scanErr := scanEvalRun(row)
	if scanErr != nil {
		return entity.EvalRun{}, mapWriteError("create eval run", scanErr)
	}
	return out, nil
}

func (s *Store) AppendRunItem(ctx context.Context, item entity.EvalRunItem) (entity.EvalRunItem, error) {
	if s == nil || s.pool == nil {
		return entity.EvalRunItem{}, entity.ErrUnavailable
	}
	metricsBytes, err := marshalBoundedJSON(item.Metrics, entity.MaxMetricsJSONBytes)
	if err != nil {
		return entity.EvalRunItem{}, err
	}
	var judgeArg any
	if item.Judge != nil {
		judgeBytes, jErr := marshalBoundedJSON(item.Judge, entity.MaxJudgeJSONBytes)
		if jErr != nil {
			return entity.EvalRunItem{}, jErr
		}
		judgeArg = string(judgeBytes)
	}
	preview := entity.TruncateRunes(item.OutputPreview, entity.MaxOutputPreviewRunes)
	row := s.pool.QueryRow(ctx, `
		INSERT INTO eval_run_item(run_id, case_id, case_key, case_type, title, passed, latency_ms, metrics_json, judge_json, output_preview, error_class)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8::jsonb, $9::jsonb, $10, $11)
		RETURNING id, run_id, case_id, case_key, case_type, title, passed, latency_ms, metrics_json, judge_json, output_preview, error_class, created_at`,
		item.RunID, item.CaseID, entity.TruncateRunes(item.CaseKey, entity.MaxCaseKeyLen),
		entity.TruncateRunes(item.CaseType, 64), entity.TruncateRunes(item.Title, entity.MaxTitleRunes),
		item.Passed, item.LatencyMS, string(metricsBytes), judgeArg, preview, entity.TruncateRunes(item.ErrorClass, 64),
	)
	out, scanErr := scanEvalRunItem(row)
	if scanErr != nil {
		return entity.EvalRunItem{}, mapWriteError("append eval run item", scanErr)
	}
	return out, nil
}

func (s *Store) FinishRun(ctx context.Context, run entity.EvalRun) (entity.EvalRun, error) {
	if s == nil || s.pool == nil {
		return entity.EvalRun{}, entity.ErrUnavailable
	}
	summaryBytes, err := marshalBoundedJSON(run.Summary, entity.MaxSummaryJSONBytes)
	if err != nil {
		return entity.EvalRun{}, err
	}
	row := s.pool.QueryRow(ctx, `
		UPDATE eval_run
		SET status = $2, model_name = COALESCE(NULLIF($3, ''), model_name), total_cases = $4, passed_cases = $5, pass_rate = $6, summary_json = $7::jsonb, finished_at = NOW()
		WHERE id = $1
		RETURNING id, run_type, status, label, git_sha, model_name, enable_judge, total_cases, passed_cases, pass_rate, summary_json, created_by, started_at, finished_at`,
		run.ID, string(run.Status), run.ModelName, run.TotalCases, run.PassedCases, run.PassRate, string(summaryBytes),
	)
	out, scanErr := scanEvalRun(row)
	if scanErr != nil {
		if errors.Is(scanErr, pgx.ErrNoRows) {
			return entity.EvalRun{}, entity.ErrNotFound
		}
		return entity.EvalRun{}, mapWriteError("finish eval run", scanErr)
	}
	return out, nil
}

func (s *Store) GetRun(ctx context.Context, id int64) (entity.EvalRun, error) {
	if s == nil || s.pool == nil {
		return entity.EvalRun{}, entity.ErrUnavailable
	}
	row := s.pool.QueryRow(ctx, `
		SELECT id, run_type, status, label, git_sha, model_name, enable_judge, total_cases, passed_cases, pass_rate, summary_json, created_by, started_at, finished_at
		FROM eval_run WHERE id = $1`, id)
	run, err := scanEvalRun(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return entity.EvalRun{}, entity.ErrNotFound
		}
		return entity.EvalRun{}, mapQueryError("get eval run", err)
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, run_id, case_id, case_key, case_type, title, passed, latency_ms, metrics_json, judge_json, output_preview, error_class, created_at
		FROM eval_run_item
		WHERE run_id = $1
		ORDER BY id ASC`, id)
	if err != nil {
		return entity.EvalRun{}, mapQueryError("list eval run items", err)
	}
	defer rows.Close()
	items := make([]entity.EvalRunItem, 0, max(run.TotalCases, 0))
	for rows.Next() {
		item, scanErr := scanEvalRunItem(rows)
		if scanErr != nil {
			return entity.EvalRun{}, mapQueryError("scan eval run item", scanErr)
		}
		items = append(items, item)
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		return entity.EvalRun{}, mapQueryError("iterate eval run items", rowsErr)
	}
	run.Items = items
	return run, nil
}

func (s *Store) ListRuns(ctx context.Context, runType entity.RunType, limit int) ([]entity.EvalRun, error) {
	if s == nil || s.pool == nil {
		return nil, entity.ErrUnavailable
	}
	var (
		rows pgx.Rows
		err  error
	)
	if runType != "" {
		rows, err = s.pool.Query(ctx, `
			SELECT id, run_type, status, label, git_sha, model_name, enable_judge, total_cases, passed_cases, pass_rate, summary_json, created_by, started_at, finished_at
			FROM eval_run
			WHERE run_type = $1
			ORDER BY started_at DESC, id DESC
			LIMIT $2`, string(runType), limit)
	} else {
		rows, err = s.pool.Query(ctx, `
			SELECT id, run_type, status, label, git_sha, model_name, enable_judge, total_cases, passed_cases, pass_rate, summary_json, created_by, started_at, finished_at
			FROM eval_run
			ORDER BY started_at DESC, id DESC
			LIMIT $1`, limit)
	}
	if err != nil {
		return nil, mapQueryError("list eval runs", err)
	}
	defer rows.Close()
	out := make([]entity.EvalRun, 0, limit)
	for rows.Next() {
		run, scanErr := scanEvalRun(rows)
		if scanErr != nil {
			return nil, mapQueryError("scan eval run", scanErr)
		}
		out = append(out, run)
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		return nil, mapQueryError("iterate eval runs", rowsErr)
	}
	return out, nil
}

func (s *Store) RecoverStaleRuns(ctx context.Context) (int64, error) {
	if s == nil || s.pool == nil {
		return 0, entity.ErrUnavailable
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE eval_run
		SET status = 'failed',
		    finished_at = COALESCE(finished_at, NOW()),
		    summary_json = CASE
		        WHEN jsonb_typeof(summary_json) = 'object'
		         AND octet_length(jsonb_set(summary_json, '{error}', '"interrupted_by_restart"'::jsonb, true)::text) <= 32768
		        THEN jsonb_set(summary_json, '{error}', '"interrupted_by_restart"'::jsonb, true)
		        ELSE '{"error":"interrupted_by_restart"}'::jsonb
		    END
		WHERE status = 'running'`)
	if err != nil {
		return 0, mapQueryError("recover stale eval runs", err)
	}
	return tag.RowsAffected(), nil
}

func (s *Store) QueryBadcases(
	ctx context.Context,
	filter entity.BadcaseFilter,
	startUTC, endUTC time.Time,
	rangeStart, rangeEnd string,
) (entity.BadcaseList, error) {
	if s == nil || s.pool == nil {
		return entity.BadcaseList{}, entity.ErrUnavailable
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{
		AccessMode: pgx.ReadOnly,
		IsoLevel:   pgx.RepeatableRead,
	})
	if err != nil {
		return entity.BadcaseList{}, mapQueryError("begin badcases readonly tx", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	timeoutMS := s.statementTimeout.Milliseconds()
	if timeoutMS <= 0 {
		timeoutMS = defaultStatementTimeout.Milliseconds()
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf("SET LOCAL statement_timeout = '%dms'", timeoutMS)); err != nil {
		return entity.BadcaseList{}, mapQueryError("set badcases statement_timeout", err)
	}

	summary := entity.BadcaseSummary{
		Window:       filter.Window,
		RangeStart:   rangeStart,
		RangeEnd:     rangeEnd,
		ReasonCounts: map[string]int64{},
	}

	// 1. Feedback up/down summary & reason breakdown.
	rows, err := tx.Query(ctx, `
		SELECT rating, COALESCE(reason, ''), COUNT(*)
		FROM chat_feedback
		WHERE created_at >= $1 AND created_at < $2
		GROUP BY 1, 2`, startUTC, endUTC)
	if err != nil {
		return entity.BadcaseList{}, mapQueryError("query feedback summary", err)
	}
	for rows.Next() {
		var rating, reason string
		var cnt int64
		if scanErr := rows.Scan(&rating, &reason, &cnt); scanErr != nil {
			rows.Close()
			return entity.BadcaseList{}, mapQueryError("scan feedback summary", scanErr)
		}
		if rating == "up" {
			summary.FeedbackUp += cnt
		} else if rating == "down" {
			summary.FeedbackDown += cnt
			key := strings.TrimSpace(reason)
			if key == "" {
				key = "unspecified"
			}
			summary.ReasonCounts[key] += cnt
		}
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		rows.Close()
		return entity.BadcaseList{}, mapQueryError("iterate feedback summary", rowsErr)
	}
	rows.Close()

	// 2. Assistant degradation summary (preserving adminops metadata ? 'degraded' denominator).
	if err := tx.QueryRow(ctx, `
		SELECT
			COUNT(*) AS total_answers,
			COUNT(*) FILTER (WHERE metadata ? 'degraded') AS tracked_answers,
			COUNT(*) FILTER (WHERE metadata->>'degraded' = 'true') AS degraded_answers
		FROM conversation_message
		WHERE role = 'assistant' AND created_at >= $1 AND created_at < $2`, startUTC, endUTC).
		Scan(&summary.TotalAnswers, &summary.TrackedAnswers, &summary.DegradedAnswers); err != nil {
		return entity.BadcaseList{}, mapQueryError("query assistant degradation summary", err)
	}
	if summary.TrackedAnswers > 0 {
		rate := float64(summary.DegradedAnswers) / float64(summary.TrackedAnswers)
		summary.DegradedRate = &rate
	}

	var (
		feedbackItems   []entity.BadcaseItem
		degradedItems   []entity.BadcaseItem
		feedbackByMsgID = map[int64]int{}
	)

	// 3. Thumbs-down feedback items with client-UUID-safe LATERAL pairing (strictly rating = 'down').
	if filter.Kind == entity.BadcaseKindAll || filter.Kind == entity.BadcaseKindThumbsDown {
		reasonFilter := strings.TrimSpace(filter.Reason)
		fbRows, fbErr := tx.Query(ctx, `
			SELECT
				cf.id,
				COALESCE(cf.reason, ''),
				COALESCE(cf.comment, ''),
				cf.created_at,
				COALESCE(am.id, 0),
				COALESCE(am.content, ''),
				COALESCE(am.model_name, ''),
				COALESCE(am.metadata, '{}'::jsonb),
				COALESCE(um.content, '')
			FROM chat_feedback cf
			LEFT JOIN conversation_session s ON s.session_key = cf.session_key
			LEFT JOIN LATERAL (
				SELECT m.id, m.message_key, m.content, m.model_name, m.metadata, m.created_at
				FROM conversation_message m
				WHERE m.session_id = s.id AND m.role = 'assistant'
				  AND (m.message_key = cf.message_id OR m.created_at <= cf.created_at + INTERVAL '2 seconds')
				ORDER BY CASE WHEN m.message_key = cf.message_id THEN 0 ELSE 1 END, m.created_at DESC, m.id DESC
				LIMIT 1
			) am ON TRUE
			LEFT JOIN LATERAL (
				SELECT u.content
				FROM conversation_message u
				WHERE u.session_id = s.id AND u.role = 'user' AND am.id IS NOT NULL AND u.id < am.id
				ORDER BY u.id DESC
				LIMIT 1
			) um ON TRUE
			WHERE cf.rating = 'down'
			  AND cf.created_at >= $1 AND cf.created_at < $2
			  AND ($3 = '' OR COALESCE(NULLIF(cf.reason, ''), 'unspecified') = $3)
			ORDER BY cf.created_at DESC, cf.id DESC
			LIMIT $4`, startUTC, endUTC, reasonFilter, filter.Limit)
		if fbErr != nil {
			return entity.BadcaseList{}, mapQueryError("query thumbs-down badcases", fbErr)
		}
		for fbRows.Next() {
			var (
				fbID, msgID                 int64
				reason, comment, ans, model string
				metaRaw                     []byte
				userPrompt                  string
				createdAt                   time.Time
			)
			if scanErr := fbRows.Scan(&fbID, &reason, &comment, &createdAt, &msgID, &ans, &model, &metaRaw, &userPrompt); scanErr != nil {
				fbRows.Close()
				return entity.BadcaseList{}, mapQueryError("scan thumbs-down badcase", scanErr)
			}
			degraded, degradeReasons, deepSearch, citationCount := parseAssistantMetadata(metaRaw)
			item := entity.BadcaseItem{
				SourceRef:          fmt.Sprintf("feedback:%d", fbID),
				Kind:               string(entity.BadcaseKindThumbsDown),
				FeedbackID:         fbID,
				AssistantMessageID: msgID,
				Reason:             strings.TrimSpace(reason),
				Comment:            entity.TruncateRunes(comment, 240),
				Degraded:           degraded,
				DegradeReasons:     degradeReasons,
				DeepSearch:         deepSearch,
				ModelName:          strings.TrimSpace(model),
				CitationCount:      citationCount,
				UserPrompt:         entity.TruncateRunes(userPrompt, entity.MaxBadcasePromptRunes),
				AnswerPreview:      entity.TruncateRunes(ans, entity.MaxBadcaseAnswerRunes),
				CreatedAt:          createdAt,
			}
			if msgID > 0 {
				if _, exists := feedbackByMsgID[msgID]; !exists {
					feedbackByMsgID[msgID] = len(feedbackItems)
				}
			}
			feedbackItems = append(feedbackItems, item)
		}
		if rowsErr := fbRows.Err(); rowsErr != nil {
			fbRows.Close()
			return entity.BadcaseList{}, mapQueryError("iterate thumbs-down badcases", rowsErr)
		}
		fbRows.Close()
	}

	// 4. Degraded assistant messages (only when reason filter is empty or kind=degraded).
	if (filter.Kind == entity.BadcaseKindAll && strings.TrimSpace(filter.Reason) == "") || filter.Kind == entity.BadcaseKindDegraded {
		degRows, degErr := tx.Query(ctx, `
			SELECT
				m.id,
				COALESCE(m.content, ''),
				COALESCE(m.model_name, ''),
				COALESCE(m.metadata, '{}'::jsonb),
				m.created_at,
				COALESCE(um.content, '')
			FROM conversation_message m
			LEFT JOIN LATERAL (
				SELECT u.content
				FROM conversation_message u
				WHERE u.session_id = m.session_id AND u.role = 'user' AND u.id < m.id
				ORDER BY u.id DESC
				LIMIT 1
			) um ON TRUE
			WHERE m.role = 'assistant'
			  AND m.metadata->>'degraded' = 'true'
			  AND m.created_at >= $1 AND m.created_at < $2
			ORDER BY m.created_at DESC, m.id DESC
			LIMIT $3`, startUTC, endUTC, filter.Limit)
		if degErr != nil {
			return entity.BadcaseList{}, mapQueryError("query degraded badcases", degErr)
		}
		for degRows.Next() {
			var (
				msgID              int64
				ans, model, prompt string
				metaRaw            []byte
				createdAt          time.Time
			)
			if scanErr := degRows.Scan(&msgID, &ans, &model, &metaRaw, &createdAt, &prompt); scanErr != nil {
				degRows.Close()
				return entity.BadcaseList{}, mapQueryError("scan degraded badcase", scanErr)
			}
			_, degradeReasons, deepSearch, citationCount := parseAssistantMetadata(metaRaw)
			if filter.Kind == entity.BadcaseKindAll && msgID > 0 {
				if idx, exists := feedbackByMsgID[msgID]; exists {
					// Merge degraded markers into existing feedback item without dropping any feedback row.
					feedbackItems[idx].Degraded = true
					if len(feedbackItems[idx].DegradeReasons) == 0 {
						feedbackItems[idx].DegradeReasons = degradeReasons
					}
					continue
				}
			}
			degradedItems = append(degradedItems, entity.BadcaseItem{
				SourceRef:          fmt.Sprintf("degraded:%d", msgID),
				Kind:               string(entity.BadcaseKindDegraded),
				AssistantMessageID: msgID,
				Degraded:           true,
				DegradeReasons:     degradeReasons,
				DeepSearch:         deepSearch,
				ModelName:          strings.TrimSpace(model),
				CitationCount:      citationCount,
				UserPrompt:         entity.TruncateRunes(prompt, entity.MaxBadcasePromptRunes),
				AnswerPreview:      entity.TruncateRunes(ans, entity.MaxBadcaseAnswerRunes),
				CreatedAt:          createdAt,
			})
		}
		if rowsErr := degRows.Err(); rowsErr != nil {
			degRows.Close()
			return entity.BadcaseList{}, mapQueryError("iterate degraded badcases", rowsErr)
		}
		degRows.Close()
	}

	if err := tx.Commit(ctx); err != nil {
		return entity.BadcaseList{}, mapQueryError("commit badcases readonly tx", err)
	}

	combined := make([]entity.BadcaseItem, 0, len(feedbackItems)+len(degradedItems))
	combined = append(combined, feedbackItems...)
	combined = append(combined, degradedItems...)
	sort.SliceStable(combined, func(i, j int) bool {
		if !combined[i].CreatedAt.Equal(combined[j].CreatedAt) {
			return combined[i].CreatedAt.After(combined[j].CreatedAt)
		}
		return combined[i].SourceRef > combined[j].SourceRef
	})
	if len(combined) > filter.Limit {
		combined = combined[:filter.Limit]
	}

	return entity.BadcaseList{
		Summary: summary,
		Items:   combined,
	}, nil
}

func parseAssistantMetadata(raw []byte) (degraded bool, reasons []string, deepSearch bool, citationCount int) {
	if len(raw) == 0 {
		return false, nil, false, 0
	}
	var parsed struct {
		Degraded       *bool             `json:"degraded"`
		DegradeReasons []string          `json:"degradeReasons"`
		DeepSearch     bool              `json:"deepSearch"`
		Citations      []json.RawMessage `json:"citations"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return false, nil, false, 0
	}
	if parsed.Degraded != nil {
		degraded = *parsed.Degraded
	}
	return degraded, parsed.DegradeReasons, parsed.DeepSearch, len(parsed.Citations)
}

func marshalCasePayloads(item entity.EvalCase) (string, string, string, error) {
	inBytes, err := marshalBoundedJSON(item.Input, entity.MaxInputJSONBytes)
	if err != nil {
		return "", "", "", err
	}
	expBytes, err := marshalBoundedJSON(item.Expected, entity.MaxExpectedJSONBytes)
	if err != nil {
		return "", "", "", err
	}
	tags := item.Tags
	if tags == nil {
		tags = []string{}
	}
	tagBytes, err := marshalBoundedJSON(tags, entity.MaxTagsJSONBytes)
	if err != nil {
		return "", "", "", err
	}
	return string(inBytes), string(expBytes), string(tagBytes), nil
}

func marshalBoundedJSON(v any, maxBytes int) ([]byte, error) {
	if v == nil {
		return []byte("{}"), nil
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, entity.ErrInvalidInput
	}
	if string(raw) == "null" {
		raw = []byte("{}")
	}
	if len(raw) > maxBytes {
		return nil, entity.ErrInvalidInput
	}
	return raw, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanEvalCase(row rowScanner) (entity.EvalCase, error) {
	var (
		c                              entity.EvalCase
		caseType, source               string
		inputRaw, expectedRaw, tagsRaw []byte
	)
	if err := row.Scan(
		&c.ID, &c.CaseKey, &c.Title, &caseType, &source, &c.SourceRef,
		&inputRaw, &expectedRaw, &tagsRaw, &c.CreatedBy, &c.CreatedAt, &c.UpdatedAt,
	); err != nil {
		return entity.EvalCase{}, err
	}
	c.CaseType = entity.CaseType(caseType)
	c.Source = entity.CaseSource(source)
	_ = json.Unmarshal(inputRaw, &c.Input)
	_ = json.Unmarshal(expectedRaw, &c.Expected)
	_ = json.Unmarshal(tagsRaw, &c.Tags)
	if c.Tags == nil {
		c.Tags = []string{}
	}
	return c, nil
}

func scanEvalRun(row rowScanner) (entity.EvalRun, error) {
	var (
		r          entity.EvalRun
		runType    string
		status     string
		summaryRaw []byte
	)
	if err := row.Scan(
		&r.ID, &runType, &status, &r.Label, &r.GitSHA, &r.ModelName, &r.EnableJudge,
		&r.TotalCases, &r.PassedCases, &r.PassRate, &summaryRaw, &r.CreatedBy, &r.StartedAt, &r.FinishedAt,
	); err != nil {
		return entity.EvalRun{}, err
	}
	r.RunType = entity.RunType(runType)
	r.Status = entity.RunStatus(status)
	r.Summary = map[string]any{}
	if len(summaryRaw) > 0 {
		_ = json.Unmarshal(summaryRaw, &r.Summary)
	}
	return r, nil
}

func scanEvalRunItem(row rowScanner) (entity.EvalRunItem, error) {
	var (
		item       entity.EvalRunItem
		metricsRaw []byte
		judgeRaw   []byte
	)
	if err := row.Scan(
		&item.ID, &item.RunID, &item.CaseID, &item.CaseKey, &item.CaseType, &item.Title,
		&item.Passed, &item.LatencyMS, &metricsRaw, &judgeRaw, &item.OutputPreview, &item.ErrorClass, &item.CreatedAt,
	); err != nil {
		return entity.EvalRunItem{}, err
	}
	item.Metrics = map[string]any{}
	if len(metricsRaw) > 0 {
		_ = json.Unmarshal(metricsRaw, &item.Metrics)
	}
	if len(judgeRaw) > 0 {
		var js entity.JudgeScore
		if json.Unmarshal(judgeRaw, &js) == nil {
			item.Judge = &js
		}
	}
	return item, nil
}

func mapQueryError(op string, err error) error {
	if err == nil {
		return nil
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == pgCodeQueryCanceled {
		return fmt.Errorf("%s: %w", op, context.DeadlineExceeded)
	}
	return fmt.Errorf("%s: %w", op, err)
}

func mapWriteError(op string, err error) error {
	if err == nil {
		return nil
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case pgCodeQueryCanceled:
			return fmt.Errorf("%s: %w", op, context.DeadlineExceeded)
		case pgCodeUniqueViolation:
			return fmt.Errorf("%s: %w", op, entity.ErrConflict)
		case pgCodeCheckViolation:
			return fmt.Errorf("%s: %w", op, entity.ErrInvalidInput)
		}
	}
	return fmt.Errorf("%s: %w", op, err)
}

var _ admineval.Store = (*Store)(nil)
