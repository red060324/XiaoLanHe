package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/red060324/XiaoLanHe/internal/aiquota/entity"
)

type Store struct {
	pool *pgxpool.Pool
	now  func() time.Time
}

func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool, now: time.Now} }

const reserveSQL = `
INSERT INTO ai_quota_daily AS q
 (quota_day, kind, subject_digest, minute_of_day, minute_used, day_used)
VALUES ($1,$2,$3,$4,1,1)
ON CONFLICT (quota_day,kind,subject_digest) DO UPDATE
SET minute_of_day=EXCLUDED.minute_of_day,
    minute_used=CASE WHEN q.minute_of_day=EXCLUDED.minute_of_day THEN q.minute_used+1 ELSE 1 END,
    day_used=q.day_used+1
WHERE q.day_used < $5
  AND (q.minute_of_day < EXCLUDED.minute_of_day
    OR (q.minute_of_day=EXCLUDED.minute_of_day AND q.minute_used < $6))
RETURNING day_used`

var errWindow = errors.New("ai quota window unavailable")

// Reserve charges both counters in one conditional statement. If the database
// didn't acknowledge the statement, the caller must not automatically retry.
func (s *Store) Reserve(ctx context.Context, b entity.Bucket) (entity.Result, error) {
	conn, err := s.pool.Acquire(ctx)
	if err != nil {
		return entity.Unavailable, err
	}
	defer conn.Release()
	now := s.now()
	if now.Unix()/60 != b.At.Unix()/60 || now.Sub(b.At) >= entity.ReserveTimeout || ctx.Err() != nil {
		return entity.Unavailable, errWindow
	}
	var count int
	err = conn.QueryRow(ctx, reserveSQL, b.Day, int16(b.Kind), b.Digest[:], b.Minute, b.Limits.Day, b.Limits.Minute).Scan(&count)
	if err == nil {
		return entity.Allowed, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return entity.Uncertain, err
	}

	// The row wasn't updated. This extra read only classifies rejections.
	var minute, used, daily int
	err = conn.QueryRow(ctx, `SELECT minute_of_day,minute_used,day_used
   FROM ai_quota_daily WHERE quota_day=$1 AND kind=$2 AND subject_digest=$3`, b.Day, int16(b.Kind), b.Digest[:]).Scan(&minute, &used, &daily)
	if err != nil {
		return entity.Unavailable, err
	}
	switch {
	case minute > b.Minute:
		return entity.Unavailable, errWindow
	case daily >= b.Limits.Day:
		return entity.Day, nil
	case minute == b.Minute && used >= b.Limits.Minute:
		return entity.Minute, nil
	default:
		return entity.Unavailable, errWindow
	}
}

func (s *Store) DeleteBefore(ctx context.Context, cutoff time.Time) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM ai_quota_daily WHERE ctid IN (
  SELECT ctid FROM ai_quota_daily WHERE quota_day < $1
  ORDER BY quota_day,kind,subject_digest LIMIT 1000 FOR UPDATE SKIP LOCKED
 )`, cutoff)
	return err
}
