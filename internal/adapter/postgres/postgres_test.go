package postgres

import (
	"context"
	"os"
	"testing"

	pgmigrations "github.com/red060324/XiaoLanHe/migrations/postgres"
)

func TestOpenRejectsEmptyAndInsecureWithoutOptIn(t *testing.T) {
	if _, err := Open(context.Background(), "", Options{}); err == nil {
		t.Fatal("expected error for empty DSN")
	}
	if _, err := Open(context.Background(), "mysql://user:pass@127.0.0.1:3306/db", Options{AllowInsecure: true}); err == nil {
		t.Fatal("expected error for non-postgres scheme")
	}
	if _, err := Open(context.Background(), "postgres://xlh:secret@127.0.0.1:5432/xiaolanhe?sslmode=disable", Options{AllowInsecure: false}); err == nil {
		t.Fatal("expected error when sslmode=disable without allowInsecure")
	}
}

func TestPostgresMigrationIntegration(t *testing.T) {
	dsn := os.Getenv("XLH_POSTGRES_TEST_DSN")
	if dsn == "" {
		t.Skip("XLH_POSTGRES_TEST_DSN is not set")
	}
	ctx := context.Background()
	pool, err := Open(ctx, dsn, Options{AllowInsecure: true})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer pool.Close()
	if err := Migrate(ctx, pool, pgmigrations.Files, MigrationOptions{}); err != nil {
		t.Fatalf("first Migrate: %v", err)
	}
	if err := Migrate(ctx, pool, pgmigrations.Files, MigrationOptions{}); err != nil {
		t.Fatalf("second idempotent Migrate: %v", err)
	}
	if err := pool.Ping(ctx); err != nil {
		t.Fatalf("Ping: %v", err)
	}
}
