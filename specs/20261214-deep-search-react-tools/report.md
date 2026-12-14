# Delivery Report: Deep Search ReAct Tool Calling

## 1. Summary

Upgraded XiaoLanHe's Deep Search mode (`deepSearch=true`) to a bounded **ReAct Tool Calling Agent** (`ReActDeepSearchAgent`) with 4 read-only Eino tools (`web_search`, `web_fetch`, `catalog_lookup`, `kb_search`), per-run URL whitelist enforcement, concurrent per-turn tool execution, diminishing-returns early exit, OTel spans, and automatic fallback to the deterministic `DeepSearchExecutor`. Standard mode (`deepSearch=false`) remains on its fast Plan-and-Execute pipeline.

## 2. Acceptance Criteria Mapping

| Criterion | Implementation | Evidence |
|---|---|---|
| Deep Search uses ReAct Tool Calling with 4 read-only tools | `internal/assistant/agent/eino/deep_search_react.go`, `cmd/xiaolanhe/main.go` | `TestReActDeepSearchAgent/multi-turn_parallel_web_search_then_web_fetch_upgrades_evidence_and_stops_naturally` |
| `web_fetch` enforces per-run URL whitelist | `reactRunState.isAllowedURL` in `deep_search_react.go` | `TestReActDeepSearchAgent/web_fetch_rejects_URLs_not_returned_by_web_search_whitelist` |
| Hard iteration/tool/diminishing-returns caps preserve evidence | `MaxIterations`, `MaxToolCalls`, `zeroGainTurns >= 2`, `TakeModelPreserving(1)` | `TestReActDeepSearchAgent/diminishing_returns_stops_early_on_two_zero-gain_turns`, `tool_budget_cap_stops_cleanly_and_preserves_collected_evidence` |
| `WithTools` failure falls back to deterministic `DeepSearchExecutor` | `DeepSearchRunner` interface + `a.fallback.Execute(...)` | `TestReActDeepSearchAgent/WithTools_failure_falls_back_to_deterministic_DeepSearchRunner` |
| Clean Architecture & Build gates | `DeepSearchRunner` in `usecase`, Eino tools in `agent/eino` | `make architecture`, `make hooks`, `go test -race ./internal/assistant/...`, `go build -o xiaolanhe ./cmd/xiaolanhe` |

## 3. Rollout & Rollback

- **Rollout**: Active by default in `cmd/xiaolanhe/main.go` whenever `deepSearch=true`.
- **Rollback**: Pass `deepSearchFallback` (`*DeepSearchExecutor`) directly to `unifiedAssistant.WithDeepSearch(...)` in `cmd/xiaolanhe/main.go` with zero schema or API changes.
- **Residual Risk**: Tool calling quality depends on the configured structured chat model's function-calling reliability; automatic fallback to `DeepSearchExecutor` mitigates unsupported or first-turn failing models.
