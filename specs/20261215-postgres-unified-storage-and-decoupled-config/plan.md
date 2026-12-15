# Plan: Unified PostgreSQL Storage & Decoupled Configuration

## Phase 1: Contract & Config Decoupling
1. **Clean Store Interfaces**:
   - Merge `MetadataConversationStore`, `FeedbackStore`, and `SessionTitleStore` into `internal/usecase/chat.go` (`ConversationStore`) and merge `detailedCatalogStore` into `internal/catalog/usecase/service.go` (`Store`).
2. **Modular Low-Coupling Config (`internal/config/config.go`)**:
   - Add `XLH_ENV` (`local` | `docker` | `prod`), PostgreSQL DSN validation (`postgres://` / `postgresql://`), `SteamPriceConfig` (`Regions`, `PriceTTL`, `Timeout`), and decoupled `LightRAGConfig` (`KVStorage`, `VectorStorage`, `GraphStorage`, `DocStatusStorage`, `Workers`, `FenceMode`).
   - Update `internal/knowledge/repository/lightrag/client.go` to validate against configured storage expectations and skip filesystem fence verification when `FenceMode == "none"`.
   - Update `internal/adapter/steamprice/client.go` to accept configured default regions and TTL.

## Phase 2: PostgreSQL Schema, Migrations & Repositories
1. **Embedded Migrations (`migrations/postgres/`)**:
   - Create clean, idempotent PostgreSQL DDL migrations covering all 31 tables/columns from current schema (`user_account`, `user_session`, `player_profile` with `inferred_preferences` & `auto_memory_enabled`, `conversation_session` with `title` & summary watermark, `conversation_message` with `metadata` JSONB, `chat_feedback`, `game` with `platforms` & `aliases`, `game_edition`, `game_price`, `community_post` with `topics` JSONB, `community_comment`, `community_reaction`, `coupon_*`, `purchase_order*`, `payment_record`, `game_entitlement`, `flash_sale_*`).
2. **PostgreSQL Pool & Migrator (`internal/adapter/postgres/`)**:
   - Implement `Open(ctx, dsn, opts)` (`pgxpool.Pool`), advisory-locked `Migrate(ctx, pool, fsys)`, and `ConversationStore` (including metadata, feedback upsert/delete, and title updates).
3. **Domain Repositories (`internal/*/repository/postgres/`)**:
   - Implement `account`, `assistant` (`memory.go` & `profile.go`), `catalog` (including `SearchDetailed` fuzzy/alias disambiguation), `community` (including `topics` JSONB `@>` filtering), `promotion`, `order`, and `flashsale` repositories on `pgxpool.Pool` using historical `41a1657~1` as reference and upgrading to all current contracts.
4. **Unified Storage Factory (`internal/storage/`)**:
   - Expose `Bundle` holding all domain `Store` interfaces + `Seed(ctx, adminUser, adminPass)` + `Close()`.
   - Rewire `cmd/xiaolanhe/main.go` and `cmd/seed/main.go` to consume `internal/storage.Open`.

## Phase 3: Remove MySQL Legacy & Update Gates/Deploy
1. Delete `internal/*/repository/mysql`, `internal/adapter/mysql`, `internal/adapter/mysqltx`, `migrations/mysql`, `cmd/migrate-postgres-to-mysql`, `internal/migration/postgrestomysql`, and `deploy/docker-compose.middleware.yml` MySQL service.
2. Update `.hooks/check-architecture.sh`, `Makefile`, `ARCHITECTURE.md`, and `Dockerfile` (use China-friendly `alpine:3.20` final stage instead of `gcr.io/distroless`).
3. Create `deploy/postgres/Dockerfile` (`pgvector/pgvector:pg17` + Apache AGE + init SQL for `xiaolanhe` and `lightrag` DBs) and `deploy/docker-compose.ecs-2g.yml` (PostgreSQL + Redis + LightRAG + XiaoLanHe tuned for 2 vCPU / 2 GiB RAM).

## Phase 4: Verification & Smoke Test
1. Run `gofmt`, `go vet`, `go test -race -count=1 ./...`, `make eval`, `make web-test`, `make architecture`, `make hooks`.
2. Boot local PostgreSQL (pgvector + AGE) + Redis + LightRAG + XiaoLanHe and verify `/healthz`, `/readyz`, seed, and live chat/knowledge endpoints.
