package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	adminops "github.com/red060324/XiaoLanHe/internal/adminops/usecase"
)

const (
	defaultStatementTimeout = 3 * time.Second
	pgCodeQueryCanceled     = "57014"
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

func (s *Store) QueryOverview(ctx context.Context, startUTC, endUTC time.Time) (adminops.RawOverview, error) {
	if s == nil || s.pool == nil {
		return adminops.RawOverview{}, errors.New("adminops postgres pool is unavailable")
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{
		AccessMode: pgx.ReadOnly,
		IsoLevel:   pgx.RepeatableRead,
	})
	if err != nil {
		return adminops.RawOverview{}, mapQueryError("begin adminops readonly tx", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	timeoutMS := s.statementTimeout.Milliseconds()
	if timeoutMS <= 0 {
		timeoutMS = defaultStatementTimeout.Milliseconds()
	}
	if _, err := tx.Exec(ctx, fmt.Sprintf("SET LOCAL statement_timeout = '%dms'", timeoutMS)); err != nil {
		return adminops.RawOverview{}, mapQueryError("set adminops statement_timeout", err)
	}

	byDate := make(map[string]*adminops.RawDayCounts)
	dayEntry := func(day time.Time) *adminops.RawDayCounts {
		key := day.Format("2006-01-02")
		entry, ok := byDate[key]
		if !ok {
			entry = &adminops.RawDayCounts{Date: key}
			byDate[key] = entry
		}
		return entry
	}

	// 1. Daily new users (historical creation count in Asia/Shanghai).
	rows, err := tx.Query(ctx, `
		SELECT (created_at AT TIME ZONE 'Asia/Shanghai')::date AS day, COUNT(*)
		FROM user_account
		WHERE created_at >= $1 AND created_at < $2
		GROUP BY 1`, startUTC, endUTC)
	if err != nil {
		return adminops.RawOverview{}, mapQueryError("query new users", err)
	}
	for rows.Next() {
		var day time.Time
		var count int64
		if scanErr := rows.Scan(&day, &count); scanErr != nil {
			rows.Close()
			return adminops.RawOverview{}, mapQueryError("scan new users", scanErr)
		}
		dayEntry(day).NewUsers = count
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		rows.Close()
		return adminops.RawOverview{}, mapQueryError("iterate new users", rowsErr)
	}
	rows.Close()

	// 2. Daily posts created & daily distinct post authors (historical creation count).
	rows, err = tx.Query(ctx, `
		SELECT (created_at AT TIME ZONE 'Asia/Shanghai')::date AS day, COUNT(*), COUNT(DISTINCT author_id)
		FROM community_post
		WHERE created_at >= $1 AND created_at < $2
		GROUP BY 1`, startUTC, endUTC)
	if err != nil {
		return adminops.RawOverview{}, mapQueryError("query daily posts", err)
	}
	for rows.Next() {
		var day time.Time
		var posts, authors int64
		if scanErr := rows.Scan(&day, &posts, &authors); scanErr != nil {
			rows.Close()
			return adminops.RawOverview{}, mapQueryError("scan daily posts", scanErr)
		}
		entry := dayEntry(day)
		entry.PostsCreated = posts
		entry.UniquePostAuthors = authors
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		rows.Close()
		return adminops.RawOverview{}, mapQueryError("iterate daily posts", rowsErr)
	}
	rows.Close()

	// 3. Window-wide distinct post authors (deduplicated across days).
	var result adminops.RawOverview
	if err := tx.QueryRow(ctx, `
		SELECT COUNT(DISTINCT author_id)
		FROM community_post
		WHERE created_at >= $1 AND created_at < $2`, startUTC, endUTC).Scan(&result.WindowUniquePostAuthors); err != nil {
		return adminops.RawOverview{}, mapQueryError("query window post authors", err)
	}

	// 4. Daily comments created (historical creation count).
	rows, err = tx.Query(ctx, `
		SELECT (created_at AT TIME ZONE 'Asia/Shanghai')::date AS day, COUNT(*)
		FROM community_comment
		WHERE created_at >= $1 AND created_at < $2
		GROUP BY 1`, startUTC, endUTC)
	if err != nil {
		return adminops.RawOverview{}, mapQueryError("query daily comments", err)
	}
	for rows.Next() {
		var day time.Time
		var count int64
		if scanErr := rows.Scan(&day, &count); scanErr != nil {
			rows.Close()
			return adminops.RawOverview{}, mapQueryError("scan daily comments", scanErr)
		}
		dayEntry(day).CommentsCreated = count
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		rows.Close()
		return adminops.RawOverview{}, mapQueryError("iterate daily comments", rowsErr)
	}
	rows.Close()

	// 5. Daily assistant completed answers, tracked samples, and degraded samples.
	rows, err = tx.Query(ctx, `
		SELECT
			(created_at AT TIME ZONE 'Asia/Shanghai')::date AS day,
			COUNT(*) AS total_answers,
			COUNT(*) FILTER (WHERE metadata ? 'degraded') AS tracked_answers,
			COUNT(*) FILTER (WHERE metadata->>'degraded' = 'true') AS degraded_answers
		FROM conversation_message
		WHERE role = 'assistant' AND created_at >= $1 AND created_at < $2
		GROUP BY 1`, startUTC, endUTC)
	if err != nil {
		return adminops.RawOverview{}, mapQueryError("query assistant stats", err)
	}
	for rows.Next() {
		var day time.Time
		var total, tracked, degraded int64
		if scanErr := rows.Scan(&day, &total, &tracked, &degraded); scanErr != nil {
			rows.Close()
			return adminops.RawOverview{}, mapQueryError("scan assistant stats", scanErr)
		}
		entry := dayEntry(day)
		entry.TotalAnswers = total
		entry.TrackedAnswers = tracked
		entry.DegradedAnswers = degraded
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		rows.Close()
		return adminops.RawOverview{}, mapQueryError("iterate assistant stats", rowsErr)
	}
	rows.Close()

	// 6. Whole-site currently published community stock.
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM community_post WHERE status = 'published'`).Scan(&result.PublishedPosts); err != nil {
		return adminops.RawOverview{}, mapQueryError("query published post stock", err)
	}
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM community_comment WHERE status = 'published'`).Scan(&result.PublishedComments); err != nil {
		return adminops.RawOverview{}, mapQueryError("query published comment stock", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return adminops.RawOverview{}, mapQueryError("commit adminops readonly tx", err)
	}

	result.Days = make([]adminops.RawDayCounts, 0, len(byDate))
	for _, entry := range byDate {
		result.Days = append(result.Days, *entry)
	}
	return result, nil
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

var _ adminops.OverviewStore = (*Store)(nil)
