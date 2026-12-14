# Test Plan: Deep Search ReAct Tool Calling

## 1. Unit Tests (`internal/assistant/agent/eino/deep_search_react_test.go`)

1. **Multi-turn parallel ReAct happy path**:
   - Turn 1: scripted model emits 2 parallel `web_search` calls (orthogonal comparison entities A and B).
   - Turn 2: scripted model emits 1 `web_fetch` for a URL returned in Turn 1 + 1 `catalog_lookup`.
   - Turn 3: scripted model returns no tool calls (natural stop).
   - Assert: `web_search` ran both queries, `web_fetch` upgraded evidence content, `catalog_lookup` added catalog evidence, `ProgressEvent`s were emitted, and returned `DeepSearchOutcome.Evidence` contains all grounded items with valid IDs/URLs.
2. **URL whitelist security check**:
   - Scripted model attempts `web_fetch` on `https://evil.example/unseen` (never returned by `web_search`).
   - Assert: `WebPageFetcher.FetchPage` is NOT called; tool returns structured rejection observation so model can recover and finish cleanly.
3. **Budget & iteration caps preserve partial evidence**:
   - Scripted model keeps emitting `web_search` forever; `MaxIterations=2` or `MaxToolCalls=2`.
   - Assert: loop terminates cleanly at the cap, returns all evidence collected so far + degradation note, and preserves 1 model call in `budget` for final synthesis.
4. **Diminishing-returns early stop**:
   - Scripted model emits repeated queries returning the same already-seen URLs across 2 consecutive turns.
   - Assert: agent stops early without exhausting `MaxIterations` and returns deduplicated evidence.
5. **Graceful fallback on `WithTools` error**:
   - Model returns an error from `WithTools(...)`.
   - Assert: `ReActDeepSearchAgent` delegates to fallback `DeepSearchRunner` and returns its outcome cleanly.

## 2. Pre-Merge Verification Gates

- `go test -race -count=1 ./internal/assistant/...`
- `go test -race -count=1 ./internal/adapter/websearch/...`
- `make architecture`
- `make hooks`
- `go build -o xiaolanhe ./cmd/xiaolanhe`

## 3. Manual / Live Smoke Verification

- Start local `./xiaolanhe` and run a Deep Search comparison query (`apex和pubg比较`) on `http://localhost:8080`.
- Verify collapsible progress timeline shows tool calls (`web_search` / `web_fetch`), citations render cleanly, and Grafana Tempo (`http://127.0.0.1:3000`) shows `assistant.deep_search.react` and `assistant.deep_search.tool` spans.
