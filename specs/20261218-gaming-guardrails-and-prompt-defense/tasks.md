# Tasks

| ID | Class | Status | Task | Acceptance criteria | Evidence |
|---|---|---|---|---|---|
| T1 | PRE_MERGE | DONE | Add deterministic direct-injection pre-flight guard (`internal/assistant/usecase/guardrails.go`) and wire into `UnifiedAssistant.prepare` for both normal and Deep Search modes | AC1 | `guardrails.go`, `unified.go` |
| T2 | PRE_MERGE | DONE | Add `off_topic` intent support in `TriageNode` (`triage_node.go`), `generic_qa.json`, and gaming-only/anti-injection rules in `ReActDeepSearchAgent` (`deep_search_react.go`) | AC2 | `triage_node.go`, `generic_qa.json`, `deep_search_react.go` |
| T3 | PRE_MERGE | DONE | Add XML data-boundary wrapping & closing-tag escaping in `internal/adapter/eino/nodes.go`, and harden `prompts/main-agent-direct.md` & `prompts/synthesis.md` | AC3, AC4 | `nodes.go`, `prompts/main-agent-direct.md`, `prompts/synthesis.md` |
| T4 | PRE_MERGE | DONE | Add unit & red-team tests (`guardrails_test.go`, `unified_test.go`, `triage_node_test.go`, `nodes_test.go`) and run all PRE_MERGE repo gates | AC1, AC2, AC3, AC4 | `go test -race` + `make fmt-check vet architecture hooks spec-drift` PASS |
| T5 | ROLLOUT | TODO | Merge PR to `master`, verify ECS auto-deploy, and run live red-team + normal gaming smoke tests on ECS | AC4 | |

Statuses: `TODO`, `IN_PROGRESS`, `DONE`, or `BLOCKED`. Every incomplete
PRE_MERGE row blocks READY.
