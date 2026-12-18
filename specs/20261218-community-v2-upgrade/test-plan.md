# Community v2 Upgrade Test Plan

## 1. Backend Unit Tests (`go test -race ./internal/community/... ./migrations/postgres/...`)
- **Entity & Hot Score (`entity/community_test.go`)**:
  - `ComputeHotScore` increases monotonically with engagement weights (`comment > bookmark > helpful > like > view`) and decays with age (`(ageHours + 2)^1.5`).
  - Newer posts with equal engagement outrank older posts.
- **Recommendation Engine (`usecase/recommend_test.go`)**:
  - Multi-channel recall merges semantic + game/topic affinity + hot/featured explore without duplicate post IDs.
  - Cold-start / guest (`viewerID == 0` or `< 3` events) gracefully falls back to hot + featured + diversity rerank.
  - 24h seen posts are downranked by `0.25x` (appear after unseen posts, never dropped to produce an empty feed).
  - Sliding-window diversity rerank ensures no more than 1 post per `game_id` or `author_id` in any 3 consecutive slots when diverse candidates exist.
  - Profile vector aggregation applies 14-day exponential half-life decay and L2 normalization.
- **Two-Level Comments & Moderation (`usecase/service_test.go`, `entry/http_test.go`)**:
  - Replying to an L1 comment sets `root_id = L1.id` and `reply_to_user_id = L1.author_id`.
  - Replying to an L2 comment flattens `root_id = L2.root_id` and sets `reply_to_user_id = L2.author_id` (enforcing max depth 2).
  - Bookmark toggle requires login (`401` if guest) and is idempotent.
  - Pin / Feature endpoint requires Admin (`401` guest, `403` non-admin, `200` admin).
  - `GET /api/community/posts?sort=hot|latest|featured|recommend&q=...` validates `sort` and returns expected DTO fields.
- **Migration Schema Test (`migrations/postgres/schema_test.go`)**:
  - Embedded migrations include `002_community_v2_upgrade.sql` and pass checksum/order validation.

## 2. Frontend Unit Tests (`make web-test`)
- `CommunityPage.test.tsx`:
  - Switching tabs (`推荐 / 最热 / 最新 / 精华`) triggers `listCommunityPosts` with the matching `sort` parameter.
  - Typing in the search bar sends `q` parameter.
  - Rendering L1 comments displays nested L2 replies (`回复 @...`) and allows replying to a specific comment.
  - Bookmark button toggles bookmark state via `setCommunityBookmark`.
- `PostComposerPage.test.tsx`:
  - Toggling「预览」renders Markdown preview.
  - Typing saves draft to `localStorage`, remounting restores it, and publishing clears it.

## 3. Repository & Build Gates
- `make fmt-check`
- `make vet`
- `make architecture`
- `make hooks`
- `make spec-drift`
- `make web-build` (verify entry bundle `index-*.js <= 512,000` bytes).

## 4. Live E2E Verification (Post-Merge on `http://121.41.28.41:8088/`)
1. Verify `002_community_v2_upgrade.sql` auto-applies cleanly on ECS container startup (`/healthz` + `/readyz` OK).
2. Verify `推荐 / 最热 / 最新 / 精华` tabs, search bar, Markdown rendering, two-level comment reply, bookmark toggle, and 0 browser console errors.
