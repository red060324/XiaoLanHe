# Test Plan

## Scope And Environments
- Local Go unit tests with `-race` (`internal/adapter/webfetch`, `internal/config`, `internal/adapter/eino`, `internal/assistant/...`, `cmd/xiaolanhe`).
- Repository static/architecture/spec gates (`make fmt-check`, `make vet`, `make architecture`, `make hooks`, `make spec-drift`).
- Production Hangzhou ECS live smoke test (`http://121.41.28.41:8088/api/chat/stream`).

## Cases

| ID | Class | Layer | Scenario | Expected result | Command/evidence | Status |
|---|---|---|---|---|---|---|
| V1 | PRE_MERGE | unit | Cache hit on second `ChainFetcher.Fetch` for same URL | Downstream `naive`/`tavily` called once; second call returns cached `PageContent` | `go test -race ./internal/adapter/webfetch/...` | PASS |
| V2 | PRE_MERGE | unit | Concurrent `ChainFetcher.Fetch` for same URL (`singleflight`) | 5 concurrent callers trigger only 1 downstream fetch | `go test -race ./internal/adapter/webfetch/...` | PASS |
| V3 | PRE_MERGE | unit | Redis cache returns error (fail-open) & SSRF-blocked URL | Fail-open falls back to live fetch; SSRF URL rejected before cache lookup | `go test -race ./internal/adapter/webfetch/...` | PASS |
| V4 | PRE_MERGE | unit | Config defaults & validation for `XLH_WEB_FETCH_NAIVE_TIMEOUT` (`2.5s`) and `XLH_WEB_FETCH_CACHE_TTL` (`15m`, `0` allowed) | Valid defaults loaded; negative TTL rejected | `go test -race ./internal/config/...` | PASS |
| V5 | PRE_MERGE | static | Formatting, vet, architecture, hooks, spec-drift, deploy checks | All pass with exit 0 | `make fmt-check && make vet && make architecture && make hooks && make spec-drift && go test ./deploy/...` | PASS |
| V6 | ROLLOUT | smoke | Live Deep Search on ECS with Apex Season 31 weapon patch notes (run twice with different follow-up focus) | First run outputs Chinese game terms (`小帮手`/`和平捍卫者`/`复仇女神` etc.); second run targeting same URL hits Redis cache without re-fetching | ECS live SSE test (`timesaver.gg` & `gamingroute.com` cached in `deploy-redis-1`, `keyspace_hits` 13→14, cached fetch 8.14s vs uncached 13.89s–16.86s, Chinese terms verified) | PASS |

## Agent Cases
- `ExtractRelevant` remains strictly outside the URL cache so different `focus_question` inputs against the same cached URL yield distinct, question-focused extractions without cross-contamination.
- Cancellation of one caller waiting on a `singleflight` fetch does not corrupt the shared fetch for other callers if context propagation is isolated properly (bounded by `NaiveTimeout + TavilyTimeout`).

## Not Applicable
- Frontend Vitest suite: no frontend files modified.

## Exit Criteria
All PRE_MERGE cases pass and every skipped or blocked check has an owner and accepted risk.
