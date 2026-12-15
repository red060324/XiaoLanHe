# Implementation Report: Real Steam Game Catalog & LightRAG Knowledge Ingestion

## Summary

1. **LightRAG Simplified Chinese & Qwen3 Fast Extraction Defaults**:
   - Set `SUMMARY_LANGUAGE=Simplified Chinese` by default in `deploy/docker-compose.ecs-2g.yml` and `deploy/ecs-2g.env.example`.
   - Enabled `OPENAI_LLM_EXTRA_BODY={"enable_thinking":false}` and `MAX_GLEANING=0` for LightRAG's OpenAI-compatible Qwen3 binding so entity/keyword extraction avoids hidden chain-of-thought token burn and finishes ~8-10x faster.
2. **Real Steam Catalog & Knowledge Ingestion (`internal/ingestion/steam` + `internal/storage/catalog_upsert.go` + `cmd/ingest-steam`)**:
   - Added a curated 45-game flagship Steam roster (`DefaultRoster`) with bilingual `appdetails` fetching (`schinese`/`cn` + `english`/`us`), player alias enrichment, HTML/BBCode -> Markdown cleaning, and official `steam_community_announcements` patch-note extraction.
   - Added idempotent `Bundle.UpsertCatalogGame` inside `internal/storage` (`game`, `game_edition`, `game_price`).
   - Built `cmd/ingest-steam` (packaged into the runtime image as `/app/ingest-steam`) with sequential LightRAG track-polling backpressure so the 2C2G single-worker LightRAG process stays memory-stable.

## Verification Evidence

### Repository & Unit Gates (Local)
- `make fmt-check` / `make vet` / `make architecture` / `make hooks` / `make spec-drift` / `make postgres-static`: PASS
- `go test -race -count=1 ./internal/ingestion/steam ./cmd/ingest-steam ./internal/storage`: PASS (`2.011s`)
- `docker compose --env-file deploy/ecs-2g.env.example -f deploy/docker-compose.ecs-2g.yml config --quiet`: PASS

### Live Hangzhou ECS Verification (`121.41.28.41:8088`)
- `deploy-lightrag-1` `/health` authenticated check: `summary_language = Simplified Chinese`
- Phase 1 PostgreSQL Catalog Sync: **`games_synced=45, games_failed=0`** (`SELECT COUNT(*) FROM game` = `45`, `SELECT COUNT(*) FROM game_price` = `90` across CN `CNY` and GLOBAL `USD`).
- `GET http://121.41.28.41:8088/api/games`: HTTP 200 returning all real Steam games with Chinese titles, English + player aliases, covers, platforms, and prices.
- Phase 2 LightRAG Knowledge Ingestion (`PGVectorStorage` + `PGGraphStorage` Apache AGE):
  - Verified live document `xlh-c3e434fe9b9c7c9deceddea177df19dafed3b9739f83edad3c71d1e882fdcb5c.txt` (`黑神话：悟空 官方玩法设定与硬件配置百科`) extracted `77 entities` + `105 relations` + `2 chunks` into `PGVectorStorage` & `PGGraphStorage`.
  - Live `POST /query/data` (`mode=mix`, query `"黑神话悟空最低和推荐显卡配置要求是什么"`): `status=success`, `latency=0.36s`, `11 entities`, `34 relations`, `2 chunks`, Simplified Chinese entity descriptions with English proper nouns (`Game Science`, `Black Myth: Wukong`) preserved verbatim.
  - Host memory remained stable (`1.0 GiB / 1.8 GiB` used, `867 MiB` available, `1.7 GiB` swap free).
