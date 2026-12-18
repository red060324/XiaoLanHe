# Tasks

| ID | Class | Status | Task | Acceptance criteria | Evidence |
|---|---|---|---|---|---|
| T1 | PRE_MERGE | DONE | Add `PageCache` interface, Redis cache adapter (`internal/adapter/webfetch/cache.go`), and in-process `singleflight` + cache integration in `ChainFetcher` after SSRF pre-flight | AC1, AC2, AC3 | `internal/adapter/webfetch/cache.go`, `chain.go` |
| T2 | PRE_MERGE | DONE | Update `internal/config/config.go` (`XLH_WEB_FETCH_NAIVE_TIMEOUT=2.5s`, `XLH_WEB_FETCH_CACHE_TTL=15m`) and wire Redis page cache in `cmd/xiaolanhe/main.go` | AC1, AC3 | `internal/config/config.go`, `cmd/xiaolanhe/main.go` |
| T3 | PRE_MERGE | DONE | Add Chinese game-terminology localization rule to `prompts/synthesis.md` | AC4 | `prompts/synthesis.md` |
| T4 | PRE_MERGE | DONE | Add unit tests for cache hit/miss, fail-open Redis error, singleflight coalescing, SSRF-before-cache, and config defaults; run all PRE_MERGE gates | AC1, AC2, AC3 | `go test -race` + `make fmt-check/vet/architecture/hooks/spec-drift` PASS |
| T5 | ROLLOUT | DONE | Merge PR to `master`, verify GitHub Actions ECS deploy, and run live Deep Search E2E check on ECS (verifying Chinese terminology + repeat-query cache hit) | AC4 | PR #8 (`d1b50d7`) deployed; ECS V6 two-pass live smoke passed (`keyspace_hits` 13→14, cached fetch 8.14s vs uncached 13.89s–16.86s, Chinese terms verified) |

Statuses: `TODO`, `IN_PROGRESS`, `DONE`, or `BLOCKED`. Every incomplete
PRE_MERGE row blocks READY.
