# Agent Hardening, Multi-Region Steam Pricing & Prompt Optimization Spec

## 1. Goal

Address all 7 architectural, prompt, citation, memory, and dead-code issues identified during the full-repository audit:

1. **Multi-Region Live Game Pricing (`Steam Store API + Redis 30m Cache + Web Fallback`)**:
   - Query local MySQL catalog first, then fetch live multi-region prices from Steam's public Storefront API (`storesearch` + `appdetails`) across core regions (**国区 `CN`、港区 `HK`、美区 `US`、日区 `JP`、台区 `TW`** plus any region explicitly named by the user such as `DE/EU`, `GB`, `KR`, `BR`, `UA`), cached in Redis (`6h` for AppID lookup, `30m` per `(appid, cc)` price quote).
   - Automatically fall back to `web_search` when a title is non-Steam (e.g., Switch/PS5 exclusive) or Steam is unreachable.
2. **Single-Source Session Context (Claude Code / Codex Pattern)**:
   - Remove stale-prone `ActiveGameSlug` / `ActiveGameName` from Redis `WorkingState`; rely on Rolling Summary + Recent Sliding Window + Current Message for coreference resolution.
   - Keep `PendingDisambiguation` strictly as a 1-turn confirmation state (cleared automatically on any non-confirming turn).
3. **Structured Prompt Optimization Across All 10 Live Prompts**:
   - Apply Anthropic *Building Effective Agents* & OpenAI *Agentic Prompting* standards (explicit `<role>`, `<rules>`, `<output_contract>`, `<security>` sections, positive directives, untrusted data isolation, consistent enum tokens, and natural 1-based `[1]` citations).
4. **Resilient Inline Citation Parser (`[1]`, `[1, 2]`, `[ev_X]`, Code-Fence Safe) & Snippet Prefix Sanitizer**:
   - Present evidence to Synthesis as `[1]..[N]`; parse `[1]`, `[1, 2]` / `[1、2]`, and legacy `[ev_X]` without touching code blocks; strip all internal prompt prefixes (`[外网资讯，非站内售价]`, `[外网权威正文，非站内售价]`) from citation card snippets.
5. **External-Only Tool Budget Accounting**:
   - Charge `Budget.TakeTool` only for external web calls (`SourceWeb`) and ReAct tool invocations, not internal MySQL/LightRAG reads; raise default `XLH_ASSISTANT_MAX_MODEL_CALLS` from `4` to `6`.
6. **L2 Markdown Summary & L3 Mem0-Style Conflict Resolution**:
   - Switch `SummaryNode` from fragile raw JSON to 3-section compact Markdown (`已确认事实 / 当前有效约束 / 未决追问`) with line-safe truncation.
   - Upgrade `PreferenceExtractor` to delta operations (`add*` / `remove*`) with bidirectional mutual exclusion between `FavoriteGenres` and `DislikedTags`.
7. **Dead Legacy Agent & Prompt Cleanup**:
   - Remove unused pre-UnifiedAssistant files (`prompts/main-agent-planning.md`, `prompts/search-agent-decomposition.md`, `advanced.go`, `game_copilot.go`, `planning_agent.go`, `agent/eino/nodes.go`, `research_agent.go`, and unused `ModelNodes.Route` / `PlanningPrompt` / `ResearchPrompt`).

## 2. Acceptance Criteria

1. Asking `"空洞骑士各区多少钱"` or `"艾尔登法环 Steam 各国价格对比"` returns real-time multi-region prices (`CN / HK / US / JP / TW` + requested region) via cached Steam Store API, or falls back to `web_search` for non-Steam titles.
2. Switching games across `T1` and `T2` turns never leaks a stale `ActiveGameName` from Redis, and `PendingDisambiguation` auto-clears after 1 turn.
3. `[1]`, `[1, 2]`, `[1、2]`, and `[ev_1]` citations renumber cleanly in streaming & non-streaming responses, ignore `` `arr[1]` `` inside code blocks, strip out-of-range `[99]`, and expose zero internal prefixes in snippets.
4. L3 preference extraction removes contradicted tags (e.g., adding `"魂类"` to `DislikedTags` automatically removes `"魂类"` from `FavoriteGenres`).
5. All dead agent/prompt files are removed and `go test -race ./...`, `make architecture`, `make hooks`, `make web-test`, and `go build` pass 100%.
