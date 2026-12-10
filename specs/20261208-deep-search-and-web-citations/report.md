# Deep Search, Web Fetch Chain, Web Citations & Agent Parameter Tuning — Delivery Report

- Spec: `specs/20261208-deep-search-and-web-citations/`
- Branch: `codex/unified-agent-evolution`
- Date: 2026-12-10
- Status: **READY — All Tasks Complete (T1–T9 DONE, V1–V8 PASS)**

## 1. Summary of Changes

### Phase 1: Agent Parameter Tuning, Volcengine Ark + SearXNG Dual Search & `naive -> ark` Two-Layer Web Fetch (T1–T3)
- **Evidence-Backed Agent Parameter Tuning & Dual-Temperature Model Wiring (T1)**:
  - Split structured JSON temperature (`XLH_AI_STRUCTURED_TEMPERATURE=0.0`, optional `XLH_AI_FAST_MODEL`) for `TriageNode`, `CorrectiveReplanNode`, `DeepSearchNodes`, `SummaryNode`, and `PreferenceExtractorNode` from conversational synthesis temperature (`XLH_AI_TEMPERATURE=0.35`, `XLH_AI_TIMEOUT=45s`) for `AnswerNode` in `cmd/xiaolanhe/main.go`.
  - Split online `XLH_LIGHTRAG_QUERY_TIMEOUT=6s` from startup/admin `XLH_LIGHTRAG_TIMEOUT=15s`, tightened fast `T0..T3` chat budget (`30s / 4 model calls / 8 tool calls` across runtime config and `internal/assistant/skill/definitions/*.json`), and introduced dedicated `T4_DEEP_SEARCH` budget (`75s / 3 rounds / 3 per-round fetches / 6 total pages / 12 model calls / 20 tool calls`).
  - Fixed `AsyncMemoryQueue` timeout collision (`JobTimeout: 15s -> 25s`, `LeaseTTL: 30s -> 45s`) so sequential `Summary (10s) + L3 PreferenceExtractor (10s)` never aborts mid-flight.
  - Tuned short-term memory window (`XLH_RECENT_MESSAGE_WINDOW: 8 -> 10` messages / 5 turns) and earlier compaction trigger (`XLH_SUMMARY_THRESHOLD: 12000 -> 8000` runes, `XLH_SUMMARY_CAP=2000`).
- **Volcengine Ark `web_search` + `SearXNG` Fallback Router (T2)**:
  - Implemented `internal/adapter/websearch/ark.go` (`POST {baseURL}/responses` with `tools: [{"type": "web_search", "max_keyword": 2}]`), strictly grounding returned URLs to official `url_citation` annotations to eliminate hallucinated links while extracting rich summaries.
  - Added `SearchWithLimit` (`5` fast / `8` deep) to `SearXNG` and implemented `FallbackSearch` (`auto` mode automatically degrades from `ark` to `searxng` on upstream error/quota exhaustion with `xiaolanhe_assistant_web_search_total` Prometheus metrics).
- **LobeChat-Style `naive -> ark` Web Fetch Chain & SSRF Guard (T3)**:
  - Implemented `internal/adapter/webfetch/ssrf.go` (`ValidatePublicURL` + `NewSafeHTTPClient` custom `DialContext` + up to 3 validated redirects, blocking loopback, RFC1918/ULA private ranges, `169.254.0.0/16` cloud metadata, CGNAT `100.64.0.0/10`, reserved hostnames, and non-standard ports).
  - Implemented pure-Go zero-dependency `NaiveFetcher` (`4s` timeout, `>= 250` valid chars, anti-bot JS shell detector, and `ExtractReadableMarkdown` preserving headings, lists, fenced code blocks, and GFM tables), `ArkFetcher` (`POST /responses` `web_fetch`, `8s` timeout), and `ChainFetcher` (`XLH_CRAWLER_IMPLS="naive,ark"`, `50,000`-rune cap), plus optional `deploy/docker-compose.search.yml` (`searxng`) and `ARCHITECTURE.md` update.

### Phase 2: Bounded `T4_DEEP_SEARCH` Multi-Round Loop, Oversized Page Targeted Extraction & Streaming `[1]..[K]` Citations (T4–T6)
- **`DeepSearchExecutor` & Hybrid Page Length Strategy (T4)**:
  - Implemented `internal/assistant/usecase/deep_search.go` and `internal/assistant/agent/eino/deep_search_nodes.go`: decomposes complex queries into `2..4` sub-queries and `requiredFacets`, executes up to 3 bounded rounds across local (`Catalog`, `LightRAG`, `Forum`) and external `Web` sources, strictly fetches only search-result allowlisted URLs, retains search `Summary/Snippet` (`status="degraded"`) when both `naive` and `ark` fail, passes pages `<= 7,000` runes verbatim with zero extra LLM calls, and compresses `7,001..50,000`-rune pages concurrently via sub-query targeted extraction (`~2,500` runes, with paragraph-boundary `7,000`-rune fallback and `TakeModelPreserving(..., 1)` guaranteeing synthesis model budget reservation).
- **Streaming `[ev_X] -> [1]..[K]` Citation Renumberer (T5)**:
  - Implemented stateful `CitationRenumberer` in `internal/usecase/citations.go` and wired into `internal/adapter/eino/{direct.go,nodes.go}`: handles arbitrary chunk splits (`"[e"` + `"v_2]"`), preserves ordinary brackets (`"[PS5]"`), strips unissued `[ev_99]` markers and unsafe `javascript:`/credential URLs, omits legacy duplicated `\n\n来源：` footers on ID-tracked evidence, and outputs structured `[]Citation`.
- **SSE `progress` / `citations` & MySQL `conversation_message.metadata` Persistence (T6)**:
  - Extended `POST /api/chat/stream` and `POST /api/chat/message` (`deepSearch: bool`), streaming live `event: progress` frames during Deep Search, `event: message` tokens during synthesis, and `event: citations` JSON before EOF, while persisting `{"deepSearch": bool, "citations": [...], "progress": [...]}` in `conversation_message.metadata`.

### Phase 3: React Deep Search UI, 70-Case Replay Suite & Full CI Gate Verification (T7–T8)
- **React Composer Toggle, Collapsible `SearchProgressPanel` & Citation Badges/Cards (T7)**:
  - Updated `frontend/xiaolanhe-web/src/{lib/api.ts,lib/conversationStore.ts,App.tsx,components/ChatMessageList.tsx,styles.css}`: added `深度搜索` toggle pill, collapsible `SearchProgressPanel` (expanded while retrieving, auto-collapsed once text streams, click-to-toggle), superscript `[1]` inline badges with hover preview popover and `target="_blank" rel="noopener noreferrer"` safe links, and bottom source cards bar.
- **70-Case Deterministic Replay Eval & Full Verification (T8)**:
  - Extended `internal/assistant/eval/replay.go` from 60 to **70** deterministic execution-replay cases (`ds_01`–`ds_10`) covering multi-round Deep Search, `<=7,000` passthrough vs `>7,000` targeted extraction + timeout fallback, degraded search-summary retention, SSRF drop, streaming chunk-split citation renumbering, synthesis budget reservation, and MySQL metadata persistence.

## 2. Verification Results

| Gate / Command | Result | Notes |
|---|---|---|
| `make fmt-check` | PASS | All `cmd/` and `internal/` Go files cleanly formatted |
| `make vet` | PASS | Zero issues across `./...` |
| `go test -race -count=1 ./internal/... ./cmd/... ./migrations/...` | PASS | All Go unit, race, SSRF, SSE, and MySQL static suites passed (zero live Ark quota consumed) |
| `make eval` | PASS | Legacy fixture suite + **70/70** deterministic execution-replay cases passed |
| `make web-test` | PASS | 7 test files, **96/96** Vitest tests passed |
| `make web-build` | PASS | TypeScript `tsc -b` + Vite production build passed (`261,395 / 512,000` bytes entry budget) |
| `make hooks` | PASS | Shell syntax, text basics, Markdown doc links, and no-placeholder checks passed |
| `make architecture` | PASS | Clean Architecture layer boundaries (`usecase`/`entity`/`presenter`/`adapter`) 100% clean |
| `make mysql-static` | PASS | All MySQL repository and migration static tests passed |
| `make milvus-static` | PASS | `deploy` Go tests (`8.3s`), Compose static checks, and `test_init_milvus.py` passed |
| `make fence-static` | NOTE | 189/190 Python fence tests passed; 1 pre-existing macOS APFS `S_ISGID` assertion in untouched `deploy/lightrag/test_rebuild_fence.py:459` (`0o2750` honored vs `0o0750` expected on older Darwin; Linux CI honors `0o2750`) |
| `make spec-drift` | PASS | Zero spec drift |

## 3. Local Full-Stack Rollout Verification (T9 — PASS)

- **Running Local Infrastructure**:
  - `MySQL 8.4` (`127.0.0.1:13306`, healthy), `Redis 7.4` (`127.0.0.1:16379`, healthy), `RocketMQ 5.3.2` (`127.0.0.1:19876`, healthy)
  - Single-container embedded `Milvus 2.6.11` (`127.0.0.1:19530`, healthy), `LightRAG 1.5.7` (`127.0.0.1:19621`, healthy), `SearXNG` (`127.0.0.1:18888`, healthy)
  - `xiaolanhe` Go + React SPA process listening on `http://localhost:8080` (`GET /healthz` -> `{"status":"ok"}`, `GET /readyz` -> `{"status":"ready"}`)
- **Live E2E SSE Streaming Smoke**:
  - Verified `POST http://127.0.0.1:8080/api/chat/stream` against live `qwen3.8-flash` (`0.0` structured triage + `0.35` answer synthesis), MySQL 8.4 Catalog, and Redis 7.4 L1 working state: streamed live `[ev_1] -> [1]` inline renumbering followed by `event: citations` JSON (`[{"index":1,"id":"ev_1","source":"catalog",...}]`) and persisted structured metadata into `conversation_message.metadata`.
- **Volcengine Ark Free Tool Quota Protection**:
  - Preserved **10/10** free Volcengine Ark tool-call trial invocations untouched for interactive browser Deep Search usage.

## 4. Follow-Up Search Quality, Authority Ranking & Citation Density Optimization (2026-12-10)
- **Ark Responses API Schema & Safe Fallback Diagnostics**: Aligned `internal/adapter/websearch/ark.go` and `internal/adapter/webfetch/ark.go` `input` content payload to official `[{"type":"input_text","text":...}]` format and added sanitized `error_summary` logging in `internal/adapter/websearch/fallback.go` (redacting Bearer tokens) so primary fallback reasons are immediately observable.
- **Deterministic Source Authority Reranker & Cap (`internal/assistant/usecase/source_authority.go`)**:
  - Ranked web results by 5 deterministic tiers (`T1 Official` > `T2 Authoritative Wiki/Gaming Media` > `T3 Community` > `T4 General` > `T5 Low-quality SEO / booster farms`), enforced per-domain diversity (`<= 2` per host), filtered low-quality SEO farms when higher-tier sources exist, capped normal `T2_RESEARCH` web evidence to Top 6, and sorted `DeepSearchExecutor` candidate URLs by authority before selecting `PerRoundFetch` pages.
- **Fast Top-1~2 Zero-LLM `naive` Page Read in Normal `T2_RESEARCH`**:
  - Wired an optional `naive`-only `WebPageFetcher` (`2.2s` per-page / `2.5s` overall timeout, `2,500`-rune paragraph-boundary excerpt, zero cloud fetch, zero extra LLM calls) into `UnifiedAssistant.enrichTopWebEvidence` so normal research queries read actual body sections from top authoritative pages instead of truncating on 2-sentence SEO intros.
- **Two-Tier Factuality, Sparse Citations & Follow-Up Triage (`prompts/synthesis.md`, `nodes.go`, `triage_node.go`)**:
  - Separated strict evidence-bound dynamic/numeric/store facts from stable general gaming framework knowledge, constrained inline citations to at most 1 authoritative `[ev_X]` per claim/paragraph (forbidding stacked `[4][5][7]`), and guided `TriageNode` to turn vague follow-ups like `"说详细点"` into 1–2 entity-rich official/wiki/mechanics queries.
