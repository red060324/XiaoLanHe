package main

import (
	"context"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/red060324/XiaoLanHe/internal/account/repository/password"
	"github.com/red060324/XiaoLanHe/internal/config"
	"github.com/red060324/XiaoLanHe/internal/storage"
)

func main() {
	databaseURL := strings.TrimSpace(os.Getenv("XLH_DATABASE_URL"))
	adminPassword := os.Getenv("XLH_SEED_ADMIN_PASSWORD")
	if databaseURL == "" || len(adminPassword) < 8 || len(adminPassword) > 72 {
		slog.Error("XLH_DATABASE_URL and an 8-72 byte XLH_SEED_ADMIN_PASSWORD are required")
		os.Exit(1)
	}
	databaseConfig, err := config.LoadDatabaseConfig()
	if err != nil {
		fail("load database configuration", err)
	}
	databaseConfig.MaxOpenConnections = 2
	databaseConfig.MaxIdleConnections = 1

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	stores, err := storage.Open(ctx, databaseURL, databaseConfig)
	if err != nil {
		fail("connect database", err)
	}
	defer stores.Close()

	if err := stores.Migrate(ctx); err != nil {
		fail("migrate database", err)
	}
	passwordHash, err := (password.Bcrypt{}).Hash(adminPassword)
	if err != nil {
		fail("hash admin password", err)
	}
	username := strings.TrimSpace(os.Getenv("XLH_SEED_ADMIN_USERNAME"))
	if username == "" {
		username = "admin"
	}
	if err := stores.SeedDemo(ctx, username, passwordHash); err != nil {
		fail("seed demo data", err)
	}
	slog.Info("seed completed", "outcome", "success")
}

func fail(action string, err error) {
	slog.Error(action, "error", err)
	os.Exit(1)
}
