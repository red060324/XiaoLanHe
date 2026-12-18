# Community v2 Upgrade Tasks

- [x] Cut feature branch `feat/community-v2-upgrade` from `master`
- [x] Write Spec Pack (`spec.md`, `plan.md`, `tasks.md`, `test-plan.md`) for user review
- [x] Add `migrations/postgres/002_community_v2_upgrade.sql` (extensions, columns, GIN/HNSW indexes, depth-2 trigger, bookmark & event tables, backfill)
- [x] Update `internal/community/entity/community.go` (counters, flags, two-level comment fields, event types, `RecommendConfig`, `ComputeHotScore`)
- [x] Add `internal/community/repository/redis/store.go` (user vector cache, 24h seen set, 6h view dedup) and `internal/community/repository/embedding/client.go` (async OpenAI-compatible 1024d embedding worker)
- [x] Update `internal/community/repository/postgres/store.go` (hot/featured/bookmark queries, atomic counters + hot_score updates, two-level comments L1+L2 queries, `community_event` logging, pgvector cosine & affinity recall)
- [x] Implement `internal/community/usecase/recommend.go` & update `service.go` (multi-channel recall, min-max normalization, fusion ranking, 24h seen downrank, sliding-window diversity rerank, bookmarks, views, pin/feature, L2 reply resolution)
- [x] Update `internal/community/presenter/http.go`, `internal/community/entry/http.go`, `internal/config/config.go`, and `cmd/xiaolanhe/main.go` wiring
- [x] Update frontend `api.ts`, `CommunityPage.tsx`, `PostComposerPage.tsx`, and `styles.css` (tabs, search, Markdown render + preview, draft autosave, two-level comments, bookmark, view count, admin pin/feature)
- [x] Add backend & frontend unit tests and pass all PRE_MERGE gates (`fmt-check`, `vet`, `architecture`, `hooks`, `spec-drift`, `go test -race`, `make web-test`, `make web-build`)
- [ ] Open PR to `master`, merge on green CI, and verify live auto-deploy on ECS `:8088`
