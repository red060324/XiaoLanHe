# Unified Agent Architecture Evolution — Delivery Report

- Spec: `specs/20261207-unified-agent-evolution/`
- Branch: `codex/unified-agent-evolution`
- Date: 2026-12-07
- Status: **PRE_MERGE Complete (T1–T14 DONE); ROLLOUT (T15) Pending Live Container/Model Environment**

## 1. Summary of Changes

### Phase 1: Mandatory Redis, Unified 4-Tier Pipeline, Catalog Disambiguation & Verified Citations (T1–T5)
- **Mandatory Redis & Architecture Gate (T1)**: Promoted `RedisConfig` (`XLH_REDIS_URL`, `XLH_REDIS_ALLOW_INSECURE`, `XLH_REDIS_KEY_PREFIX`) to mandatory top-level config with fail-closed startup and `/readyz` checks. Retired the dual `XLH_ADVANCED_AI_ENABLED` split into one unified adaptive pipeline. Added `redis/go-redis` ban for `usecase` and `entity` layers in `.hooks/check-architecture.sh`.
- **Catalog Schema & Fuzzy Disambiguation (T2)**: Added single-DDL migrations `028_add_game_platforms.sql` and `029_add_game_aliases.sql` (`game.platforms` and `game.aliases`). Implemented exact -> alias -> fuzzy edit-distance disambiguation (`ResolveDisambiguation`) and detailed price/platform/ownership queries (`SearchDetailed`, `FindDetailedBySlugs`).
- **Triage & Unified Contracts (T3)**: Added `Tier` (`T0_DIRECT`, `T1_CATALOG_FACT`, `T2_RESEARCH`, `T3_PLANNING`), `TriageDecision`, `EffectiveConstraints`, `MergeEffectiveConstraints`, `WorkingState`, `InferredPreferences`, union `requiredFacets <= 8` validation, inline `[ev_id]` extraction/sanitization, and `TriageNode`.
- **Parallel Retrieval & Deterministic ConstraintEngine (T4)**: Implemented `ParallelRetriever` (`errgroup`, independent per-source timeouts, `partial` degradation, bilingual `EvaluateFacetCoverage`) and deterministic `EvaluateCatalogCandidates` (hard budget, ownership, and platform filtering in Go).
- **Inline Citations & Composition Wiring (T5)**: Propagated server-issued `Evidence.ID` end-to-end, stripped fabricated `[ev_X]` markers, rendered footer citations strictly for actually cited valid IDs, and wired `UnifiedAssistant` in `cmd/xiaolanhe/main.go` (short-circuiting LightRAG on `T1_CATALOG_FACT`).

### Phase 2: Three-Tier Memory (Redis + MySQL), Gapless Compaction & User-Controlled Auto-Memory (T6–T9)
- **Redis L1/L2/L3 Store & Lock-Free Hot Path (T6)**: Implemented `internal/assistant/repository/redis/memory_store.go` (`LoadWorkingState`, `SaveWorkingState`, `AcquireMemoryLease`, `ReleaseMemoryLease`, `CachedProfileStore`). Raised recent chat window to 40 and removed `FOR UPDATE` locks on regular conversation reads.
- **Async Coalescing Compaction (T7)**: Decoupled post-turn compaction into `AsyncMemoryQueue` (per-session coalescing, Redis lease lock, graceful shutdown drain in `cmd/xiaolanhe/main.go`) with dual-threshold trigger (`>= 12` messages or `> threshold` runes) and 4-section structured JSON summaries.
- **Opt-In `autoMemoryEnabled` Toggle & Freeze Semantics (T8–T9)**: Added `autoMemoryEnabled` (default `false`) to `player_profile` `$.assistant`, HTTP `PUT /api/me/assistant-profile` (preserving frozen `inferredPreferences` when toggled off), atomic MySQL-transaction re-check in `SaveInferredPreferences`, `DELETE /api/me/assistant-profile/inferred`, and React `AccountSettings` UI + Vitest tests.

### Phase 3: Corrective Replan, Opt-In L3 Extractor, Full Observability & 60-Case Replay Eval (T10–T14)
- **LightRAG Kind-Quota Rerank & 1-Step `CorrectiveReplanNode` (T10)**: Updated `normalizeEvidence` and `SearchAdapter` to preserve `chunk` / `relationship` / `entity` quotas and annotate patch verification status (`verified`/`unverified`). Added bounded 1-step `CorrectiveReplanNode` in `internal/assistant/agent/eino/corrective_replan.go` (strictly excluding failed sources) integrated into `UnifiedAssistant`.
- **Opt-In Background L3 Preference Extractor (T11)**: Implemented `PreferenceExtractor` and `PreferenceExtractorNode` wired to `AsyncMemoryQueue.WithPostHook(...)`. Strictly enforces `userID > 0 && autoMemoryEnabled == true`, skips anonymous/opt-out users without invoking the LLM, and relies on atomic MySQL `SaveInferredPreferences` re-checking to prevent mid-flight opt-out races.
- **Full-Chain Observability & TTFT Metrics (T12)**: Propagated `X-Request-ID` into `context.Context` (`httpx.WithRequestID` / `httpx.RequestIDFromContext`) and server logs alongside internal `run_id` (never exposing `run_id` to end users). Added streaming TTFT histogram (`xiaolanhe_assistant_ttft_seconds`), fallback counters (`xiaolanhe_assistant_fallbacks_total`), and L3 extraction counters (`xiaolanhe_assistant_l3_extractions_total`) with bounded low-cardinality labels.
- **60-Case Executable Replay Eval Harness (T13)**: Added `internal/assistant/eval/replay.go` (`DefaultReplayCases()` / `RunReplaySuite`) executing 60 real runtime cases across 6 categories (catalog price & fuzzy disambiguation, graceful degradation & corrective replan, deterministic hard-constraint filtering, inline citation verification, `autoMemoryEnabled` privacy/freeze isolation, and T0 direct + L1 working state), integrated into `cmd/eval-assistant` and `make eval`.
- **Documentation & Verification (T14)**: Updated `ARCHITECTURE.md` and `specs/20261207-unified-agent-evolution/tasks.md`.

## 2. Verification Results

| Gate / Command | Result | Notes |
|---|---|---|
| `make fmt-check` | PASS | Clean formatting |
| `make vet` | PASS | Zero issues |
| `make eval` | PASS | Legacy fixture suite + **60/60** executable replay cases passed |
| `make web-test` | PASS | 7 test files, 93/93 Vitest tests passed |
| `make web-build` | PASS | Production entry bundle `259851/512000` bytes |
| `make hooks` | PASS | Text basics, doc links, placeholder checks clean |
| `make architecture` | PASS | Layer boundary checks (including `go-redis` ban in `usecase`/`entity`) clean |
| `make spec-drift` | PASS | Zero spec drift |
| `make mysql-static` | PASS | All MySQL repository and migration static tests passed |
| `go test -race -count=1 ./internal/... ./cmd/... ./migrations/...` | PASS | All Go packages pass under `-race` |

## 3. Known Environment & Rollout Gaps (Explicitly Deferred)

1. **`deploy` package Docker Compose test**: `TestLightRAGBootstrapAnnotatesExpansionAndExplicitExitFailures` in `./deploy` requires the `docker compose` CLI plugin, which is not installed on the current host PATH (`docker: unknown command: docker compose`).
2. **T15 (ROLLOUT)**: Live container stack integration (`make integration-live` against MySQL 8.4 + Redis 7.4 + LightRAG 1.5.7 + Milvus 2.6.11) and authorized real-LLM 60-case E2E latency/quality smoke comparison remain pending until executed in a live Docker/LLM environment.
3. **T16 (FOLLOW_UP)**: Distributed async queue + OpenTelemetry exporter migration is tracked for future horizontal scaling (`>= 2` stateless Go replicas).
