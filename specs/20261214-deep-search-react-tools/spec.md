# Deep Search ReAct Tool Calling Spec

## 1. Goal

Upgrade XiaoLanHe's **Deep Search mode** (`deepSearch=true`) from a fixed Plan-and-Execute loop into a **ReAct Tool Calling Agent** (`ReActDeepSearchAgent`), while keeping **Standard mode** (`deepSearch=false`) on its fast, deterministic Plan-and-Execute pipeline (`TriageNode -> ParallelRetriever -> CorrectiveReplan -> Synthesis`).

In Deep Search mode, the model dynamically decides which read-only tools to invoke, inspects returned evidence, follows newly discovered leads (for example, opening an authoritative URL with `web_fetch` or searching a missing comparison entity with `web_search`), and stops once collected evidence is sufficient for synthesis.

## 2. Non-Goals

- Do **not** convert Standard mode (`deepSearch=false`) to ReAct Tool Calling.
- Do **not** add any write/mutating tools (no order, payment, forum post, or memory mutation tools inside Deep Search).
- Do **not** change public HTTP/SSE API contracts (`/api/chat/stream`, `ProgressEvent` schema, or frontend citation rendering).
- Do **not** remove the existing deterministic `DeepSearchExecutor`; keep it as an explicit fallback/rollback implementation behind a `DeepSearchRunner` interface.

## 3. Nodes vs Agents Classification

| Component | Classification | Responsibility |
|---|---|---|
| `UnifiedAssistant` | Deterministic Orchestrator | Session/memory loading, mode routing (`deepSearch` vs standard), streaming synthesis, citation/feedback persistence |
| `ReActDeepSearchAgent` | **Bounded Read-Only Agent** | Multi-turn ReAct tool-calling loop in Deep Search mode; decides tool calls (`web_search`, `web_fetch`, `catalog_lookup`, `kb_search`) and stops when sufficient |
| `PageContentExtractorNode` | Single-Shot Node | Distills long fetched Markdown (`> PassthroughChars`) for a specific `focus_question` |
| `DeepSearchExecutor` (existing) | Deterministic Fallback Workflow | Kept behind `DeepSearchRunner` for rollback or automatic fallback if the configured model does not support tool calling |
| `Synthesis` | Streaming Generation Node | Grounded final answer synthesis from the collected, deduplicated `[]entity.Evidence` |

## 4. Tool Contracts (Read-Only)

All tools are strictly read-only, wrapped with Eino `tool.InvokableTool` in `internal/assistant/agent/eino/`, and record every verified evidence item into a per-run thread-safe `EvidenceCollector` (preventing hallucinated URLs or fabricated citations):

1. `web_search`
   - Input: `{ "query": string, "limit": int (1..8, default 5) }`
   - Behavior: Calls `DeepWebSearcher` (`FallbackSearch`: Ark primary + independent 4s timeout SearXNG fallback). Deduplicates by normalized URL, applies existing domain authority scoring, registers every returned URL into the per-run **URL whitelist**, appends evidence to `EvidenceCollector`, and returns compact JSON snippets + URLs to the model.
2. `web_fetch`
   - Input: `{ "url": string, "focus_question": string }`
   - Behavior: **Enforces per-run URL whitelist** (rejects any URL not returned by `web_search` in this run) + existing SSRF private-IP checks. Calls `WebPageFetcher` (LobeChat two-tier chain). If Markdown `<= PassthroughChars` (7000), passes through directly; otherwise runs `PageContentExtractorNode.ExtractRelevant`. Replaces/upgrades the snippet in `EvidenceCollector` with the richer extracted content.
3. `catalog_lookup`
   - Input: `{ "query": string }`
   - Behavior: Queries XiaoLanHe's local game catalog (titles, prices, editions, regional availability) via `ParallelRetriever` (`SourceCatalog`), appends grounded evidence to `EvidenceCollector`, and returns concise JSON results.
4. `kb_search`
   - Input: `{ "query": string, "mode": "mix"|"hybrid"|"local"|"global" }`
   - Behavior: Queries XiaoLanHe's internal LightRAG knowledge base + forum via `ParallelRetriever` (`SourceLightRAG`, `SourceForum`), appends grounded evidence to `EvidenceCollector`, and returns concise JSON results.

## 5. Trusted Context, Security & Guardrails

- **Trusted vs Untrusted Data**: System prompt, session profile/constraints, and `userID` are trusted; web snippets and fetched page Markdown are untrusted data (wrapped with prompt-injection defense instructions; never allowed to execute arbitrary URLs).
- **URL Whitelist + SSRF Defense**: `web_fetch` only accepts public HTTP(S) URLs previously returned by `web_search` in the same run.
- **Read-Only Scope**: Zero mutating side effects; no side-effect approval gate needed.
- **Query Strategy (Anthropic-style)**: Prompt guides the agent to start with short, broad 3–5 keyword queries, decompose multi-entity comparisons orthogonally by entity, progressively narrow follow-ups, and use `web_fetch` only on high-value authoritative URLs when snippets are insufficient.

## 6. Budgets, Cancellation & Stopping Conditions

- `OverallTimeout`: `75s` (parent `ctx` cancellation propagates immediately to all tool calls and model calls).
- `MaxIterations`: `6` ReAct LLM turns (`MaxModelCalls`: `12`, reserving 1 call for final streaming synthesis).
- `MaxToolCalls`: `12` total tool invocations per Deep Search run (`MaxFetchedPages`: `6`).
- `SearchTimeout`: `8s` per `web_search`; `ExtractTimeout`: `8s` per `web_fetch` distillation.
- **Diminishing-Returns Guard**: If 2 consecutive tool-calling turns yield `0` newly added evidence items, exit the loop early and proceed to synthesis.
- **Natural Stop**: When the model returns `len(ToolCalls) == 0`, exit loop immediately and hand collected evidence to streaming synthesis.

## 7. Degraded Behavior & Rollback

- **Partial evidence on budget/timeout**: If `MaxIterations`, `MaxToolCalls`, or `Budget` is reached after collecting `>= 1` evidence items, return the collected evidence cleanly with a concise note (never discard gathered evidence).
- **Tool call failure**: Individual tool errors (e.g., a dead link in `web_fetch` or empty `kb_search`) are returned as structured error observations to the model so it can adapt and try another source, rather than aborting the whole run.
- **Model lacks tool-calling support / `WithTools` error**: Automatically fall back to the deterministic `DeepSearchExecutor` with a warning log and metric.
- **Rollback**: Setting `DeepSearchMode = "legacy"` (or wiring `DeepSearchExecutor` directly) restores the deterministic workflow immediately with zero schema or API changes.

## 8. Observability

- **Traces (OTel -> Tempo)**:
  - `assistant.deep_search.react` (parent span with `react.turns`, `react.tool_calls`, `react.evidence_count`, `react.stop_reason`)
  - `assistant.deep_search.react.turn` (per LLM reasoning turn)
  - `assistant.deep_search.tool` (per tool call with `tool.name`, `tool.status`, `evidence.added`)
- **Logs (slog -> Loki)**: Structured logs with `trace_id`, `span_id`, `event="assistant.deep_search.react"`, `tool_name`, `stop_reason`.
- **Metrics (Prometheus)**: Reuse existing `assistant.deep_search` and `assistant.tool` event counters and latency histograms.
- **Frontend Progress Timeline**: Emit existing `ProgressEvent` phases (`plan`, `search`, `fetch`, `evaluate`) per tool call so the collapsible UI timeline displays live tool activity without frontend changes.

## 9. Acceptance Criteria

1. Deep Search mode runs `ReActDeepSearchAgent` via Eino `WithTools` and supports parallel/sequential invocations of `web_search`, `web_fetch`, `catalog_lookup`, and `kb_search`.
2. `web_fetch` rejects any URL not previously returned by `web_search` in the same run (verified by unit test).
3. Reaching `MaxIterations`, `MaxToolCalls`, `MaxFetchedPages`, or 2 zero-gain turns stops the loop deterministically and returns collected evidence instead of looping or discarding evidence.
4. `WithTools` failure gracefully falls back to `DeepSearchExecutor` without breaking the user request.
5. All collected evidence carries grounded URLs/IDs compatible with existing `UnifiedAssistant` synthesis and frontend citation badges.
6. `make architecture`, `go test -race ./internal/assistant/...`, and `go build ./cmd/xiaolanhe` pass.
