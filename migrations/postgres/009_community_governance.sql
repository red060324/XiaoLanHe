-- Community Governance: structured attribution, curated summary, internal
-- idempotent import reference, and admin moderation listing index.
-- Backward-compatible: all added columns have safe defaults matching existing rows.

SET LOCAL lock_timeout = '5s';

ALTER TABLE community_post
    ADD COLUMN IF NOT EXISTS content_origin VARCHAR(24) NOT NULL DEFAULT 'original',
    ADD COLUMN IF NOT EXISTS source_name VARCHAR(80) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS source_url TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS source_published_at DATE,
    ADD COLUMN IF NOT EXISTS summary VARCHAR(300) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS source_ref VARCHAR(160) NOT NULL DEFAULT '';

DO $$ BEGIN
    ALTER TABLE community_post
        ADD CONSTRAINT ck_community_post_origin
        CHECK (content_origin IN ('original', 'repost', 'official_notice'));
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;

DO $$ BEGIN
    ALTER TABLE community_post
        ADD CONSTRAINT ck_community_post_source_name
        CHECK (CHAR_LENGTH(source_name) <= 80);
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;

DO $$ BEGIN
    ALTER TABLE community_post
        ADD CONSTRAINT ck_community_post_source_url
        CHECK (source_url = '' OR (CHAR_LENGTH(source_url) <= 2048 AND source_url ~* '^https://'));
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;

DO $$ BEGIN
    ALTER TABLE community_post
        ADD CONSTRAINT ck_community_post_summary
        CHECK (CHAR_LENGTH(summary) <= 300);
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;

DO $$ BEGIN
    ALTER TABLE community_post
        ADD CONSTRAINT ck_community_post_source_ref
        CHECK (CHAR_LENGTH(source_ref) <= 160);
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;

DO $$ BEGIN
    ALTER TABLE community_post
        ADD CONSTRAINT ck_community_post_source_consistency
        CHECK (
            (content_origin = 'original' AND source_name = '' AND source_url = '' AND source_published_at IS NULL)
            OR (content_origin <> 'original' AND BTRIM(source_name) <> '')
        );
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;

CREATE UNIQUE INDEX IF NOT EXISTS uk_community_post_source_ref
    ON community_post(source_ref)
    WHERE source_ref <> '' AND status <> 'deleted';

CREATE INDEX IF NOT EXISTS idx_community_post_admin_status
    ON community_post(status, created_at DESC, id DESC)
    WHERE status <> 'deleted';
