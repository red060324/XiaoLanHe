# Plan: Real Steam Game Catalog & LightRAG Knowledge Ingestion

## 1. Architecture & Module Boundaries

- **`internal/ingestion/steam`** (new pure-Go adapter/parser package):
  - `Roster`: default curated list of ~45 popular Steam AppIDs with canonical `slug`, extra player aliases (e.g. `老头环`, `黑猴`, `博德3`, `大表哥2`, `apex`, `cs2`, `pubg`), and a `KnowledgeTier` boolean marking the ~18 flagship titles for LightRAG graph ingestion.
  - `Client`: bounded HTTP client calling:
    - `https://store.steampowered.com/api/appdetails?appids=<id>&l=schinese&cc=cn`
    - `https://store.steampowered.com/api/appdetails?appids=<id>&l=english&cc=us`
    - `https://api.steampowered.com/ISteamNews/GetNewsForApp/v2/?appid=<id>&count=6&feeds=steam_community_announcements`
    with `15s` per-request timeout, `1.5s` polite pacing, and exponential backoff on HTTP 429 / transient 5xx.
  - `Cleaner`: deterministic HTML (`<br>`, `<p>`, `<li>`, `<h1>..<h6>`, entity unescaping) and Steam BBCode (`[h1]..[h3]`, `[*]`, `[list]`, `[url=...]`, `[img]`, `[table]`) cleaner producing compact, high-signal Markdown for `game.description` and `knowledgeentity.DocumentDraft`.
- **`internal/storage/catalog_upsert.go`**:
  - Adds `CatalogSeedGame` / `CatalogSeedPrice` and `(b *Bundle) UpsertCatalogGame(ctx, game)` inside `internal/storage`, keeping concrete `pgx` SQL encapsulated inside `internal/storage` in compliance with `.hooks/check-architecture.sh`.
- **`cmd/ingest-steam/main.go`**:
  - CLI flags: `--appids` (optional CSV override), `--catalog-only` / `--with-knowledge` (default `true`), `--news-per-game` (default `1` latest substantial official patch/update post >= 200 chars), `--pace` (default `1500ms`), `--wait-lightrag` (default `true`, polls LightRAG track status until `PROCESSED` or timeout before sending the next doc so the 512MB single-worker LightRAG container stays flat in RAM).
- **`deploy/docker-compose.ecs-2g.yml` & `deploy/ecs-2g.env.example`**:
  - Add `SUMMARY_LANGUAGE: ${XLH_LIGHTRAG_SUMMARY_LANGUAGE:-Simplified Chinese}`.

## 2. Rollout & Failure Handling

- Every per-game Steam fetch failure logs a structured warning and continues to the next AppID rather than aborting the whole batch, exiting non-zero only if zero games succeed or fatal DB/LightRAG auth fails.
- Re-running `cmd/ingest-steam` is 100% idempotent:
  - PostgreSQL upserts on `LOWER(slug)` and `(game_id, code)` / active `(edition_id, region_code, currency)`;
  - LightRAG documents use `entity.NormalizeDraft` deterministic `xlh-<sha256>.txt` keys so unchanged docs are automatically skipped without re-billing DashScope LLM/Embedding tokens.
