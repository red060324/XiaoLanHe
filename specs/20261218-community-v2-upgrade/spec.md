# Community v2 Upgrade Spec (Feed Ranking, Search, Two-Level Comments, Markdown & Hybrid Recommendation)

## 1. Background & Goals
XiaoLanHe's Community module currently supports only chronological flat feeds (`created_at DESC`), single-level comments, plain-text posts, and full-table `strpos` search. To bring it up to modern gaming-community standards (comparable to 小黑盒 / TapTap / Apache Answer / Discourse) while staying strictly within our **2C2G Hangzhou ECS** footprint (zero new middleware containers), this upgrade delivers:

1. **Multi-Mode Feed Discovery**:
   - Four feed tabs: **`推荐` (Recommend)**, **`最热` (Hot)**, **`最新` (Latest)**, and **`精华` (Featured)**, with pinned posts (`is_pinned`) anchored at the top.
   - Frontend keyword search bar wired to PostgreSQL `pg_trgm` + `GIN` indexed search (`title`, `content`, `topics`).
2. **Zero-Container Hybrid Recommendation Engine**:
   - Powered by existing **PostgreSQL 17 (`pgvector`) + Redis 7.4 + DashScope `text-embedding-v3` (1024d)**.
   - Standard 4-stage funnel: Multi-Channel Recall (50% semantic vector / 30% game+topic affinity / 20% global hot+featured explore) -> 24h Redis seen downrank (`0.25x`, never empty-screen) -> Normalized Linear Fusion Ranking (`0.45 / 0.30 / 0.15 / 0.10`) -> Sliding-Window Diversity Rerank (max 1 post per game or author in any 3 consecutive slots).
   - Records structured user behavior events in `community_event` (`view`, `like`, `helpful`, `funny`, `comment`, `bookmark`, `create_post`) so future migration to Gorse or an ML ranker is seamless.
3. **Two-Level Nested Comments (楼中楼)**:
   - Level 1 root comments (`root_id IS NULL`) + Level 2 child replies (`root_id = L1.id`, optional `reply_to_comment_id` & `reply_to_user_id` for `@someone`).
   - Enforced at both application and PostgreSQL trigger levels (max depth = 2; no infinite recursion).
4. **Reading & Authoring Experience**:
   - Safe Markdown rendering for post content (headings, bold, lists, quotes, code blocks).
   - Post composer supports **Edit / Preview** mode toggle and automatic `localStorage` draft persistence (restored on reload, cleared on publish).
5. **Engagement & Moderation Completeness**:
   - `view_count` (deduplicated per viewer/IP via Redis 6h TTL), `bookmark` (save/unsave posts + "我的收藏" filter), and Admin `pin` / `feature` toggles.

## 2. Non-Goals
- **No image/file upload** in this phase (explicitly deferred by user).
- **No new middleware containers** (no Elasticsearch, Meilisearch, or standalone Gorse container).
- **No breaking changes** to existing `GET /api/community/posts` default behavior or `assistantagent.NewForumAdapter`.

## 3. Acceptance Criteria
- Switching between `推荐 / 最热 / 最新 / 精华` returns properly ordered posts; pinned posts appear first on `最热 / 最新 / 推荐`.
- Searching keywords in the community search bar filters posts using `pg_trgm` GIN indexes; topic filtering uses JSONB GIN index.
- Creating a Level 2 reply attaches to its Level 1 `root_id`, records `reply_to_user_id`, renders `@displayName` in the thread, and rejects depth-3 nesting.
- Bookmarking a post toggles state idempotently, updates `bookmark_count` & `hot_score`, and logs a `community_event`.
- Viewing a post increments `view_count` once per viewer per 6h window (Redis dedup) and records a `view` event.
- Recommendation engine degrades gracefully (hot + featured + diversity rerank) for guests, cold-start users (`< 3` events), missing embeddings, or Redis outage.
- Composer renders Markdown preview and persists/restores unsaved drafts in `localStorage`.
- All Go tests, repository gates (`fmt-check`, `vet`, `architecture`, `hooks`, `spec-drift`), frontend Vitest tests, and entry bundle budget (`<= 512 KB`) pass.
