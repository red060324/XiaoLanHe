# XiaoLanHe Architecture

## System Shape

XiaoLanHe is a modular monolith. Business modules share one Go deployment and
one PostgreSQL 17 system of record (`pgvector/pgvector:pg17`, wired through the
unified `internal/storage` factory), while owning their own usecase store
interfaces. Knowledge uses a unified dual-channel architecture: PostgreSQL 17
(`xiaolanhe` DB) persists authoritative document truth (`knowledge_documents`)
and structured chapter episodes (`knowledge_document_episodes`), while the
Graphiti 1.0 FastAPI sidecar maintains per-game temporal knowledge graphs in
FalkorDB (`falkordb/falkordb-server:v4.24.1`).

```text
HTTP / SSE
  -> Account | Catalog | Community | Promotion | Order | Flash Sale | Assistant
       -> internal/storage -> PostgreSQL 17 (`xiaolanhe` DB: relational + pgvector + knowledge truth)
       -> Redis 7.4 (L1 working state, L2 profile cache, Steam price cache, optional flash-sale admission)
  -> Knowledge -> Graphiti Go repository (`internal/knowledge/repository/graphiti`)
       -> PostgreSQL 17 (`knowledge_documents` & `knowledge_document_episodes` truth store)
       -> Graphiti 1.0 FastAPI sidecar (:9622) -> FalkorDB v4.24.1 (per-game temporal graphs)
```

PostgreSQL (`xiaolanhe` DB) owns accounts, sessions, conversations and summaries,
feedback, profiles, catalog, community (including `pgvector` embeddings),
promotions, orders, payments, entitlements, durable flash-sale records, and
knowledge truth-store documents/episodes. FalkorDB holds derived temporal graph
entities, edges, and vector indexes isolated per game (`gameCode`) and is
accessed exclusively through the Graphiti sidecar HTTP API.

The optional flash-sale path remains in the same Go deployment and retains its
Redis-backed admission boundary and RocketMQ-backed asynchronous order path:

```text
Flash-sale HTTP -> RocketMQ transactional producer -> Redis Lua admission
  -> RocketMQ at-least-once consumer -> Flash-sale UseCase -> Order UseCase
  -> PostgreSQL final stock/idempotency guard
```

Redis is the fast working-state/cache and flash-sale admission store, not the
durable order source of truth. RocketMQ delivery is at-least-once; idempotent
PostgreSQL constraints and transactions are the final correctness boundary.
Provider types remain inside the repository adapters.

Start with these modules only when their product behavior exists:

- `account`: identity, profile, game preferences
- `catalog`: games, editions, prices, discovery
- `community`: posts, comments, reactions, moderation
- `promotion`: campaigns, coupon stock, eligibility, claims
- `order`: carts, orders, payment state, coupon redemption
- `knowledge`: Graphiti + PostgreSQL truth-store ingestion, hybrid retrieval, temporal graph exploration, evidence and citations
- `assistant`: conversation lifecycle, nodes, Agent runtime and read-only tools
- `aiquota`: admission for public chat, title and search handlers, with bounded in-flight slots and pseudonymous daily counters in PostgreSQL
- `adminops`: PostgreSQL-backed admin operations overview and assistant degradation metrics
- `adminobs`: in-process bounded observability snapshots, AI usage and cache estimates, redacted logs, and local trace waterfall queries
- `admineval`: admin-only evaluation workbench (offline deterministic replay, online badcase pool & promotion, bounded live 3-in-1 diagnostics, optional LLM-as-a-Judge, PostgreSQL persistence and run diffing)

The public HTTP handlers share one `aiquota` service. Internal retrieval and
evaluation calls do not re-enter it. Model adapters record numeric usage in
`internal/platform/metrics` using value types from `internal/platform/aiusage`.
The assistant may attach validated usage totals to a cached reply. Only the
administrator overview exposes aggregate price estimates.

Do not split a module into a service until it needs independent scaling,
isolation, availability, or ownership.

## Clean Architecture Rule

Runtime business flow:

```text
Entry -> Presenter -> UseCase -> Entity -> Repository -> External System
```

This is a responsibility map, not a requirement that every request touch every
layer. Compile-time dependencies point toward business policy. Composition is
owned by `internal/app` or the executable entry point.

- Entry: route registration, authentication context, request cancellation.
- Presenter: protocol validation and request/response mapping.
- UseCase: one application operation and its orchestration.
- Entity: stable business types, invariants and deterministic policies.
- Repository: database, model, search, object-store and remote API mechanics.

Consumer packages own the narrow contracts they need. Do not add forwarding
wrappers or one-implementation interfaces solely to make the directory tree
look architectural. PostgreSQL driver types stay in repository/adapter packages,
and Graphiti/FalkorDB HTTP details do not enter public UseCase or Entity contracts.

## Knowledge Ownership

UnifiedAssistant and the public/admin knowledge APIs access knowledge through
`internal/knowledge/usecase.Service`, wired exclusively to
`internal/knowledge/repository/graphiti.Client` via `internal/knowledge/providerfactory`.

- **Authoritative Truth Store (PostgreSQL `xiaolanhe`)**: `knowledge_documents`
  and `knowledge_document_episodes` record document lifecycle (`PENDING`,
  `PROCESSING`, `PROCESSED`, `FAILED`), deterministic source keys, chapter
  content, and episode UUID mappings.
- **Temporal Graph Engine (Graphiti 1.0 + FalkorDB)**: each game maps to its own
  FalkorDB graph (`gameCode`), enforcing 7 canonical game-domain entity types
  (`GAME`, `CHARACTER`, `SKILL`, `ITEM`, `MECHANIC`, `QUEST`, `PATCH`) plus
  generic `ENTITY` fallback and bitemporal edge timestamps (`validAt` / `invalidAt`).
- **Fail-open Online Search**: `graphiti.Client.Search` combines PostgreSQL
  chapter candidates with Graphiti sidecar graph/rerank retrieval; if the sidecar
  is temporarily unavailable, search falls back to PostgreSQL truth episodes while
  accurately recording sidecar error metrics.
- **Legacy Removal**: LightRAG 1.5.7, Milvus, Rebuild Fence, Apache AGE, and
  legacy migration/alias-merge CLIs have been removed from the repository.
  (Internal cross-module contract identifiers such as `Source="lightrag"` and
  `xiaolanhe_lightrag_*` Prometheus metric names remain intact pending a dedicated
  symbol-renaming pass.)

## Assistant Runtime

```text
Chat Entry
  -> Chat Presenter
  -> Chat UseCase -> context(summary + latest 10 + typed profile)
  -> UnifiedAssistant (5-tier adaptive state-graph)
       -> T0_DIRECT: direct response/clarification (0 retrieval calls)
       -> T1_CATALOG_FACT: authoritative catalog lookup & fuzzy disambiguation (short-circuits knowledge search)
       -> T2_RESEARCH: parallel multi-source retrieval (catalog/knowledge/forum/web) + up to 1-step CorrectiveReplanNode on missing facets
       -> T3_PLANNING: parallel retrieval + deterministic Go ConstraintEngine (hard budget/ownership/platform filter)
       -> T4_DEEP_SEARCH (explicit deepSearch=true): bounded multi-round research loop (decompose -> search -> full-page read & >7,000-rune targeted extraction -> facet evaluation) streaming live SSE progress events
  -> Answer Node (temperature 0.35) with streaming [ev_id] -> [1]..[K] citation renumbering & SSE citations emission
  -> persist clean answer + structured metadata (deepSearch/citations/progress) -> coalescing async memory queue (25s job / 45s lease + gapless PostgreSQL compaction + opt-in L3 preference extraction)
```

Definitions:

- `TriageNode`, `CorrectiveReplanNode`, `DeepSearchNodes` (decompose/follow-up/page extraction), `SummaryNode`, and `PreferenceExtractorNode` run against the structured model instance (`XLH_AI_STRUCTURED_TEMPERATURE=0.0`, optional `XLH_AI_FAST_MODEL`), whereas `AnswerNode` runs at `XLH_AI_TEMPERATURE=0.35`.
- `ParallelRetriever` executes multi-source lookups concurrently (`catalog`, knowledge search with `XLH_GRAPHITI_QUERY_TIMEOUT`, `forum`, optional `web` via `FallbackSearch`: Tavily primary -> self-hosted `SearXNG` fallback) with explicit `partial` degradation instead of 504 failures.
- `DeepSearchExecutor` (`T4_DEEP_SEARCH`) enforces its own bounded budget (`75s`, `<= 3` rounds, `<= 3` per-round fetches, `<= 6` total pages, `<= 12` model calls reserving 1 slot for synthesis, `<= 20` tool calls), fetches only search-result allowlisted public URLs with SSRF protection and bounded page extraction.
- The ReAct tool set includes `web_search`, `web_fetch`, `catalog_lookup` and `kb_search`.
- `CorrectiveReplanNode` is bounded to at most 1 corrective pass when required facets remain uncovered, strictly excluding failed sources.
- `EvaluateCatalogCandidates` (`ConstraintEngine`) deterministically enforces hard budget, ownership, and platform constraints in Go before synthesis.
- `AnswerNode` is one bounded generation/streaming call. `CitationRenumberer` transforms verified `[ev_id]` markers on the fly into sequential `[1]..[K]` markers, strips unissued `[ev_99]` hallucinations, emits structured `Citation` metadata over SSE `event: citations` / REST JSON, and persists it in `conversation_message.metadata`.
- Redis (`XLH_REDIS_URL`) is mandatory and backs L1 working state, L2 profile cache, Steam multi-region price cache, and async compaction leases alongside PostgreSQL durable storage. L3 cross-session auto-memory (`autoMemoryEnabled`) defaults to `false`, freezes existing `inferredPreferences` when disabled, and provides explicit `DELETE /api/me/assistant-profile/inferred`.
- Skills, memory, evidence storage, and citation formatting are deterministic capabilities, not Agents.

All runtime exchanges carry schema version, `run_id`, and Skill identity. Evidence IDs are generated server-side inside one run. Eino and Redis types remain private to adapter/repository packages.

## Agent Safety And Lifecycle

- Tools are read-only in the current scope.
- Tool identity, `userID`, and `autoMemoryEnabled` come from trusted server state, never model arguments.
- Each run has a total deadline, maximum iterations, maximum tool calls and per-provider limits.
- Cancellation propagates from HTTP/SSE to the Assistant and every tool.
- Conversation history and profiles are persisted in PostgreSQL with Redis acceleration; background compaction and opt-in L3 extraction run asynchronously with graceful shutdown draining.
- `X-Request-ID` is echoed in HTTP responses and propagated into server logs alongside `run_id` (internal `run_id` is never exposed to end users). Structured events and low-cardinality Prometheus metrics (including streaming TTFT, fallback reasons, and L3 extraction outcomes) never record prompts, messages, answers, profile fields, evidence content, or secrets.

The process-local metrics registry exports Prometheus text only on `GET /metrics`
when a separate operator token is configured. Labels use fixed allowlists and never
contain run/session/user/source identifiers or content. The Eino boundary records
provider token counts only when the provider returns usage metadata; missing usage is
reported as unavailable rather than estimated. Application metrics cover HTTP routes
(normalized and capped at `<= 128` distinct labels), Agent/model latency and tokens,
PostgreSQL `pgxpool` stats and applied migrations, Go runtime memory/goroutines,
Tavily/SearXNG search & fetch outcomes, Graphiti knowledge engine health/query/graph/document-status
behavior, summaries, and optional flash-sale metrics.

In-process observability (`internal/platform/telemetry`, `internal/adminobs`) runs
with zero extra containers and a `<= 4 MiB` global estimated memory cap: an outermost
recursive `slog` redaction handler sanitizes secrets/PII uniformly across stderr, a
bounded 300-entry `LogRingBuffer`, and optional OTLP logs; a bounded 100-trace
`TraceRingBuffer` records local HTTP/Agent spans even when `XLH_OTEL_ENABLED=false`
so `/admin/observability` (`/api/admin/observability/*`, admin-only, `Cache-Control: no-store`)
can inspect health, redacted logs, and span waterfalls in real time without writing
logs or traces to PostgreSQL. When `XLH_OTEL_ENABLED=true`, bounded OTLP/HTTP export
(e.g. to `deploy/docker-compose.observability.yml` running `grafana/otel-lgtm`) runs
alongside the local ring buffers.

The Assistant remains read-only and cannot call Promotion or Order mutation
UseCases. Coupon claims, orders, sandbox payments, reservations and community
mutations remain explicit user actions through ordinary authenticated HTTP flows.

## Deployment And Storage Decoupling

The HTTP server, ordinary business modules, optional flash-sale consumer and
workers, and Assistant Agents run in the same Go process. PostgreSQL 17
(`pgvector/pgvector:pg17`), Redis 7.4, FalkorDB v4.24.1, Graphiti 1.0 FastAPI
sidecar, and SearXNG run as separate containers.

All runtime commands (`cmd/xiaolanhe`, `cmd/seed`, `cmd/eval-live`,
`cmd/ingest-steam`, `cmd/ingest-knowledge-wiki`) wire relational persistence
exclusively through `internal/storage`, which composes `internal/adapter/postgres`
and each module's `repository/postgres` implementation behind Clean Architecture
`usecase.Store` interfaces. Legacy MySQL, LightRAG, Milvus, and Apache AGE
adapters/tools have been removed; `.hooks/check-architecture.sh` enforces that
domain/usecase/presenter/entry packages never import database or framework
drivers, that commands do not import concrete PostgreSQL packages directly, and
that removed legacy packages never return.

Active SQL migrations live under `migrations/postgres/` and are embedded into
the Go binary. `deploy/docker-compose.ecs-2g.yml` packages the 6-container stack
(`postgres`, `redis`, `falkordb`, `graphiti`, `searxng`, `xiaolanhe`) tuned for
a 2 vCPU / 2 GiB single-node server.
