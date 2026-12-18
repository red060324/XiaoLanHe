# Community v2 Technical Implementation Plan

## 1. Database Migration (`migrations/postgres/002_community_v2_upgrade.sql`)
`001_initial_schema.sql` is immutable (SHA-256 checked by `internal/adapter/postgres/migrate.go`). All schema changes go into `002_community_v2_upgrade.sql`:

### 1.1 Extensions
```sql
CREATE EXTENSION IF NOT EXISTS pg_trgm;
CREATE EXTENSION IF NOT EXISTS vector;
```

### 1.2 `community_post` Denormalized Counters, Flags, Hot Score & Embedding
```sql
ALTER TABLE community_post
    ADD COLUMN IF NOT EXISTS view_count BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS like_count BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS helpful_count BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS funny_count BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS comment_count BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS bookmark_count BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS is_pinned BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS is_featured BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS hot_score DOUBLE PRECISION NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS embedding vector(1024);
```
- **Backfill** existing rows in the same migration so `like_count`, `helpful_count`, `funny_count`, `comment_count`, and initial `hot_score` are immediately accurate.
- **Indexes**:
  - `idx_community_post_hot`: `(is_pinned DESC, hot_score DESC, created_at DESC, id DESC) WHERE status = 'published'`
  - `idx_community_post_featured`: `(is_pinned DESC, created_at DESC, id DESC) WHERE status = 'published' AND is_featured = TRUE`
  - `idx_community_post_topics_gin`: `USING GIN (topics jsonb_path_ops)`
  - `idx_community_post_title_trgm`: `USING GIN (lower(title) gin_trgm_ops)`
  - `idx_community_post_content_trgm`: `USING GIN (lower(content) gin_trgm_ops)`
  - `idx_community_post_embedding_hnsw`: `USING hnsw (embedding vector_cosine_ops)` (fast cosine ANN search with zero training step).

### 1.3 `community_comment` Two-Level Threading (楼中楼)
```sql
ALTER TABLE community_comment
    ADD COLUMN IF NOT EXISTS root_id BIGINT REFERENCES community_comment(id) ON DELETE CASCADE,
    ADD COLUMN IF NOT EXISTS reply_to_comment_id BIGINT REFERENCES community_comment(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS reply_to_user_id BIGINT REFERENCES user_account(id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS idx_community_comment_root_l1
    ON community_comment(post_id, created_at ASC, id ASC)
    WHERE status = 'published' AND root_id IS NULL;

CREATE INDEX IF NOT EXISTS idx_community_comment_root_l2
    ON community_comment(root_id, created_at ASC, id ASC)
    WHERE status = 'published' AND root_id IS NOT NULL;
```
- **Depth-2 DB Trigger (`trg_community_comment_max_depth`)**:
  - On `BEFORE INSERT`: if `NEW.root_id IS NOT NULL`, verify the parent row exists in the same `post_id` AND its own `root_id IS NULL`. Otherwise raise exception (prevents depth-3 nesting even under concurrent writes).

### 1.4 `community_bookmark` & `community_event`
```sql
CREATE TABLE IF NOT EXISTS community_bookmark (
    id BIGSERIAL PRIMARY KEY,
    post_id BIGINT NOT NULL REFERENCES community_post(id) ON DELETE CASCADE,
    user_id BIGINT NOT NULL REFERENCES user_account(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uk_community_bookmark UNIQUE (post_id, user_id)
);
CREATE INDEX IF NOT EXISTS idx_community_bookmark_user ON community_bookmark(user_id, created_at DESC, id DESC);

CREATE TABLE IF NOT EXISTS community_event (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES user_account(id) ON DELETE CASCADE,
    post_id BIGINT NOT NULL REFERENCES community_post(id) ON DELETE CASCADE,
    event_type VARCHAR(24) NOT NULL,
    weight DOUBLE PRECISION NOT NULL DEFAULT 1.0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT ck_community_event_type CHECK (event_type IN ('view','like','helpful','funny','comment','bookmark','create_post'))
);
CREATE INDEX IF NOT EXISTS idx_community_event_user_recent ON community_event(user_id, created_at DESC, id DESC);
```

---

## 2. Hot Score & Counter Consistency (`internal/community/`)
- **Formula** (computed via shared pure Go function `ComputeHotScore(stats, createdAt, now, cfg)` and SQL helper on write):
  $$\text{HotScore} = \frac{1 + 1.0 \cdot \text{like} + 2.0 \cdot \text{helpful} + 1.5 \cdot \text{funny} + 3.0 \cdot \text{comment} + 2.5 \cdot \text{bookmark} + 0.05 \cdot \text{view}}{(\text{AgeHours} + 2)^{1.5}}$$
- **Write-time atomic updates**:
  - `CreateComment` / `DeleteComment` / `ModerateComment` -> atomically adjust `comment_count` + recompute `hot_score` inside the same PG transaction.
  - `SetReaction` -> inside the `FOR UPDATE` post lock transaction, update `like_count`/`helpful_count`/`funny_count` + recompute `hot_score` + append `community_event` (when `active=true`).
  - `SetBookmark` -> inside the `FOR UPDATE` post lock transaction, insert/delete `community_bookmark`, update `bookmark_count` + recompute `hot_score` + append `community_event`.
  - `RecordView` -> Redis `SET <prefix>:community:viewed:<postID>:<viewerKey> 1 EX 21600 NX` (6h dedup); only on `NX=true` increment `view_count`, recompute `hot_score`, and (if authenticated) insert `view` event + mark `<postID>` in user's 24h seen set.

---

## 3. Hybrid Recommendation Engine (`internal/community/usecase/recommend.go`)
All tuning parameters live in `RecommendConfig` (never scattered magic numbers):
```go
type RecommendConfig struct {
    // Hot score weights
    LikeWeight, HelpfulWeight, FunnyWeight float64 // 1.0, 2.0, 1.5
    CommentWeight, BookmarkWeight, ViewWeight float64 // 3.0, 2.5, 0.05
    HotAgeOffsetHours float64 // 2.0
    HotGravity        float64 // 1.5

    // User profile decay
    ProfileMaxEvents    int     // 50
    ProfileMinEvents    int     // 3 (below -> cold start)
    ProfileHalfLifeDays float64 // 14.0
    EventWeights        map[string]float64 // create_post:4, bookmark:3, comment:2.5, helpful:2, like:1.5, funny:1.5, view:0.5

    // Recall & Fusion
    ChannelCandidateLimit int     // 40 per channel
    SemanticWeight        float64 // 0.45
    HotWeight             float64 // 0.30
    AffinityWeight        float64 // 0.15
    FeaturedWeight        float64 // 0.10
    SeenDownrankFactor    float64 // 0.25 (24h seen penalty, never hard-drop)

    // Sliding-Window Diversity Rerank
    DiversityWindow int // 3 (max 1 per game_id or author_id in any 3 consecutive items)
}
```
### Execution Flow (`Service.RecommendPosts`)
1. **Profile Build (if `viewerID > 0`)**:
   - Check Redis cache `<prefix>:community:user_vec:<uid>` (JSON `{vector, gameIds, topics}`, TTL `10m`).
   - On cache miss: query user's recent `<= 50` rows from `community_event` joined with `community_post` (`embedding`, `game_id`, `topics`).
   - Compute time-decayed weighted average vector (`w_i = eventWeight * 2^(-ageDays / 14)`), L2-normalize, collect top engaged `gameIds` and `topics`, write back to Redis (`10m` TTL).
2. **Multi-Channel Recall** (each capped at `40` published posts):
   - **Channel 1 (Semantic, 50% target)**: if user vector exists, `ORDER BY embedding <=> $userVec ASC LIMIT 40` (cosine distance -> `sim = 1 - dist`).
   - **Channel 2 (Game/Topic Affinity, 30% target)**: if user has engaged `gameIds` or `topics`, query published posts matching `game_id = ANY($games) OR topics ?| $topics` ordered by `hot_score DESC LIMIT 40`.
   - **Channel 3 (Global Hot/Featured Explore, 20% target)**: always run `ORDER BY is_featured DESC, hot_score DESC, created_at DESC LIMIT 40` (guarantees non-empty results for guests and cold-start users).
3. **Candidate Merge & Normalization**:
   - Deduplicate by `post.ID` into candidate map (`<= 100` items).
   - Compute live time-decayed `hot_score` for each candidate, normalize `hot_score` via Min-Max across the candidate pool to `[0, 1]`.
   - Fetch user's 24h seen set from Redis (`SMEMBERS <prefix>:community:seen:<uid>`).
4. **Fusion Scoring**:
   - `raw = 0.45*sim + 0.30*normHot + 0.15*affinity + 0.10*featured` (if `is_pinned`, boosted to top).
   - If `post.ID` is in 24h seen set -> `final = raw * 0.25`.
5. **Sliding-Window Diversity Rerank**:
   - Greedily pick highest-scoring candidate whose `game_id` (if > 0) and `author_id` do not appear in the last `DiversityWindow - 1` (`2`) emitted items; if no candidate satisfies the constraint, fall back to the highest-scoring remaining candidate.
6. **Offset/Page Cursor & Async Seen Recording**:
   - Support simple page offset cursor (base64 integer offset) over the ranked list; asynchronously `SADD` returned IDs into `<prefix>:community:seen:<uid>` with `EXPIRE 24h`.

---

## 4. Async Post Embedding (`internal/community/repository/embedding/`)
- Zero-dependency OpenAI-compatible HTTP client (`POST {BaseURL}/embeddings`, `model: text-embedding-v3`, `dimensions: 1024`, `timeout: 5s`).
- Wired via a bounded non-blocking channel (`chan int64`, capacity `128`) with a single background worker goroutine:
  - On `CreatePost` / `UpdatePost`: enqueue `postID` (`select { case ch <- id: default: }`) so HTTP response latency is unaffected.
  - Worker fetches `title + topics + first 800 runes of content`, calls Embedding API, writes `UPDATE community_post SET embedding = $2 WHERE id = $1`.
  - If embedding API key is empty or request fails, logs a warning and skips cleanly (recommendation automatically falls back to Channel 2 + Channel 3).
- Config env vars: `XLH_EMBEDDING_BASE_URL` (fallback `XLH_AI_BASE_URL`), `XLH_EMBEDDING_API_KEY` (fallback `XLH_AI_API_KEY`), `XLH_EMBEDDING_MODEL` (default `text-embedding-v3`).

---

## 5. HTTP API Contract Additions (`internal/community/entry/http.go`)
- `GET /api/community/posts`:
  - Add query param `sort`: `latest` (default, backward compatible) | `hot` | `featured` | `recommend`.
  - Add optional `bookmarked=true` (requires authenticated user, returns viewer's bookmarked posts).
  - Existing `gameId`, `topic`, `q`, `cursor`, `limit` continue working seamlessly.
- `POST /api/community/posts/:id/view`:
  - Public (`httpauth.Optional`), records deduplicated view (6h Redis window per user or client IP) and returns `204 No Content`.
- `PUT /api/community/posts/:id/bookmark` & `DELETE /api/community/posts/:id/bookmark`:
  - Authenticated + Origin-checked (`write` group), idempotent toggle, returns `{ bookmarked: bool, bookmarkCount: number }`.
- `PUT /api/admin/community/posts/:id/flags`:
  - Admin-only (`admin` group), body `{ isPinned?: bool, isFeatured?: bool }`, returns updated `post`.
- `POST /api/community/posts/:id/comments`:
  - Extend request body with optional `rootId?: string` and `replyToCommentId?: string`.
  - If `replyToCommentId` is set (and `rootId` is omitted or matches), backend automatically resolves `root_id` (if target is L1, `root_id = target.id`; if target is L2, `root_id = target.root_id`) and sets `reply_to_user_id = target.author_id`.
- `GET /api/community/posts/:id/comments`:
  - Returns L1 comments paginated by cursor, each embedding `replyCount: number` and `replies: Comment[]` (first 3 L2 replies in chronological order).
  - Optional query param `rootId=<l1_id>` returns paginated L2 replies for that specific L1 comment ("展开更多回复").
- Response `Post` DTO adds: `viewCount`, `bookmarkCount`, `viewerBookmarked`, `isPinned`, `isFeatured`, `hotScore`.

---

## 6. Frontend Changes (`frontend/xiaolanhe-web/src/`)
1. **`lib/api.ts`**:
   - Update `CommunityPost`, `CommunityComment` types and `listCommunityPosts({ sort, q, topic, gameId, bookmarked, cursor, limit })`.
   - Add `recordCommunityPostView(id)`, `setCommunityBookmark(id, active)`, `setCommunityPostFlags(id, flags)`.
   - Extend `createCommunityComment(postId, content, { rootId?, replyToCommentId? })` and `listCommunityComments(postId, { cursor?, rootId?, limit? })`.
2. **`components/CommunityPage.tsx`**:
   - Add top feed bar: **`推荐 / 最热 / 最新 / 精华` (+ 登录后的 `我的收藏`)** tabs + debounced keyword search input (`300ms`).
   - Show badges for `置顶` / `精华`, plus `浏览数` and `收藏` toggle button on cards & detail view; show Admin `置顶 / 加精` buttons when `user?.role === 'admin'`.
   - Render post body with safe Markdown (using `streamdown` already in `package.json`, with zero extra bundle bloat!).
   - Upgrade comment section to **Two-Level Threads (楼中楼)**: L1 comments show inline `"回复"` button, nested L2 reply list (with `回复 @用户名`), and `"展开全部 N 条回复"` loader.
   - Fire `recordCommunityPostView(post.id)` once when opening a post detail.
3. **`components/PostComposerPage.tsx`**:
   - Add **「编辑 / 预览」** tabs (rendering live Markdown preview).
   - Auto-save draft (`{ title, content, gameId, topics }`) to `localStorage` (`xlh_post_draft_v1`), auto-restore on reopen with a `"清空草稿"` button, and clear on successful publish.
4. **`styles.css`**:
   - Clean styles for sort tabs, search input, pinned/featured pills, bookmark button, two-level comment indentation, and composer preview pane.
