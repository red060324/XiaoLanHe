# Implementation Plan: Deep Search ReAct Tool Calling

## 1. Architecture Boundaries (Clean Architecture)

- `internal/assistant/usecase/deep_search.go`:
  - Define `DeepSearchRunner` interface (`BudgetLimit()` + `Execute(...)`).
  - Keep `*DeepSearchExecutor` implementing `DeepSearchRunner` untouched as the deterministic fallback.
  - Export small reusable helpers (`RankAndDeduplicateEvidence` or domain authority scoring if needed) without importing any Eino SDK packages.
- `internal/assistant/usecase/unified.go`:
  - Change `UnifiedAssistant.deepSearch` field and `WithDeepSearch(...)` parameter from concrete `*DeepSearchExecutor` to `DeepSearchRunner`.
- `internal/assistant/agent/eino/deep_search_react.go`:
  - Implement `ReActDeepSearchAgent` satisfying `assistant.DeepSearchRunner`.
  - Uses `model.ToolCallingChatModel` (`WithTools`) + Eino `tool.InvokableTool` (`toolutils.InferTool`) for the 4 read-only tools:
    - `web_search`
    - `web_fetch`
    - `catalog_lookup`
    - `kb_search`
  - Maintain per-run `reactRunState` (mutex-protected URL whitelist, deduplicated evidence list, fetched-page counter, seen-query set, OTel spans, and `ProgressEvent` emitter).
  - Execute multiple tool calls returned in a single assistant turn concurrently (bounded by remaining `MaxToolCalls` and `ctx`) so comparison queries like `web_search("Apex 核心玩法")` + `web_search("PUBG 核心玩法")` run in parallel!
  - Enforce hard loop limits (`MaxIterations`, `MaxToolCalls`, `MaxFetchedPages`, 2 consecutive zero-gain turns, `budget.TakeModelPreserving(ctx, 1)` so synthesis always retains 1 model call).
  - If `model.WithTools` fails or the first turn fails with 0 evidence and a fallback `DeepSearchRunner` is configured, delegate to the fallback `DeepSearchExecutor`.
- `cmd/xiaolanhe/main.go`:
  - Wire `ReActDeepSearchAgent` wrapping `structuredChatModel` (which implements `model.ToolCallingChatModel`), `deepSearchNodes` (as `PageContentExtractorNode`), `parallelRetriever`, `webSearchAdapter`, `webFetcher`, and `deepSearchExecutor` (as fallback), then pass it to `WithDeepSearch(...)`.

## 2. Step-by-Step Execution Order

1. **Contract (`internal/assistant/usecase/`)**: Add `DeepSearchRunner` interface in `deep_search.go` and update `UnifiedAssistant.deepSearch` in `unified.go` to use `DeepSearchRunner`.
2. **Agent Implementation (`internal/assistant/agent/eino/deep_search_react.go`)**:
   - Define `ReActDeepSearchAgent`, config defaults, system prompt (Anthropic-style short broad first + orthogonal comparison + selective `web_fetch`), 4 `toolutils.InferTool` definitions, concurrent tool execution per turn, URL whitelist enforcement, diminishing-returns guard, OTel spans, and live `ProgressEvent` emission.
3. **Wiring (`cmd/xiaolanhe/main.go`)**:
   - Wire `NewReActDeepSearchAgent(...)` with `deepSearchExecutor` as fallback and pass into `UnifiedAssistant.WithDeepSearch(...)`.
4. **Tests (`internal/assistant/agent/eino/deep_search_react_test.go`)**:
   - Deterministic scripted `ToolCallingChatModel` tests covering all acceptance criteria (parallel tool calls, `web_fetch` whitelist enforcement, budget/iteration caps, diminishing-returns early stop, partial evidence preservation, and `WithTools` fallback).
5. **Verification & Live Smoke**:
   - Run `gofmt`, `go test -race`, `make architecture`, `make hooks`, `go build`, restart local daemon, and test a live Deep Search comparison query.
