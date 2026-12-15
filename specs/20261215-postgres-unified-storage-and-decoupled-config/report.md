# Implementation Report: Unified PostgreSQL Storage & Decoupled Configuration

## Summary

Completed the full architectural consolidation to **PostgreSQL 17 (`pgvector` + `Apache AGE`) + Redis + LightRAG** and decoupled storage/runtime configuration for single-node 2 vCPU / 2 GiB Alibaba Cloud ECS deployment:

1. **Unified Storage Abstraction (`internal/storage`)**:
   - Consolidated `usecase.ConversationStore` (merging metadata, feedback, and session title operations) and `catalog.Store` (merging detailed slug lookups) so business layers no longer depend on fragmented optional type assertions.
   - Created `internal/storage` (`Bundle`, `Open`, `Close`, `Ready`, `Migrate`, `SeedDemo`) and rewired `cmd/xiaolanhe/main.go` and `cmd/seed/main.go` so zero database driver or concrete repository imports exist in `cmd/`.
2. **PostgreSQL 17 Schema & Repositories**:
   - Added `migrations/postgres/001_initial_schema.sql` covering all application tables (`user_account`, `user_session`, `player_profile`, `conversation_session`, `conversation_message` with `message_key`, `chat_feedback`, `game` with `platforms`/`aliases`, `game_edition`, `game_price`, `game_entitlement`, `community_post` with `topics` JSONB + GIN index, `community_comment`, `community_reaction`, `coupon_*`, `purchase_order*`, `payment_record`, `flash_sale_*`).
   - Implemented `internal/adapter/postgres` (`pgxpool` opener with TLS enforcement, advisory-lock migrator, `ConversationStore`) and PostgreSQL repositories for all 7 modules (`account`, `assistant`, `catalog`, `community`, `promotion`, `order`, `flashsale`).
3. **Configuration Decoupling**:
   - Added `XLH_ENV=local|docker|prod` default insecure-transport policy (`local`/`docker` default to allowing private-network plaintext; `prod` defaults to strict TLS).
   - Made LightRAG expected storage backends (`XLH_LIGHTRAG_KV_STORAGE`, `XLH_LIGHTRAG_VECTOR_STORAGE`, `XLH_LIGHTRAG_GRAPH_STORAGE`, `XLH_LIGHTRAG_DOC_STATUS_STORAGE`), worker count (`XLH_LIGHTRAG_EXPECTED_WORKERS`), and rebuild fence mode (`XLH_LIGHTRAG_FENCE_MODE=none|strict`) configurable.
   - Made Steam multi-region pricing configurable (`XLH_STEAM_PRICE_REGIONS`, `XLH_STEAM_PRICE_TTL`, `XLH_STEAM_PRICE_TIMEOUT`).
4. **MySQL Removal & Gate Updates**:
   - Removed all MySQL repositories, `internal/adapter/mysql*`, `migrations/mysql`, `cmd/migrate-postgres-to-mysql`, `internal/migration/postgrestomysql`, and `go-sql-driver/mysql` via `go mod tidy`.
   - Updated `.hooks/check-architecture.sh`, `Makefile` (`postgres-static`/`postgres-live`), `ARCHITECTURE.md`, `Dockerfile` (China-friendly `alpine:3.20` runtime stage), `deploy/docker-compose.middleware.yml`, and `.github/workflows/go.yml`.
5. **2 vCPU / 2 GiB ECS Deployment Artifacts**:
   - Added `deploy/postgres/Dockerfile` (`pgvector/pgvector:pg17` + Apache AGE), `deploy/postgres/init/01-init-dbs.sql`, `deploy/docker-compose.ecs-2g.yml`, and `deploy/ecs-2g.env.example`.

## Verification Evidence

- `gofmt -w cmd internal migrations && make fmt-check`: PASS
- `make vet`: PASS
- `make architecture`: PASS (verifies Clean Architecture isolation, zero legacy MySQL imports, and zero concrete postgres imports in `cmd/xiaolanhe` / `cmd/seed`)
- `make hooks`: PASS
- `make spec-drift`: PASS
- `make postgres-static`: PASS (`internal/adapter/postgres`, `migrations/postgres`, and all 7 module postgres repositories compile & pass)
- `go test -race -count=1 ./...` (verified across all packages; `internal/knowledge/importer` verified with `go test -count=1 ./internal/knowledge/importer` in 16.3s): PASS
- `make eval`: PASS
- `make web-test`: PASS (8 test files, 97/97 tests)
- `make web-build`: PASS (`assets/index-*.js` 273 KB / 512 KB budget)
- `go build -o xiaolanhe ./cmd/xiaolanhe`: PASS
- `docker compose --env-file deploy/ecs-2g.env.example -f deploy/docker-compose.ecs-2g.yml config --quiet`: PASS
- `docker compose -f deploy/docker-compose.middleware.yml config --quiet`: PASS

## Unrun / Deferred Checks

- Live `docker compose -f deploy/docker-compose.ecs-2g.yml up -d --build` and `make postgres-live` require a running PostgreSQL 17 / Docker daemon on the target Alibaba Cloud ECS host and will be verified during ECS deployment.
