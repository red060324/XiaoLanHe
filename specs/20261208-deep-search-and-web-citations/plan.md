# Implementation Plan — Deep Search, Ark Search + Two-Layer Web Fetch, Parameter Tuning & Web Citations

## 1. Architecture & Layer Boundaries

严格遵循仓库 Clean Architecture 单向依赖边界（`entry -> presenter -> usecase -> entity`，外部 I/O 适配器位于 `internal/adapter/*` 与 `internal/assistant/agent/*`）：

```text
HTTP/SSE Entry (internal/entry/http.go)
  ├─ Request: { sessionId, message, deepSearch }
  ├─ SSE Stream: event: progress -> event: message -> event: citations
  └─ Chat UseCase (internal/usecase/chat.go)
       ├─ Persists citations, progress & deepSearch JSON into conversation_message.metadata
       └─ UnifiedAssistant (internal/assistant/usecase/unified.go)
            ├─ deepSearch=false -> T0..T3 fast adaptive path (30s/4-model/8-tool budget, 6s LightRAG, 5s Web)
            ├─ deepSearch=true  -> DeepSearchExecutor (internal/assistant/usecase/deep_search.go)
            │    ├─ Decompose (2..4 sub-queries + requiredFacets <= 8, temp=0.0)
            │    ├─ Bounded Loop (rounds <= 3, per-round fetch <= 3, max fetched pages <= 6, 75s budget):
            │    │    ├─ ParallelRetriever (Catalog + LightRAG + Forum + Ark/SearXNG Top 8)
            │    │    ├─ Allowlist WebPageFetcher (naive 4s -> ark 8s -> search summary fallback)
            │    │    ├─ Adaptive Page Condenser (<=7000 passthrough; 7001..50000 targeted extraction to ~2500)
            │    │    └─ GapEvaluator (checks facet coverage & emits follow-up queries)
            │    └─ AnswerNode (temp=0.35) + Streaming CitationRenumberer ([ev_X] -> [1]..[K] + []Citation)
            └─ Adapters:
                 ├─ internal/adapter/websearch/{ark.go, searxng.go, fallback.go}
                 └─ internal/adapter/webfetch/{ssrf.go, naive.go, ark.go, chain.go}
```

## 2. Key Technical Designs

### 2.1 Agent Parameter Optimization & Model Split
- **Dual Temperature / Optional Fast Model (`cmd/xiaolanhe/main.go`, `internal/config/config.go`)**:
  - Instantiate `structuredChatModel` (`temperature = 0.0`, model `first(cfg.AIFastModel, cfg.AIModel)`) for `TriageNode`, `CorrectiveReplanNode`, `DeepSearch` planner/evaluator/page-extractor, `Memory` summarizer, and `PreferenceExtractor`.
  - Instantiate `answerChatModel` (`temperature = 0.35`, model `cfg.AIModel`) for `AnswerNode`.
- **Timeout & Memory Fixes**:
  - Split `XLH_LIGHTRAG_QUERY_TIMEOUT` (`6s`) from `XLH_LIGHTRAG_TIMEOUT` (`15s`).
  - Split fast `T0..T3` budget (`30s` / `4` model / `8` tool / `5s` web / `5` results) from `T4_DEEP_SEARCH` budget (`75s` / `12` model / `20` tool / `8s` web / `8` results).
  - Update `AsyncMemoryConfig` defaults to `JobTimeout = 25s` and `LeaseTTL = 45s`; update `RecentWindow = 10` and `SummaryThreshold = 8000`.

### 2.2 Search & Two-Layer Web Fetch (`naive -> ark`)
- **Search (`internal/adapter/websearch/`)**:
  - `SearXNG` and `ArkSearch` both support `SearchWithLimit(ctx, query, limit)` while preserving `Search(ctx, query)` backward compatibility.
  - `FallbackSearch` wraps `ArkSearch` (primary) and `SearXNG` (fallback) in `auto` mode and records low-cardinality provider/outcome metrics.
- **Web Fetch (`internal/adapter/webfetch/`)**:
  - `ssrf.go`: URL allowlist check + DNS/IP validation + redirect re-validation + SSRF-safe `http.Transport` `DialContext` (blocks private/loopback/link-local/CGNAT/metadata IPs at connect time).
  - `naive.go`: Pure Go HTML Readability + Markdown converter (`4s` timeout, `>= 250` runes & non-JS-challenge check).
  - `ark.go`: Volcengine Ark `/responses` `web_fetch` client (`8s` timeout).
  - `chain.go`: Executes configured `XLH_CRAWLER_IMPLS` (`naive,ark`) sequentially; caps raw output at `50,000` runes.
- **Oversized Webpage Condenser (`internal/assistant/usecase/deep_search.go`)**:
  - Pages `<= 7,000` runes enter `EvidenceStore` directly.
  - Pages `7,001..50,000` runes run concurrent `PageContentExtractor` (`structuredChatModel`, bounded timeout) scoped to the active sub-query (`~2,500` runes target), falling back to paragraph-boundary `7,000`-rune truncation if extraction times out or model budget is tight.

### 2.3 Real-Time SSE Progress, Streaming `[ev_X] -> [1]` Renumberer & Persistence
- **Live SSE `progress` Channel**:
  - `Chat.Stream` verifies session ownership and persists the user message synchronously (preserving HTTP 400/403 errors), then launches retrieval/Deep Search while streaming `ProgressEvent`s immediately over SSE (`event: progress`).
- **On-the-Fly Streaming Citation Renumberer (`internal/assistant/entity/citation.go` & `internal/adapter/eino/nodes.go`)**:
  - Stateful rune/token scanner buffers at most 16 bytes only when encountering `[` followed by `e`/`v`/`_` digits:
    - Valid issued `[ev_X]` -> assigned sequential 1-based `[1]..[K]` on first sight (reused on repeat) and emitted immediately in the token stream;
    - Unissued/hallucinated `[ev_99]` -> stripped cleanly;
    - Removes legacy hardcoded `\n\n来源：` suffix from Markdown text and instead returns structured `[]Citation` (`Index`, `ID`, `Source`, `Title`, `URL`, `Domain`, `Snippet`) emitted via `event: citations` and persisted in `conversation_message.metadata`.

### 2.4 Frontend UX (`frontend/xiaolanhe-web`)
- Composer `深度搜索` toggle pill (`aria-pressed`), passing `deepSearch` in `POST /api/chat/stream`.
- `SearchProgressPanel` above assistant bubble (auto-expanded while searching/reading, auto-collapsed into summary pill e.g. `深度搜索 · 检索 2 轮 · 精读 3 篇网页` once answer text arrives, click to expand/collapse).
- Inline `[1]` interactive badge with hover preview card (`domain + title + snippet`) and `target="_blank" rel="noopener noreferrer"` link, plus bottom `来源` cards bar (`🌐 domain`, `🎮 站内商城`, `📘 官方攻略库`, `💬 玩家社区`).

## 3. Delivery Phases

- **Phase 1**: Config & 4 Agent parameter fixes + `Ark/SearXNG` search + `naive -> ark` web fetch & SSRF tests (`T1–T3`).
- **Phase 2**: `T4_DEEP_SEARCH` loop + adaptive page extraction + streaming `[ev_X] -> [1]` renumberer + SSE `progress`/`citations` & MySQL `metadata` persistence (`T4–T6`).
- **Phase 3**: React UI + Vitest tests + `cmd/eval-assistant` Deep Search replay suite + `make ci` & local Docker verification (`T7–T9`).
