# Tasks: Real Steam Game Catalog & LightRAG Knowledge Ingestion

- [x] **T1**: Add `SUMMARY_LANGUAGE=Simplified Chinese` default (plus `OPENAI_LLM_EXTRA_BODY={"enable_thinking":false}` & `MAX_GLEANING=0` fast extraction tuning for Qwen3) to `deploy/docker-compose.ecs-2g.yml` and `deploy/ecs-2g.env.example`.
- [x] **T2**: Implement `internal/ingestion/steam` (curated 45-game roster, Steam Store/News HTTP client with retry & pacing, HTML/BBCode -> Markdown cleaner, draft builders) + unit tests.
- [x] **T3**: Implement `UpsertCatalogGame` in `internal/storage` for idempotent PostgreSQL `game` / `game_edition` / `game_price` synchronization.
- [x] **T4**: Implement `cmd/ingest-steam` CLI with sequential LightRAG track-polling backpressure so single-worker 2C2G LightRAG ingests cleanly.
- [x] **T5**: Run `make fmt-check`, `make vet`, `make architecture`, `make hooks`, `make spec-drift`, and `go test -race ./...`; deploy to Hangzhou ECS, verify `summary_language=Simplified Chinese`, execute live catalog + knowledge ingestion, and record evidence in `report.md`.
