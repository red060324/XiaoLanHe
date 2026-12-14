# Implementation Plan: Agent Hardening & Multi-Region Pricing

1. **Multi-Region Steam Price Adapter (`internal/adapter/steamprice/`)**:
   - Implement `Client` with optional Redis KV cache interface (`Get`/`Set`), `storesearch` AppID lookup (`6h` TTL), concurrent bounded `appdetails` regional fetches (`30m` TTL across `CN, HK, US, JP, TW` + user-mentioned region codes), and formatted multi-region Markdown summary for `UnifiedAssistant` (`T1`) and `ReActDeepSearchAgent` (`catalog_lookup`).
   - In `UnifiedAssistant.handleCatalogFact`: query local MySQL catalog + Steam multi-region prices; if both miss and `WebEnabled`, run automatic `web_search` fallback.
2. **WorkingState & Budget Simplification (`internal/assistant/entity/`, `internal/assistant/usecase/`)**:
   - Remove `ActiveGameSlug` / `ActiveGameName` reads/writes; clear stale `PendingDisambiguation` on non-confirming turns.
   - Only consume `budget.TakeTool` on `entity.SourceWeb` in `ParallelRetriever`; raise default `MaxModelCalls` to `6` in `internal/config/config.go`.
3. **10 Active Prompts Upgrade**:
   - Refactor `triageInstruction`, `prompts/main-agent-direct.md`, `correctiveReplanInstruction`, `deepSearchReActSystemPrompt`, `pageExtractSystemPrompt`, `prompts/synthesis.md`, `nodes.go` citation instruction, `summaryInstruction`, `preferenceExtractInstruction`, and `ArkSearch` prompt using structured XML/section blocks and positive directives.
4. **Citation Parser & L2/L3 Memory Hardening**:
   - Upgrade `CitationRenumberer` in `internal/usecase/citations.go` (1-based `[1]..[N]`, multi-cite `[1, 2]`, legacy `[ev_X]`, code-span protection, unified prefix stripping) and `ModelNodes.answerMessages` in `internal/adapter/eino/nodes.go`.
   - Upgrade `SummaryNode` / `MemoryService` (compact Markdown + line-safe cap) and `PreferenceExtractorNode` / `PreferenceExtractor` (Mem0-style `add*`/`remove*` + mutual exclusion).
5. **Dead Code Removal**:
   - Remove `prompts/main-agent-planning.md`, `prompts/search-agent-decomposition.md`, `advanced.go`, `game_copilot.go`, `planning_agent.go`, `agent/eino/nodes.go`, `research_agent.go`, and update `config.go` / `main.go` / tests.
