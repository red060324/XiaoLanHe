# Tasks: Deep Search ReAct Tool Calling

- [x] **T1 (Contract)**: Define `DeepSearchRunner` interface in `internal/assistant/usecase/deep_search.go` and switch `UnifiedAssistant` in `internal/assistant/usecase/unified.go` from `*DeepSearchExecutor` to `DeepSearchRunner`.
- [x] **T2 (ReAct Agent & Tools)**: Implement `ReActDeepSearchAgent` in `internal/assistant/agent/eino/deep_search_react.go` with 4 read-only Eino tools (`web_search`, `web_fetch`, `catalog_lookup`, `kb_search`), per-run URL whitelist, concurrent per-turn tool execution, `EvidenceCollector` deduplication, diminishing-returns guard, OTel spans, and `ProgressEvent` emission.
- [x] **T3 (Wiring)**: Wire `ReActDeepSearchAgent` (with `DeepSearchExecutor` fallback) in `cmd/xiaolanhe/main.go`.
- [x] **T4 (Unit Tests)**: Add `internal/assistant/agent/eino/deep_search_react_test.go` covering happy-path multi-turn ReAct (parallel `web_search` -> `web_fetch` -> stop), URL whitelist rejection, `MaxToolCalls`/`MaxIterations` partial-evidence preservation, zero-gain early exit, and `WithTools` fallback.
- [x] **T5 (Verification & Report)**: Run `go test -race ./internal/assistant/... ./internal/adapter/websearch/...`, `make architecture`, `make hooks`, `go build ./cmd/xiaolanhe`, restart local server, and write `report.md`.
