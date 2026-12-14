# Delivery Report: Agent Hardening, Multi-Region Pricing, Prompt Engineering & Dead-Code Cleanup

## 1. Delivered Capabilities

1. **Multi-Region Live Game Pricing (`internal/adapter/steamprice` + `UnifiedAssistant` + `ReActDeepSearchAgent`)**:
   - Implemented `steamprice.Client` using Steam Public Storefront `storesearch` + concurrent multi-region `appdetails` across default regions (`CN` 国区、`HK` 港区、`TW` 台区、`US` 美区、`JP` 日区) plus dynamically detected user-mentioned regions (`DE` 欧区、`GB` 英区、`KR` 韩区、`BR` 巴区、`UA` 乌区、`RU` 俄区、`AU` 澳区、`CA` 加区、`TR` 土区、`AR` 阿区), backed by Redis read-through cache (`6h` AppID cache / `30m` regional price cache) and OTel span `assistant.steam_price.lookup`.
   - Wired into `UnifiedAssistant` (`T1_CATALOG_FACT` with local catalog + Steam multi-region live quote + automatic `web_search` fallback for non-Steam exclusives such as Switch/PS5 titles) and `ReActDeepSearchAgent` (`catalog_lookup` tool, also fixing a tool-binding defect where `planningToolInfos` previously filtered out ReAct tool schemas).
2. **Simplified Session `WorkingState` (Claude Code / Codex Single-Source-of-Truth Pattern)**:
   - Removed stale-prone `ActiveGameSlug` and `ActiveGameName` from `entity.WorkingState`, `triage_node.go`, `unified.go`, and `eval/replay.go`, relying strictly on Rolling Summary + Recent Sliding Window + Current Message for coreference resolution.
   - Enforced `PendingDisambiguation` as a strict 1-turn state that auto-clears in Redis whenever a subsequent turn does not set a new disambiguation prompt.
3. **Structured Agentic Prompt Upgrade (All Active Prompts)**:
   - Refactored `triageInstruction`, `prompts/main-agent-direct.md`, `prompts/synthesis.md`, `evidenceSafetyInstruction` / `noEvidenceSafetyInstruction`, `correctiveReplanInstruction` (fixing `"evergreen"` -> `"stable" | "recent"`), `deepSearchReActSystemPrompt`, `deepSearchDecomposeSystemPrompt` / `deepSearchFollowUpSystemPrompt` / `pageExtractSystemPrompt`, `summaryInstruction`, `preferenceExtractInstruction`, and `ArkSearch` prompt (`max_keyword: 3` + corner-quote `「」` JSON safety).
4. **Streaming Citation Parser & L2/L3 Memory Hardening**:
   - Upgraded `CitationRenumberer` (`internal/usecase/citations.go`) to parse natural 1-based `[1]`, multi-citations `[1, 2]` / `[1、2]`, and legacy `[ev_X]`, protect inline/fenced code spans and Markdown links `[1](https://example.com)` + 4-digit years `[2026]`, strip out-of-range markers (`[99]`), and strip both `[外网资讯，非站内售价]` and `[外网权威正文，非站内售价]` from user-facing snippets.
   - Upgraded L2 `SummaryNode` + `MemoryService.Refresh` to 3-section compact Markdown with newline-boundary safe truncation (`truncateSummarySafely`).
   - Upgraded L3 `PreferenceExtractor` to Mem0-style `entity.PreferenceDelta` (`add/remove` operations) with bidirectional mutual exclusion between `FavoriteGenres` and `DislikedTags`.
5. **Budget Accounting & Dead-Code Cleanup**:
   - Fixed `ParallelRetriever.Execute` to charge `budget.TakeTool` only on external `entity.SourceWeb` requests; raised default `XLH_ASSISTANT_MAX_MODEL_CALLS` from `4` to `6`.
   - Removed unused pre-`UnifiedAssistant` legacy implementations (`advanced.go`, `game_copilot.go`, `planning_agent.go`, `assistant/agent/eino/nodes.go`, `research_agent.go`, `AssistantFlow`, `prompts/main-agent-planning.md`, `prompts/search-agent-decomposition.md`, and dead config prompt fields).

## 2. Verification Evidence

- `gofmt -w cmd internal` & `go vet ./...`: **PASS**
- `make architecture` & `make hooks`: **PASS**
- `make eval` (110/110 replay cases): **PASS**
- `make web-test` (8 files, 97/97 frontend tests): **PASS**
- `go test -race -count=1 ./...`: **PASS**
- `go build -o xiaolanhe ./cmd/xiaolanhe` & `/healthz` smoke check: **PASS**
