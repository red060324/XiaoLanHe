package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/red060324/XiaoLanHe/internal/account/entity"
	account "github.com/red060324/XiaoLanHe/internal/account/usecase"
	"github.com/red060324/XiaoLanHe/internal/platform/auth"
)

type Store struct{ pool *pgxpool.Pool }

func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

func (s *Store) Register(ctx context.Context, username, displayName, passwordHash, tokenHash string, expiresAt time.Time) (user entity.User, err error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return entity.User{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	err = tx.QueryRow(ctx, `
		insert into user_account(user_name,display_name,password_hash,role,status)
		values ($1,$2,$3,'user','active')
		returning id,user_name,coalesce(display_name,''),coalesce(bio,''),role,status`, username, displayName, passwordHash).
		Scan(&user.ID, &user.Username, &user.DisplayName, &user.Bio, &user.Role, &user.Status)
	if err != nil {
		if uniqueViolation(err) {
			return entity.User{}, account.ErrConflict
		}
		return entity.User{}, err
	}
	if _, err = tx.Exec(ctx, `insert into user_session(user_id,token_hash,expires_at) values ($1,$2,$3)`, user.ID, tokenHash, expiresAt); err != nil {
		return entity.User{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return entity.User{}, err
	}
	return user, nil
}

func (s *Store) FindCredential(ctx context.Context, username string) (user entity.User, passwordHash string, err error) {
	err = s.pool.QueryRow(ctx, `
		select id,user_name,coalesce(display_name,''),coalesce(bio,''),role,status,coalesce(password_hash,'')
		from user_account where lower(user_name)=lower($1)`, username).
		Scan(&user.ID, &user.Username, &user.DisplayName, &user.Bio, &user.Role, &user.Status, &passwordHash)
	if errors.Is(err, pgx.ErrNoRows) || passwordHash == "" {
		return entity.User{}, "", account.ErrInvalidCredentials
	}
	return user, passwordHash, err
}

func (s *Store) FindCredentialByID(ctx context.Context, userID int64) (user entity.User, passwordHash string, err error) {
	err = s.pool.QueryRow(ctx, `
		select id,user_name,coalesce(display_name,''),coalesce(bio,''),role,status,coalesce(password_hash,'')
		from user_account where id=$1`, userID).
		Scan(&user.ID, &user.Username, &user.DisplayName, &user.Bio, &user.Role, &user.Status, &passwordHash)
	if errors.Is(err, pgx.ErrNoRows) || passwordHash == "" {
		return entity.User{}, "", account.ErrInvalidCredentials
	}
	return user, passwordHash, err
}

func (s *Store) UsernameExists(ctx context.Context, username string) (bool, error) {
	var exists bool
	err := s.pool.QueryRow(ctx, `select exists(select 1 from user_account where lower(user_name)=lower($1))`, username).Scan(&exists)
	return exists, err
}

func (s *Store) GetUserByID(ctx context.Context, userID int64) (user entity.User, err error) {
	err = s.pool.QueryRow(ctx, `
		select id,user_name,coalesce(display_name,''),coalesce(bio,''),role,status
		from user_account where id=$1`, userID).
		Scan(&user.ID, &user.Username, &user.DisplayName, &user.Bio, &user.Role, &user.Status)
	if errors.Is(err, pgx.ErrNoRows) {
		return entity.User{}, account.ErrUnauthenticated
	}
	return user, err
}

func (s *Store) UpdateProfile(ctx context.Context, userID int64, displayName, bio string) (user entity.User, err error) {
	err = s.pool.QueryRow(ctx, `
		update user_account
		set display_name=$2, bio=$3, updated_at=now()
		where id=$1 and status='active'
		returning id,user_name,coalesce(display_name,''),coalesce(bio,''),role,status`, userID, displayName, bio).
		Scan(&user.ID, &user.Username, &user.DisplayName, &user.Bio, &user.Role, &user.Status)
	if errors.Is(err, pgx.ErrNoRows) {
		return entity.User{}, account.ErrUnauthenticated
	}
	return user, err
}

func (s *Store) UpdatePasswordHash(ctx context.Context, userID int64, passwordHash string) error {
	_, err := s.pool.Exec(ctx, `update user_account set password_hash=$2, updated_at=now() where id=$1`, userID, passwordHash)
	return err
}

func (s *Store) ReplaceSession(ctx context.Context, userID int64, currentTokenHash, newTokenHash string, expiresAt time.Time) (err error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if currentTokenHash != "" {
		if _, err = tx.Exec(ctx, `update user_session set revoked_at=coalesce(revoked_at,now()) where token_hash=$1`, currentTokenHash); err != nil {
			return err
		}
	}
	if _, err = tx.Exec(ctx, `insert into user_session(user_id,token_hash,expires_at) values ($1,$2,$3)`, userID, newTokenHash, expiresAt); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Store) UpdateSessionMeta(ctx context.Context, tokenHash, userAgent, clientIP string) error {
	_, err := s.pool.Exec(ctx, `update user_session set user_agent=$2, client_ip=$3, last_seen_at=now() where token_hash=$1`, tokenHash, userAgent, clientIP)
	return err
}

func (s *Store) FindSession(ctx context.Context, tokenHash string, now time.Time) (principal auth.Principal, err error) {
	err = s.pool.QueryRow(ctx, `
		select u.id,u.user_name,coalesce(u.display_name,''),u.role
		from user_session s join user_account u on u.id=s.user_id
		where s.token_hash=$1 and s.revoked_at is null and s.expires_at>$2 and u.status='active'`, tokenHash, now).
		Scan(&principal.UserID, &principal.Username, &principal.DisplayName, &principal.Role)
	if errors.Is(err, pgx.ErrNoRows) {
		return auth.Principal{}, account.ErrUnauthenticated
	}
	return principal, err
}

func (s *Store) RevokeSession(ctx context.Context, tokenHash string) error {
	_, err := s.pool.Exec(ctx, `update user_session set revoked_at=coalesce(revoked_at,now()) where token_hash=$1`, tokenHash)
	return err
}

func (s *Store) ListActiveSessions(ctx context.Context, userID int64, currentTokenHash string, now time.Time) ([]entity.SessionRecord, error) {
	rows, err := s.pool.Query(ctx, `
		select id, coalesce(user_agent,''), coalesce(client_ip,''), created_at, last_seen_at, expires_at, (token_hash=$2) as is_current
		from user_session
		where user_id=$1 and revoked_at is null and expires_at>$3
		order by is_current desc, last_seen_at desc, id desc
		limit 20`, userID, currentTokenHash, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]entity.SessionRecord, 0, 8)
	for rows.Next() {
		var rec entity.SessionRecord
		if err := rows.Scan(&rec.ID, &rec.UserAgent, &rec.ClientIP, &rec.CreatedAt, &rec.LastSeenAt, &rec.ExpiresAt, &rec.IsCurrent); err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

func (s *Store) RevokeSessionByID(ctx context.Context, userID, sessionID int64) error {
	tag, err := s.pool.Exec(ctx, `
		update user_session set revoked_at=coalesce(revoked_at,now())
		where id=$1 and user_id=$2 and revoked_at is null`, sessionID, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return account.ErrNotFound
	}
	return nil
}

func (s *Store) RevokeOtherSessions(ctx context.Context, userID int64, currentTokenHash string) error {
	_, err := s.pool.Exec(ctx, `
		update user_session set revoked_at=coalesce(revoked_at,now())
		where user_id=$1 and token_hash<>$2 and revoked_at is null`, userID, currentTokenHash)
	return err
}

func uniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

var (
	_ account.Store   = (*Store)(nil)
	_ account.V2Store = (*Store)(nil)
)
