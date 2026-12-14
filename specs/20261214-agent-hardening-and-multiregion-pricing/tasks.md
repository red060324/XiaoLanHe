# Tasks: Agent Hardening & Multi-Region Pricing

- [x] **T1**: Implement `internal/adapter/steamprice` (multi-region Steam Storefront API + Redis 30m cache) and wire into `UnifiedAssistant` (`T1` + automatic `web_search` fallback for non-Steam titles) and `ReActDeepSearchAgent`.
- [x] **T2**: Remove `ActiveGameSlug`/`ActiveGameName` from `WorkingState` flow (auto-expire `PendingDisambiguation` after 1 turn) and fix `ParallelRetriever` tool budget accounting + default `MaxModelCalls=6`.
- [x] **T3**: Optimize all 10 active prompts following Anthropic/OpenAI structured agentic prompt standards.
- [x] **T4**: Upgrade `CitationRenumberer` (`[1]`, `[1, 2]`, `[ev_X]`, code-block safe, multi-prefix snippet stripping) and L2 Markdown summary + L3 Mem0-style `add/remove` preference conflict resolution.
- [x] **T5**: Remove dead legacy Agent files, unused prompts, and obsolete config fields.
- [x] **T6**: Run full test suites, `make architecture`, `make hooks`, rebuild & restart `./xiaolanhe`, and write `report.md`.
