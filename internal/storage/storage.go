package storage

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	accountpg "github.com/red060324/XiaoLanHe/internal/account/repository/postgres"
	account "github.com/red060324/XiaoLanHe/internal/account/usecase"
	pgadapter "github.com/red060324/XiaoLanHe/internal/adapter/postgres"
	adminevalpg "github.com/red060324/XiaoLanHe/internal/admineval/repository/postgres"
	admineval "github.com/red060324/XiaoLanHe/internal/admineval/usecase"
	adminopspg "github.com/red060324/XiaoLanHe/internal/adminops/repository/postgres"
	adminops "github.com/red060324/XiaoLanHe/internal/adminops/usecase"
	quotapg "github.com/red060324/XiaoLanHe/internal/aiquota/repository/postgres"
	quota "github.com/red060324/XiaoLanHe/internal/aiquota/usecase"
	assistantpg "github.com/red060324/XiaoLanHe/internal/assistant/repository/postgres"
	assistantuc "github.com/red060324/XiaoLanHe/internal/assistant/usecase"
	catalogpg "github.com/red060324/XiaoLanHe/internal/catalog/repository/postgres"
	catalog "github.com/red060324/XiaoLanHe/internal/catalog/usecase"
	communitypg "github.com/red060324/XiaoLanHe/internal/community/repository/postgres"
	community "github.com/red060324/XiaoLanHe/internal/community/usecase"
	"github.com/red060324/XiaoLanHe/internal/config"
	flashpg "github.com/red060324/XiaoLanHe/internal/flashsale/repository/postgres"
	flashsale "github.com/red060324/XiaoLanHe/internal/flashsale/usecase"
	knowledgepg "github.com/red060324/XiaoLanHe/internal/knowledge/repository/postgres"
	knowledgeuc "github.com/red060324/XiaoLanHe/internal/knowledge/usecase"
	orderpg "github.com/red060324/XiaoLanHe/internal/order/repository/postgres"
	order "github.com/red060324/XiaoLanHe/internal/order/usecase"
	promotionpg "github.com/red060324/XiaoLanHe/internal/promotion/repository/postgres"
	promotion "github.com/red060324/XiaoLanHe/internal/promotion/usecase"
	"github.com/red060324/XiaoLanHe/internal/usecase"
	pgmigrations "github.com/red060324/XiaoLanHe/migrations/postgres"
)

// Bundle is the single storage composition boundary consumed by entry points.
// Swapping the underlying database engine requires changing only this package.
type Bundle struct {
	AIQuota         quota.Store
	Conversation    usecase.ConversationStore
	Account         account.Store
	Catalog         catalog.Store
	Community       community.Store
	Promotion       promotion.Store
	Order           order.Store
	FlashSale       flashsale.Store
	AdminOps        adminops.OverviewStore
	AdminEval       admineval.Store
	KnowledgeTruth  knowledgeuc.TruthStore
	Memory          assistantuc.MemoryStore
	MemoryExtractor assistantuc.ExtractionSessionReader
	Profile         assistantuc.ProfileStore
	InferredPrefs   assistantuc.InferredPreferenceStore

	pool        *pgxpool.Pool
	lockTimeout time.Duration
}

func Open(ctx context.Context, databaseURL string, dbCfg config.DatabaseConfig) (*Bundle, error) {
	pool, err := pgadapter.Open(ctx, databaseURL, pgadapter.Options{
		MaxOpenConnections:    dbCfg.MaxOpenConnections,
		MaxIdleConnections:    dbCfg.MaxIdleConnections,
		ConnectionMaxLifetime: dbCfg.ConnectionMaxLifetime,
		ConnectionMaxIdleTime: dbCfg.ConnectionMaxIdleTime,
		AllowInsecure:         dbCfg.AllowInsecure,
		TLS: pgadapter.TLSOptions{
			CAFile:          dbCfg.TLSCAFile,
			ServerName:      dbCfg.TLSServerName,
			CertificateFile: dbCfg.TLSCertificateFile,
			KeyFile:         dbCfg.TLSKeyFile,
		},
	})
	if err != nil {
		return nil, err
	}
	memStore := assistantpg.NewMemoryStore(pool)
	profStore := assistantpg.NewProfileStore(pool)
	return &Bundle{
		AIQuota:         quotapg.NewStore(pool),
		Conversation:    pgadapter.NewConversationStore(pool),
		Account:         accountpg.NewStore(pool),
		Catalog:         catalogpg.NewStore(pool),
		Community:       communitypg.NewStore(pool),
		Promotion:       promotionpg.NewStore(pool),
		Order:           orderpg.NewStore(pool),
		FlashSale:       flashpg.NewStore(pool),
		AdminOps:        adminopspg.NewStore(pool),
		AdminEval:       adminevalpg.NewStore(pool),
		KnowledgeTruth:  knowledgepg.NewStore(pool),
		Memory:          memStore,
		MemoryExtractor: memStore,
		Profile:         profStore,
		InferredPrefs:   profStore,
		pool:            pool,
		lockTimeout:     dbCfg.MigrationLockTimeout,
	}, nil
}

func (b *Bundle) Close() {
	if b != nil && b.pool != nil {
		b.pool.Close()
	}
}

func (b *Bundle) Ready(ctx context.Context) error {
	if b == nil || b.pool == nil {
		return fmt.Errorf("storage pool unavailable")
	}
	return b.pool.Ping(ctx)
}

// TryAcquireAdvisoryLock acquires a session-level PostgreSQL advisory lock on a
// dedicated pooled connection so cross-process tools (such as eval-live) remain
// strictly single-active. The returned release function unlocks and returns the
// connection to the pool.
func (b *Bundle) TryAcquireAdvisoryLock(ctx context.Context, lockKey int64) (func(), bool, error) {
	if b == nil || b.pool == nil {
		return nil, false, fmt.Errorf("storage pool unavailable")
	}
	conn, err := b.pool.Acquire(ctx)
	if err != nil {
		return nil, false, fmt.Errorf("acquire connection for advisory lock: %w", err)
	}
	var acquired bool
	if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock($1)`, lockKey).Scan(&acquired); err != nil {
		conn.Release()
		return nil, false, fmt.Errorf("pg_try_advisory_lock: %w", err)
	}
	if !acquired {
		conn.Release()
		return nil, false, nil
	}
	var once sync.Once
	release := func() {
		once.Do(func() {
			unlockCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			defer cancel()
			_, _ = conn.Exec(unlockCtx, `SELECT pg_advisory_unlock($1)`, lockKey)
			conn.Release()
		})
	}
	return release, true, nil
}

func (b *Bundle) Migrate(ctx context.Context) error {
	return pgadapter.Migrate(ctx, b.pool, pgmigrations.Files, pgadapter.MigrationOptions{
		LockTimeout: b.lockTimeout,
	})
}

type PostgresPoolStats struct {
	MaxConnections           int64
	TotalConnections         int64
	AcquiredConnections      int64
	IdleConnections          int64
	EmptyAcquireCount        int64
	EmptyAcquireWaitDuration time.Duration
	CanceledAcquireCount     int64
}

func (b *Bundle) PoolStats() PostgresPoolStats {
	if b == nil || b.pool == nil {
		return PostgresPoolStats{}
	}
	st := b.pool.Stat()
	if st == nil {
		return PostgresPoolStats{}
	}
	return PostgresPoolStats{
		MaxConnections:           int64(st.MaxConns()),
		TotalConnections:         int64(st.TotalConns()),
		AcquiredConnections:      int64(st.AcquiredConns()),
		IdleConnections:          int64(st.IdleConns()),
		EmptyAcquireCount:        st.EmptyAcquireCount(),
		EmptyAcquireWaitDuration: st.EmptyAcquireWaitTime(),
		CanceledAcquireCount:     st.CanceledAcquireCount(),
	}
}

func (b *Bundle) AppliedMigrations(ctx context.Context) (int, error) {
	if b == nil || b.pool == nil {
		return 0, fmt.Errorf("storage pool unavailable")
	}
	var count int
	if err := b.pool.QueryRow(ctx, `SELECT COUNT(*) FROM schema_migration`).Scan(&count); err != nil {
		return 0, err
	}
	return count, nil
}

func (b *Bundle) SeedDemo(ctx context.Context, adminUsername, adminPasswordHash string) error {
	tx, err := b.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin seed: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `
		INSERT INTO user_account(user_name, display_name, password_hash, role, status)
		VALUES ($1, 'XiaoLanHe Admin', $2, 'admin', 'active')
		ON CONFLICT (user_name) DO UPDATE SET
			password_hash = EXCLUDED.password_hash,
			role = 'admin',
			status = 'active',
			updated_at = NOW()`, adminUsername, adminPasswordHash); err != nil {
		return fmt.Errorf("seed admin: %w", err)
	}

	var gameID int64
	if err := tx.QueryRow(ctx, `
		INSERT INTO game(slug, name, summary, description, developer, publisher, platforms, aliases, status)
		VALUES ('xiaolanhe-demo', '小蓝盒 Demo', '用于本地演示的游戏', '可用于验证目录、价格和社区讨论。', 'XiaoLanHe Studio', 'XiaoLanHe', '["pc"]'::jsonb, '["demo"]'::jsonb, 'active')
		ON CONFLICT (LOWER(slug)) DO UPDATE SET
			name = EXCLUDED.name,
			summary = EXCLUDED.summary,
			description = EXCLUDED.description,
			status = 'active',
			updated_at = NOW()
		RETURNING id`).Scan(&gameID); err != nil {
		return fmt.Errorf("seed game: %w", err)
	}

	var editionID int64
	if err := tx.QueryRow(ctx, `
		INSERT INTO game_edition(game_id, code, name, description, status)
		VALUES ($1, 'standard', '标准版', 'Demo 标准版', 'active')
		ON CONFLICT (game_id, code) DO UPDATE SET
			name = EXCLUDED.name,
			description = EXCLUDED.description,
			status = 'active',
			updated_at = NOW()
		RETURNING id`, gameID).Scan(&editionID); err != nil {
		return fmt.Errorf("seed edition: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO game_price(edition_id, region_code, currency, amount_minor)
		VALUES ($1, 'GLOBAL', 'USD', 1999)
		ON CONFLICT (edition_id, region_code, currency) WHERE active_until IS NULL DO UPDATE SET
			amount_minor = EXCLUDED.amount_minor,
			updated_at = NOW()`, editionID); err != nil {
		return fmt.Errorf("seed price: %w", err)
	}

	var campaignID int64
	if err := tx.QueryRow(ctx, `
		INSERT INTO coupon_campaign(code, name, status, starts_at, ends_at)
		VALUES ('DEMO-WELCOME', 'Demo welcome campaign', 'active', '2020-01-01T00:00:00Z', '2099-01-01T00:00:00Z')
		ON CONFLICT (LOWER(code)) DO UPDATE SET
			name = EXCLUDED.name,
			status = 'active',
			starts_at = EXCLUDED.starts_at,
			ends_at = EXCLUDED.ends_at,
			updated_at = NOW()
		RETURNING id`).Scan(&campaignID); err != nil {
		return fmt.Errorf("seed coupon campaign: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO coupon_definition(campaign_id, code, name, discount_type, percentage_bps, currency, minimum_minor, total_stock, per_user_limit, game_id, edition_id)
		VALUES ($1, 'WELCOME20', 'Demo 20% off', 'percentage', 2000, 'USD', 1000, 1000, 1, $2, $3)
		ON CONFLICT (LOWER(code)) DO UPDATE SET
			campaign_id = EXCLUDED.campaign_id,
			name = EXCLUDED.name,
			discount_type = EXCLUDED.discount_type,
			fixed_minor = NULL,
			percentage_bps = EXCLUDED.percentage_bps,
			currency = EXCLUDED.currency,
			minimum_minor = EXCLUDED.minimum_minor,
			total_stock = GREATEST(coupon_definition.claimed_stock, EXCLUDED.total_stock),
			per_user_limit = EXCLUDED.per_user_limit,
			game_id = EXCLUDED.game_id,
			edition_id = EXCLUDED.edition_id,
			updated_at = NOW()`, campaignID, gameID, editionID); err != nil {
		return fmt.Errorf("seed coupon: %w", err)
	}

	return tx.Commit(ctx)
}

// EnsureDemoUser idempotently creates a non-admin demo user (role='user',
// status='active') with zero user_session writes. It normalizes username to
// lowercase, uses ON CONFLICT DO NOTHING (protecting both UNIQUE(user_name) and
// uk_user_account_name_normalized), and refuses if an existing case-insensitive
// match is not an active regular user.
func (b *Bundle) EnsureDemoUser(ctx context.Context, username, displayName, passwordHash string) (int64, error) {
	if b == nil || b.pool == nil {
		return 0, fmt.Errorf("storage pool unavailable")
	}
	normalized := strings.ToLower(strings.TrimSpace(username))
	display := strings.TrimSpace(displayName)
	if normalized == "" || display == "" || strings.TrimSpace(passwordHash) == "" {
		return 0, fmt.Errorf("demo user requires non-empty username, displayName, and passwordHash")
	}
	if _, err := b.pool.Exec(ctx, `
		INSERT INTO user_account(user_name, display_name, password_hash, role, status)
		VALUES ($1, $2, $3, 'user', 'active')
		ON CONFLICT DO NOTHING`, normalized, display, passwordHash); err != nil {
		return 0, fmt.Errorf("insert demo user %q: %w", normalized, err)
	}
	var (
		id     int64
		role   string
		status string
	)
	if err := b.pool.QueryRow(ctx, `
		SELECT id, role, status
		FROM user_account
		WHERE LOWER(user_name) = LOWER($1)
		LIMIT 1`, normalized).Scan(&id, &role, &status); err != nil {
		return 0, fmt.Errorf("lookup demo user %q: %w", normalized, err)
	}
	if role != "user" || status != "active" {
		return 0, fmt.Errorf("refuse demo user %q: existing account has role=%q status=%q", normalized, role, status)
	}
	return id, nil
}
