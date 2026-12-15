# Test Plan: Unified PostgreSQL Storage & Decoupled Configuration

1. **Config & LightRAG Contract Unit Tests**:
   - `go test -race -count=1 ./internal/config/... ./internal/knowledge/repository/lightrag/... ./internal/adapter/steamprice/...`
   - Verify `XLH_ENV=local|docker|prod` defaults, PostgreSQL DSN validation, configurable `PGVectorStorage`/`PGGraphStorage`/`NetworkXStorage`, and `FenceMode=none` vs `strict`.
2. **Repository & Migration Verification**:
   - `go test -race -count=1 ./migrations/postgres/... ./internal/adapter/postgres/... ./internal/storage/...`
   - Verify SQL syntax, deterministic migration ordering, and full schema coverage.
3. **Full Backend, Eval & Frontend Regression**:
   - `go vet ./...`
   - `go test -race -count=1 ./...`
   - `make eval` (110/110 assistant replay cases)
   - `make web-test` (97/97 frontend tests)
4. **Architecture & Repo Gates**:
   - `make fmt-check`
   - `make architecture`
   - `make hooks`
   - `make spec-drift`
5. **Live Stack Smoke Test**:
   - Boot `PostgreSQL (pgvector + AGE)` + `Redis` + `LightRAG` (`PGKVStorage`/`PGVectorStorage`/`PGGraphStorage`/`PGDocStatusStorage`) + `XiaoLanHe`, run `cmd/seed`, and verify `GET /healthz` and `GET /readyz`.
