# Spec: Real Steam Game Catalog & LightRAG Knowledge Ingestion

## 1. Goal

1. Configure LightRAG's default `SUMMARY_LANGUAGE` to `Simplified Chinese` in ECS deployment manifests so extracted graph entities, relationship descriptions, and query keywords align with Chinese user queries while preserving English proper nouns.
2. Provide a reusable, idempotent, rate-limited CLI tool (`cmd/ingest-steam`) that populates XiaoLanHe with real game data from official Steam APIs (verified directly reachable from the Hangzhou 2C2G ECS):
   - **PostgreSQL Catalog (`game`, `game_edition`, `game_price`)**: ~45 curated flagship Steam games (AAA, competitive multiplayer, roguelike/indie, co-op/simulation) with official Simplified Chinese names, English titles + common player abbreviations in `aliases`, clean descriptions, developer/publisher, release date, HD cover URL, supported platforms, and real CN (`CNY`) + US (`USD`) baseline prices (including `0` for F2P titles).
   - **LightRAG Knowledge Base (`XiaoLanHe-Knowledge-v1`)**: For a curated subset of ~18 high-frequency flagship games (configurable via flags), clean HTML/BBCode into structured Markdown and ingest:
     1. Official game overview, tags/modes, and PC/Mac minimum & recommended hardware requirements (`source_type: steam_guide`);
     2. Recent official developer announcements / patch notes from `steam_community_announcements` (`source_type: patch_notes`).

## 2. Non-Goals

- No fragile third-party HTML scraping of anti-bot websites or Mainland-blocked domains (e.g., `zh.wikipedia.org` timed out on Hangzhou ECS).
- No changes to the online Assistant Agent runtime or public HTTP API contracts.
- No flooding of the single-worker 2C2G LightRAG process: knowledge documents are submitted sequentially with pipeline backpressure polling.

## 3. Acceptance Criteria

1. `deploy/docker-compose.ecs-2g.yml` and `deploy/ecs-2g.env.example` default `SUMMARY_LANGUAGE` to `Simplified Chinese`, and live ECS `deploy-lightrag-1` `/health` reports `"summary_language": "Simplified Chinese"` before any document is ingested.
2. `internal/ingestion/steam` cleanly strips Steam HTML and BBCode tags, normalizes whitespace, parses Steam release dates and platform lists, extracts version numbers when present, and maps bilingual `appdetails` + `GetNewsForApp` payloads into domain drafts without external HTML scraper bloat.
3. `internal/storage.Bundle` exposes an idempotent `UpsertCatalogGame` transaction updating `game`, `game_edition`, and active `game_price` rows without breaking existing foreign keys (`community_post`, `game_entitlement`).
4. `cmd/ingest-steam` obeys `.hooks/check-architecture.sh` (wiring DB exclusively through `internal/storage` and LightRAG through `internal/knowledge`), supports `--catalog-only`, `--with-knowledge`, `--appids`, and `--knowledge-limit`, and waits for LightRAG pipeline completion between documents.
5. After live execution on Hangzhou ECS (`121.41.28.41:8088`), `/api/games` returns the real Steam catalog with covers/prices/aliases, and LightRAG contains processed `XiaoLanHe-Knowledge-v1` documents verified via `/query/data`.
