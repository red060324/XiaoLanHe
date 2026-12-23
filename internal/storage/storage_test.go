package storage

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/red060324/XiaoLanHe/internal/account/repository/password"
	"github.com/red060324/XiaoLanHe/internal/config"
)

func TestEnsureDemoUserIntegration(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("XLH_POSTGRES_TEST_DSN"))
	if dsn == "" {
		t.Skip("XLH_POSTGRES_TEST_DSN is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	cfg := config.DatabaseConfig{
		AllowInsecure:        true,
		MaxOpenConnections:   4,
		MaxIdleConnections:   2,
		MigrationLockTimeout: 5 * time.Second,
	}
	bundle, err := Open(ctx, dsn, cfg)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer bundle.Close()
	if err := bundle.Migrate(ctx); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	hash, err := (password.Bcrypt{}).Hash("demo-random-secret-123456")
	if err != nil {
		t.Fatalf("Hash: %v", err)
	}

	// Seed an admin account with mixed-case name to verify case-insensitive refusal.
	if err := bundle.SeedDemo(ctx, "AdminCaseTest", hash); err != nil {
		t.Fatalf("SeedDemo: %v", err)
	}
	if _, err := bundle.EnsureDemoUser(ctx, "admincasetest", "Attacker", hash); err == nil {
		t.Fatalf("EnsureDemoUser must refuse existing admin account (case-insensitive)")
	}

	// Verify admin role stayed untouched.
	var adminRole string
	if err := bundle.pool.QueryRow(ctx, `SELECT role FROM user_account WHERE LOWER(user_name) = 'admincasetest'`).Scan(&adminRole); err != nil {
		t.Fatalf("query admin role: %v", err)
	}
	if adminRole != "admin" {
		t.Fatalf("admin role was modified: %q", adminRole)
	}

	// Create regular demo user idempotently and verify 0 user_session rows.
	id1, err := bundle.EnsureDemoUser(ctx, "Demo_Player_K", "老K游戏笔记", hash)
	if err != nil || id1 <= 0 {
		t.Fatalf("first EnsureDemoUser failed: id=%d err=%v", id1, err)
	}
	id2, err := bundle.EnsureDemoUser(ctx, "demo_player_k", "老K游戏笔记", hash)
	if err != nil || id2 != id1 {
		t.Fatalf("second EnsureDemoUser must return same id=%d, got id=%d err=%v", id1, id2, err)
	}
	var sessionCount int
	if err := bundle.pool.QueryRow(ctx, `SELECT COUNT(*) FROM user_session WHERE user_id = $1`, id1).Scan(&sessionCount); err != nil {
		t.Fatalf("count user_session: %v", err)
	}
	if sessionCount != 0 {
		t.Fatalf("EnsureDemoUser must write 0 user_session rows, got %d", sessionCount)
	}
}
