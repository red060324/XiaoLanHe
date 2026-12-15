# Tasks: Unified PostgreSQL Storage & Decoupled Configuration

- [x] **T1**: Consolidate fragmented store interfaces (`ConversationStore`, `catalog.Store`) and decouple `internal/config` (`XLH_ENV`, PG DSN, `LightRAG` storage/fence config, `SteamPrice` config) + `lightrag/client.go`.
- [x] **T2**: Create `migrations/postgres/` (complete unified schema covering `001~031`) and `internal/adapter/postgres/` (`pgxpool` opener, advisory-lock migrator, `ConversationStore`).
- [x] **T3**: Implement PostgreSQL repositories for `account`, `assistant` (`memory`, `profile`), `catalog`, `community`, `promotion`, `order`, and `flashsale`.
- [x] **T4**: Create `internal/storage` composition factory (`Bundle`, `Open`, `Seed`) and rewire `cmd/xiaolanhe/main.go` and `cmd/seed/main.go`.
- [x] **T5**: Remove MySQL repositories/migrations/cutover tools, update `.hooks/check-architecture.sh`, `Makefile`, `ARCHITECTURE.md`, `.github/workflows/go.yml`, `deploy/docker-compose.middleware.yml`, and `Dockerfile`.
- [x] **T6**: Add `deploy/postgres/Dockerfile` (`pgvector` + `Apache AGE`), `deploy/postgres/init/01-init-dbs.sql`, `deploy/docker-compose.ecs-2g.yml`, and `deploy/ecs-2g.env.example` tuned for 2 vCPU / 2 GiB Alibaba Cloud ECS.
- [x] **T7**: Run full test suite (`go test -race ./...`, `make eval`, `make web-test`, `make web-build`, `make architecture`, `make hooks`, `make spec-drift`), validate Docker Compose manifests, and write `report.md`.
