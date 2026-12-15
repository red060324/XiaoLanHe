# Spec: Unified PostgreSQL (pgvector + AGE) Storage, Pluggable Repository Layer & Decoupled Configuration

## 1. Goal

Consolidate XiaoLanHe's relational storage and LightRAG's vector/KV/doc-status/graph persistence into a **single PostgreSQL 17 instance** (with `pgvector` + `Apache AGE`), retain **Redis** and **LightRAG** as first-class components, decouple repository wiring behind clean `Store` interfaces and a unified storage factory, and refactor rigid/hardcoded configuration contracts so the entire stack runs reliably on a **2 vCPU / 2 GiB RAM** Alibaba Cloud ECS server (Hangzhou) as well as local dev environments.

## 2. Scope & Decisions

1. **Database Engine Cutover (PostgreSQL Only)**:
   - Replace MySQL 8.4 runtime stores (`internal/*/repository/mysql`, `internal/adapter/mysql`, `internal/adapter/mysqltx`, `migrations/mysql`) with clean `pgx/v5` PostgreSQL implementations (`internal/*/repository/postgres`, `internal/adapter/postgres`, `migrations/postgres`).
   - Remove obsolete one-off migration tools (`cmd/migrate-postgres-to-mysql`, `internal/migration/postgrestomysql`) and Milvus-only bootstrap scripts no longer used in the PG stack.
   - Use two isolated logical databases inside one PostgreSQL instance: `xiaolanhe` (application tables) and `lightrag` (LightRAG KV, doc status, `pgvector` HNSW vectors, and `PGGraphStorage` Apache AGE graph).
2. **Pluggable Storage & Clean Repository Interfaces**:
   - Consolidate implicit type-asserted sub-interfaces (`MetadataConversationStore`, `FeedbackStore`, `SessionTitleStore`, `detailedCatalogStore`) into explicit `usecase` store contracts so the Go compiler verifies every storage backend completely.
   - Introduce a unified storage composition package `internal/storage` (`Bundle` + `Open(ctx, cfg)`) consumed by `cmd/xiaolanhe/main.go` and `cmd/seed/main.go`, keeping driver-specific initialization completely outside `main.go` and `usecase`.
   - Update `.hooks/check-architecture.sh` so Clean Architecture enforces driver isolation (`entity`/`usecase`/`presenter`/`entry` never import `pgx`, `mysql`, `database/sql`, `redis`, `eino`, or `hertz`) instead of forbidding PostgreSQL.
3. **Retain Redis & LightRAG (with Decoupled Health/Storage Contracts)**:
   - Keep Redis for working state, profile cache, async memory leases, Steam multi-region price cache, and optional flash sale admission.
   - Keep `LightRAG` HTTP API as the sole knowledge boundary, but decouple `internal/knowledge/repository/lightrag/client.go` from hardcoded `MilvusVectorDBStorage` / `Workers == 2` / mandatory 5-state filesystem rebuild fence:
     - Make `ExpectedKVStorage`, `ExpectedVectorStorage`, `ExpectedGraphStorage`, `ExpectedDocStatusStorage`, `ExpectedWorkers`, and `FenceMode` (`none` | `strict`) configurable via environment variables.
     - Default to PostgreSQL LightRAG contract (`PGKVStorage`, `PGVectorStorage`, `PGGraphStorage`, `PGDocStatusStorage`, `FenceMode=none`) while still supporting `NetworkXStorage` or `MilvusVectorDBStorage` via config without code changes.
4. **Low-Coupling Configuration Refactor (`internal/config`)**:
   - Introduce top-level `XLH_ENV` (`local` | `docker` | `prod`, default `prod`) that derives sensible transport security defaults for loopback/private-network deployments while keeping explicit per-component overrides.
   - Expose previously hardcoded parameters (`XLH_STEAM_PRICE_REGIONS`, `XLH_STEAM_PRICE_TTL`, `XLH_STEAM_PRICE_TIMEOUT`, `XLH_LIGHTRAG_FENCE_MODE`, `XLH_LIGHTRAG_VECTOR_STORAGE`, `XLH_LIGHTRAG_GRAPH_STORAGE`, `XLH_LIGHTRAG_KV_STORAGE`, `XLH_LIGHTRAG_DOC_STATUS_STORAGE`, `XLH_LIGHTRAG_WORKERS`).
   - Only validate optional subsystem configs (e.g., RocketMQ for flash sale, Milvus fence for `strict` fence mode) when those features are actually enabled.
5. **2 vCPU / 2 GiB ECS Deployment Packaging**:
   - Provide `deploy/postgres/Dockerfile` (official `pgvector/pgvector:pg17` + compiled `Apache AGE` extension + auto-init script creating `xiaolanhe` and `lightrag` databases with `vector` and `age` extensions).
   - Provide `deploy/docker-compose.ecs-2g.yml` running the lean 4-container stack: `postgres` (tuned ~220 MB), `redis` (~35 MB), `lightrag` (~350 MB), and `xiaolanhe` (~45 MB), plus China-friendly build/deploy instructions.

## 3. Non-Goals

- No UI redesign or API contract breakage for existing frontend endpoints (`/api/chat/*`, `/api/community/*`, `/api/games/*`, `/api/account/*`, `/api/knowledge/*`).
- No removal of Redis or LightRAG.
- No live production data migration from MySQL (fresh PostgreSQL schema + seed).

## 4. Acceptance Criteria

1. `go vet ./...`, `go test -race -count=1 ./...`, `make eval`, `make web-test`, `make architecture`, `make hooks`, and `go build -o xiaolanhe ./cmd/xiaolanhe` all pass 100%.
2. `cmd/xiaolanhe/main.go` and `cmd/seed/main.go` contain zero direct PostgreSQL/MySQL driver wiring; all store construction goes through `internal/storage`.
3. `LightRAG` client accepts configurable storage backends (`PGKVStorage`/`PGVectorStorage`/`PGGraphStorage`/`PGDocStatusStorage` or `NetworkXStorage`) without requiring Milvus fence files when `XLH_LIGHTRAG_FENCE_MODE=none`.
4. Local Docker integration test / smoke run boots `PostgreSQL (pgvector + AGE)` + `Redis` + `LightRAG` + `XiaoLanHe` cleanly, runs migrations + seed, and passes `/healthz` + `/readyz`.
