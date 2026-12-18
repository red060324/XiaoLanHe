-- Community v2 Upgrade: Hot ranking counters, flags, pg_trgm + GIN + HNSW vector search,
-- two-level nested comments (max depth 2), bookmarks, and user behavior events.

CREATE EXTENSION IF NOT EXISTS pg_trgm;
CREATE EXTENSION IF NOT EXISTS vector;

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

-- Backfill denormalized engagement counters and initial hot_score for existing rows.
UPDATE community_post p
SET
    like_count = COALESCE((SELECT COUNT(*) FROM community_reaction r WHERE r.post_id = p.id AND r.reaction_type = 'like'), 0),
    helpful_count = COALESCE((SELECT COUNT(*) FROM community_reaction r WHERE r.post_id = p.id AND r.reaction_type = 'helpful'), 0),
    funny_count = COALESCE((SELECT COUNT(*) FROM community_reaction r WHERE r.post_id = p.id AND r.reaction_type = 'funny'), 0),
    comment_count = COALESCE((SELECT COUNT(*) FROM community_comment c WHERE c.post_id = p.id AND c.status = 'published'), 0);

UPDATE community_post p
SET hot_score = (
    1.0
    + 1.0 * p.like_count
    + 2.0 * p.helpful_count
    + 1.5 * p.funny_count
    + 3.0 * p.comment_count
    + 2.5 * p.bookmark_count
    + 0.05 * p.view_count
) / POWER(GREATEST(EXTRACT(EPOCH FROM (NOW() - p.created_at)) / 3600.0, 0.0) + 2.0, 1.5);

CREATE INDEX IF NOT EXISTS idx_community_post_hot
    ON community_post(is_pinned DESC, hot_score DESC, created_at DESC, id DESC)
    WHERE status = 'published';

CREATE INDEX IF NOT EXISTS idx_community_post_featured
    ON community_post(is_pinned DESC, created_at DESC, id DESC)
    WHERE status = 'published' AND is_featured = TRUE;

CREATE INDEX IF NOT EXISTS idx_community_post_topics_gin
    ON community_post USING GIN (topics jsonb_path_ops);

CREATE INDEX IF NOT EXISTS idx_community_post_title_trgm
    ON community_post USING GIN (lower(title) gin_trgm_ops);

CREATE INDEX IF NOT EXISTS idx_community_post_content_trgm
    ON community_post USING GIN (lower(content) gin_trgm_ops);

CREATE INDEX IF NOT EXISTS idx_community_post_embedding_hnsw
    ON community_post USING hnsw (embedding vector_cosine_ops);

-- Two-level comments (L1: root_id IS NULL; L2: root_id points to an L1 comment).
ALTER TABLE community_comment
    ADD COLUMN IF NOT EXISTS root_id BIGINT REFERENCES community_comment(id) ON DELETE CASCADE,
    ADD COLUMN IF NOT EXISTS reply_to_comment_id BIGINT REFERENCES community_comment(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS reply_to_user_id BIGINT REFERENCES user_account(id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS idx_community_comment_l1
    ON community_comment(post_id, created_at ASC, id ASC)
    WHERE status = 'published' AND root_id IS NULL;

CREATE INDEX IF NOT EXISTS idx_community_comment_l2
    ON community_comment(root_id, created_at ASC, id ASC)
    WHERE status = 'published' AND root_id IS NOT NULL;

CREATE OR REPLACE FUNCTION enforce_community_comment_max_depth()
RETURNS TRIGGER AS $$
DECLARE
    parent_post_id BIGINT;
    parent_root_id BIGINT;
BEGIN
    IF NEW.root_id IS NOT NULL THEN
        SELECT post_id, root_id INTO parent_post_id, parent_root_id
        FROM community_comment
        WHERE id = NEW.root_id;

        IF parent_post_id IS NULL OR parent_post_id <> NEW.post_id THEN
            RAISE EXCEPTION 'community_comment root_id must belong to the same post';
        END IF;

        IF parent_root_id IS NOT NULL THEN
            RAISE EXCEPTION 'community_comment max depth is 2; root_id must reference a top-level comment';
        END IF;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_community_comment_max_depth ON community_comment;
CREATE TRIGGER trg_community_comment_max_depth
BEFORE INSERT OR UPDATE OF root_id ON community_comment
FOR EACH ROW
EXECUTE FUNCTION enforce_community_comment_max_depth();

CREATE TABLE IF NOT EXISTS community_bookmark (
    id BIGSERIAL PRIMARY KEY,
    post_id BIGINT NOT NULL REFERENCES community_post(id) ON DELETE CASCADE,
    user_id BIGINT NOT NULL REFERENCES user_account(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uk_community_bookmark UNIQUE (post_id, user_id)
);

CREATE INDEX IF NOT EXISTS idx_community_bookmark_user
    ON community_bookmark(user_id, created_at DESC, id DESC);

CREATE TABLE IF NOT EXISTS community_event (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES user_account(id) ON DELETE CASCADE,
    post_id BIGINT NOT NULL REFERENCES community_post(id) ON DELETE CASCADE,
    event_type VARCHAR(24) NOT NULL,
    weight DOUBLE PRECISION NOT NULL DEFAULT 1.0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT ck_community_event_type CHECK (
        event_type IN ('view', 'like', 'helpful', 'funny', 'comment', 'bookmark', 'create_post')
    )
);

CREATE INDEX IF NOT EXISTS idx_community_event_user_recent
    ON community_event(user_id, created_at DESC, id DESC);
