-- XiaoLanHe unified PostgreSQL schema (application database).
-- LightRAG stores KV, DocStatus, pgvector HNSW vectors, and Apache AGE graph
-- in its own logical database (`lightrag`) inside the same PostgreSQL instance.

CREATE TABLE IF NOT EXISTS user_account (
    id BIGSERIAL PRIMARY KEY,
    user_name VARCHAR(128) NOT NULL,
    display_name VARCHAR(128),
    password_hash VARCHAR(60),
    role VARCHAR(16) NOT NULL DEFAULT 'user',
    status VARCHAR(16) NOT NULL DEFAULT 'active',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT ck_user_account_role CHECK (role IN ('user', 'admin')),
    CONSTRAINT ck_user_account_status CHECK (status IN ('active', 'disabled'))
);
CREATE UNIQUE INDEX IF NOT EXISTS uk_user_account_name ON user_account(user_name);
CREATE UNIQUE INDEX IF NOT EXISTS uk_user_account_name_normalized ON user_account(LOWER(user_name));

CREATE TABLE IF NOT EXISTS user_session (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES user_account(id) ON DELETE CASCADE,
    token_hash CHAR(64) NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    last_seen_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    revoked_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT ck_user_session_expiry CHECK (expires_at > created_at)
);
CREATE UNIQUE INDEX IF NOT EXISTS uk_user_session_token_hash ON user_session(token_hash);
CREATE INDEX IF NOT EXISTS idx_user_session_user_expiry ON user_session(user_id, expires_at DESC);

CREATE TABLE IF NOT EXISTS player_profile (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT REFERENCES user_account(id),
    default_game VARCHAR(64),
    default_region VARCHAR(32),
    preferences JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT ck_player_profile_region CHECK (default_region IS NULL OR default_region ~ '^[A-Z0-9_-]{2,16}$')
);
CREATE UNIQUE INDEX IF NOT EXISTS uk_player_profile_user ON player_profile(user_id) WHERE user_id IS NOT NULL;

CREATE TABLE IF NOT EXISTS conversation_session (
    id BIGSERIAL PRIMARY KEY,
    session_key VARCHAR(64) NOT NULL,
    user_id BIGINT REFERENCES user_account(id),
    title VARCHAR(255),
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    summary_text TEXT,
    summary_through_message_id BIGINT,
    summary_prompt_version VARCHAR(64),
    summary_updated_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT ck_conversation_summary_prompt_version CHECK (
        summary_prompt_version IS NULL
        OR summary_prompt_version ~ '^[A-Za-z0-9][A-Za-z0-9._:-]{0,63}$'
    )
);
CREATE UNIQUE INDEX IF NOT EXISTS uk_conversation_session_key ON conversation_session(session_key);
CREATE INDEX IF NOT EXISTS idx_conversation_session_user ON conversation_session(user_id);

CREATE TABLE IF NOT EXISTS conversation_message (
    id BIGSERIAL PRIMARY KEY,
    session_id BIGINT NOT NULL REFERENCES conversation_session(id) ON DELETE CASCADE,
    message_key VARCHAR(36),
    role VARCHAR(32) NOT NULL,
    content TEXT NOT NULL,
    model_name VARCHAR(128),
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT ck_conversation_message_role CHECK (role IN ('user', 'assistant'))
);
CREATE UNIQUE INDEX IF NOT EXISTS uk_conversation_message_key ON conversation_message(session_id, message_key) WHERE message_key IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_conversation_message_session ON conversation_message(session_id, created_at);
CREATE INDEX IF NOT EXISTS idx_conversation_message_cursor ON conversation_message(session_id, id);

DO $$ BEGIN
    ALTER TABLE conversation_session
        ADD CONSTRAINT fk_conversation_summary_message
        FOREIGN KEY (summary_through_message_id)
        REFERENCES conversation_message(id) ON DELETE SET NULL;
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;

CREATE TABLE IF NOT EXISTS chat_feedback (
    id BIGSERIAL PRIMARY KEY,
    session_key VARCHAR(64) NOT NULL,
    message_id VARCHAR(64) NOT NULL,
    user_id BIGINT NOT NULL DEFAULT 0,
    rating VARCHAR(16) NOT NULL,
    reason VARCHAR(64) NOT NULL DEFAULT '',
    comment VARCHAR(500) NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uk_chat_feedback_session_msg UNIQUE (session_key, message_id),
    CONSTRAINT ck_chat_feedback_rating CHECK (rating IN ('up', 'down'))
);
CREATE INDEX IF NOT EXISTS idx_chat_feedback_rating_created ON chat_feedback(rating, created_at DESC);

CREATE TABLE IF NOT EXISTS game (
    id BIGSERIAL PRIMARY KEY,
    slug VARCHAR(64) NOT NULL,
    name VARCHAR(160) NOT NULL,
    summary VARCHAR(500) NOT NULL DEFAULT '',
    description TEXT NOT NULL DEFAULT '',
    developer VARCHAR(160) NOT NULL DEFAULT '',
    publisher VARCHAR(160) NOT NULL DEFAULT '',
    release_date DATE,
    cover_url TEXT NOT NULL DEFAULT '',
    platforms JSONB NOT NULL DEFAULT '[]'::jsonb,
    aliases JSONB NOT NULL DEFAULT '[]'::jsonb,
    status VARCHAR(16) NOT NULL DEFAULT 'active',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT ck_game_status CHECK (status IN ('active', 'inactive'))
);
CREATE UNIQUE INDEX IF NOT EXISTS uk_game_slug ON game(LOWER(slug));
CREATE INDEX IF NOT EXISTS idx_game_public ON game(status, id DESC);

CREATE TABLE IF NOT EXISTS game_edition (
    id BIGSERIAL PRIMARY KEY,
    game_id BIGINT NOT NULL REFERENCES game(id) ON DELETE CASCADE,
    code VARCHAR(64) NOT NULL,
    name VARCHAR(160) NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    status VARCHAR(16) NOT NULL DEFAULT 'active',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT ck_game_edition_status CHECK (status IN ('active', 'inactive'))
);
CREATE UNIQUE INDEX IF NOT EXISTS uk_game_edition_code ON game_edition(game_id, code);

CREATE TABLE IF NOT EXISTS game_price (
    id BIGSERIAL PRIMARY KEY,
    edition_id BIGINT NOT NULL REFERENCES game_edition(id) ON DELETE CASCADE,
    region_code VARCHAR(16) NOT NULL,
    currency CHAR(3) NOT NULL,
    amount_minor BIGINT NOT NULL,
    active_from TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    active_until TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT ck_game_price_amount CHECK (amount_minor >= 0),
    CONSTRAINT ck_game_price_window CHECK (active_until IS NULL OR active_until > active_from)
);
CREATE UNIQUE INDEX IF NOT EXISTS uk_game_price_active_key ON game_price(edition_id, region_code, currency, active_from);
CREATE UNIQUE INDEX IF NOT EXISTS uk_game_price_one_active ON game_price(edition_id, region_code, currency) WHERE active_until IS NULL;
CREATE INDEX IF NOT EXISTS idx_game_price_lookup ON game_price(edition_id, region_code, currency, active_from DESC);

CREATE TABLE IF NOT EXISTS game_entitlement (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES user_account(id) ON DELETE CASCADE,
    edition_id BIGINT NOT NULL REFERENCES game_edition(id),
    source_order_id BIGINT,
    status VARCHAR(16) NOT NULL DEFAULT 'active',
    granted_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT ck_game_entitlement_status CHECK (status IN ('active', 'revoked'))
);
CREATE UNIQUE INDEX IF NOT EXISTS uk_game_entitlement_owner ON game_entitlement(user_id, edition_id) WHERE status = 'active';

CREATE TABLE IF NOT EXISTS community_post (
    id BIGSERIAL PRIMARY KEY,
    author_id BIGINT NOT NULL REFERENCES user_account(id),
    game_id BIGINT REFERENCES game(id),
    title VARCHAR(160) NOT NULL,
    content TEXT NOT NULL,
    topics JSONB NOT NULL DEFAULT '[]'::jsonb,
    status VARCHAR(16) NOT NULL DEFAULT 'published',
    deleted_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT ck_community_post_status CHECK (status IN ('published', 'hidden', 'deleted')),
    CONSTRAINT ck_community_post_deleted CHECK ((status = 'deleted') = (deleted_at IS NOT NULL)),
    CONSTRAINT ck_community_post_title CHECK (CHAR_LENGTH(BTRIM(title)) BETWEEN 1 AND 160),
    CONSTRAINT ck_community_post_content CHECK (CHAR_LENGTH(BTRIM(content)) BETWEEN 1 AND 10000)
);
CREATE INDEX IF NOT EXISTS idx_community_post_feed ON community_post(created_at DESC, id DESC) WHERE status = 'published';
CREATE INDEX IF NOT EXISTS idx_community_post_game_feed ON community_post(game_id, created_at DESC, id DESC) WHERE status = 'published';
CREATE INDEX IF NOT EXISTS idx_community_post_author ON community_post(author_id, created_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS idx_community_post_topics ON community_post USING GIN (topics);

CREATE TABLE IF NOT EXISTS community_comment (
    id BIGSERIAL PRIMARY KEY,
    post_id BIGINT NOT NULL REFERENCES community_post(id),
    author_id BIGINT NOT NULL REFERENCES user_account(id),
    content TEXT NOT NULL,
    status VARCHAR(16) NOT NULL DEFAULT 'published',
    deleted_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT ck_community_comment_status CHECK (status IN ('published', 'hidden', 'deleted')),
    CONSTRAINT ck_community_comment_deleted CHECK ((status = 'deleted') = (deleted_at IS NOT NULL)),
    CONSTRAINT ck_community_comment_content CHECK (CHAR_LENGTH(BTRIM(content)) BETWEEN 1 AND 3000)
);
CREATE INDEX IF NOT EXISTS idx_community_comment_post ON community_comment(post_id, created_at, id) WHERE status = 'published';
CREATE INDEX IF NOT EXISTS idx_community_comment_author ON community_comment(author_id, created_at DESC, id DESC);

CREATE TABLE IF NOT EXISTS community_reaction (
    id BIGSERIAL PRIMARY KEY,
    post_id BIGINT NOT NULL REFERENCES community_post(id) ON DELETE CASCADE,
    user_id BIGINT NOT NULL REFERENCES user_account(id) ON DELETE CASCADE,
    reaction_type VARCHAR(16) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT ck_community_reaction_type CHECK (reaction_type IN ('like', 'helpful', 'funny')),
    CONSTRAINT uk_community_reaction UNIQUE (post_id, user_id, reaction_type)
);
CREATE INDEX IF NOT EXISTS idx_community_reaction_post ON community_reaction(post_id, reaction_type);

CREATE TABLE IF NOT EXISTS coupon_campaign (
    id BIGSERIAL PRIMARY KEY,
    code VARCHAR(32) NOT NULL,
    name VARCHAR(160) NOT NULL,
    status VARCHAR(16) NOT NULL DEFAULT 'draft',
    starts_at TIMESTAMPTZ NOT NULL,
    ends_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT ck_coupon_campaign_status CHECK (status IN ('draft', 'active', 'paused', 'ended')),
    CONSTRAINT ck_coupon_campaign_window CHECK (ends_at > starts_at)
);
CREATE UNIQUE INDEX IF NOT EXISTS uk_coupon_campaign_code ON coupon_campaign(LOWER(code));
CREATE INDEX IF NOT EXISTS idx_coupon_campaign_active ON coupon_campaign(status, starts_at, ends_at);

CREATE TABLE IF NOT EXISTS coupon_definition (
    id BIGSERIAL PRIMARY KEY,
    campaign_id BIGINT NOT NULL REFERENCES coupon_campaign(id),
    code VARCHAR(32) NOT NULL,
    name VARCHAR(160) NOT NULL,
    discount_type VARCHAR(16) NOT NULL,
    fixed_minor BIGINT,
    percentage_bps INTEGER,
    currency CHAR(3) NOT NULL,
    minimum_minor BIGINT NOT NULL DEFAULT 0,
    total_stock BIGINT NOT NULL,
    claimed_stock BIGINT NOT NULL DEFAULT 0,
    per_user_limit INTEGER NOT NULL DEFAULT 1,
    game_id BIGINT REFERENCES game(id),
    edition_id BIGINT REFERENCES game_edition(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT ck_coupon_definition_discount CHECK (
        (discount_type = 'fixed' AND fixed_minor > 0 AND percentage_bps IS NULL) OR
        (discount_type = 'percentage' AND fixed_minor IS NULL AND percentage_bps BETWEEN 1 AND 10000)
    ),
    CONSTRAINT ck_coupon_definition_minimum CHECK (minimum_minor >= 0),
    CONSTRAINT ck_coupon_definition_stock CHECK (total_stock > 0 AND claimed_stock BETWEEN 0 AND total_stock),
    CONSTRAINT ck_coupon_definition_limit CHECK (per_user_limit > 0),
    CONSTRAINT ck_coupon_definition_scope CHECK (edition_id IS NULL OR game_id IS NOT NULL)
);
CREATE UNIQUE INDEX IF NOT EXISTS uk_coupon_definition_code ON coupon_definition(LOWER(code));
CREATE INDEX IF NOT EXISTS idx_coupon_definition_campaign ON coupon_definition(campaign_id, id DESC);
CREATE INDEX IF NOT EXISTS idx_coupon_definition_game ON coupon_definition(game_id, id DESC);

CREATE TABLE IF NOT EXISTS coupon_claim (
    id BIGSERIAL PRIMARY KEY,
    coupon_id BIGINT NOT NULL REFERENCES coupon_definition(id),
    user_id BIGINT NOT NULL REFERENCES user_account(id),
    status VARCHAR(16) NOT NULL DEFAULT 'claimed',
    idempotency_key VARCHAR(128) NOT NULL,
    claimed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    redeemed_order_id BIGINT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT ck_coupon_claim_status CHECK (status IN ('claimed', 'redeemed', 'expired')),
    CONSTRAINT ck_coupon_claim_idempotency CHECK (CHAR_LENGTH(idempotency_key) BETWEEN 8 AND 128)
);
CREATE UNIQUE INDEX IF NOT EXISTS uk_coupon_claim_idempotency ON coupon_claim(user_id, idempotency_key);
CREATE INDEX IF NOT EXISTS idx_coupon_claim_user ON coupon_claim(user_id, status, claimed_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS idx_coupon_claim_coupon ON coupon_claim(coupon_id, user_id, status);

CREATE TABLE IF NOT EXISTS purchase_order (
    id BIGSERIAL PRIMARY KEY,
    order_no VARCHAR(40) NOT NULL,
    user_id BIGINT NOT NULL REFERENCES user_account(id),
    status VARCHAR(24) NOT NULL DEFAULT 'pending_payment',
    currency CHAR(3) NOT NULL,
    region_code VARCHAR(16) NOT NULL,
    subtotal_minor BIGINT NOT NULL,
    discount_minor BIGINT NOT NULL DEFAULT 0,
    total_minor BIGINT NOT NULL,
    coupon_claim_id BIGINT REFERENCES coupon_claim(id),
    idempotency_key VARCHAR(128) NOT NULL,
    source_type VARCHAR(24) NOT NULL DEFAULT 'standard',
    source_reference VARCHAR(64),
    payment_expires_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT ck_purchase_order_status CHECK (status IN ('pending_payment', 'paid', 'cancelled', 'expired')),
    CONSTRAINT ck_purchase_order_totals CHECK (subtotal_minor >= 0 AND discount_minor >= 0 AND discount_minor <= subtotal_minor AND total_minor = subtotal_minor - discount_minor),
    CONSTRAINT ck_purchase_order_idempotency CHECK (CHAR_LENGTH(idempotency_key) BETWEEN 8 AND 128),
    CONSTRAINT ck_purchase_order_source CHECK (source_type IN ('standard', 'flash_sale')),
    CONSTRAINT ck_purchase_order_source_reference CHECK (
        (source_type = 'standard' AND source_reference IS NULL AND payment_expires_at IS NULL)
        OR (source_type = 'flash_sale' AND source_reference IS NOT NULL AND payment_expires_at IS NOT NULL)
    )
);
CREATE UNIQUE INDEX IF NOT EXISTS uk_purchase_order_no ON purchase_order(order_no);
CREATE UNIQUE INDEX IF NOT EXISTS uk_purchase_order_idempotency ON purchase_order(user_id, idempotency_key);
CREATE UNIQUE INDEX IF NOT EXISTS uk_purchase_order_coupon_claim ON purchase_order(coupon_claim_id) WHERE coupon_claim_id IS NOT NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uk_purchase_order_source ON purchase_order(source_type, source_reference) WHERE source_reference IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_purchase_order_owner ON purchase_order(user_id, created_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS idx_purchase_order_flash_expiry ON purchase_order(payment_expires_at, id) WHERE source_type = 'flash_sale' AND status = 'pending_payment';

CREATE TABLE IF NOT EXISTS purchase_order_item (
    id BIGSERIAL PRIMARY KEY,
    order_id BIGINT NOT NULL REFERENCES purchase_order(id) ON DELETE CASCADE,
    edition_id BIGINT NOT NULL REFERENCES game_edition(id),
    game_id BIGINT NOT NULL REFERENCES game(id),
    game_slug_snapshot VARCHAR(64) NOT NULL,
    game_name_snapshot VARCHAR(160) NOT NULL,
    edition_code_snapshot VARCHAR(64) NOT NULL,
    edition_name_snapshot VARCHAR(160) NOT NULL,
    unit_price_minor BIGINT NOT NULL,
    quantity INTEGER NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT ck_purchase_order_item_price CHECK (unit_price_minor >= 0),
    CONSTRAINT ck_purchase_order_item_quantity CHECK (quantity = 1),
    CONSTRAINT uk_purchase_order_item UNIQUE (order_id, edition_id)
);

CREATE TABLE IF NOT EXISTS payment_record (
    id BIGSERIAL PRIMARY KEY,
    order_id BIGINT NOT NULL REFERENCES purchase_order(id),
    provider VARCHAR(32) NOT NULL,
    provider_reference VARCHAR(96) NOT NULL,
    status VARCHAR(16) NOT NULL,
    amount_minor BIGINT NOT NULL,
    idempotency_key VARCHAR(128) NOT NULL,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT ck_payment_record_status CHECK (status IN ('paid', 'failed')),
    CONSTRAINT ck_payment_record_amount CHECK (amount_minor >= 0),
    CONSTRAINT ck_payment_record_idempotency CHECK (CHAR_LENGTH(idempotency_key) BETWEEN 8 AND 128)
);
CREATE UNIQUE INDEX IF NOT EXISTS uk_payment_record_reference ON payment_record(provider, provider_reference);
CREATE UNIQUE INDEX IF NOT EXISTS uk_payment_record_idempotency ON payment_record(order_id, idempotency_key);

DO $$ BEGIN
    ALTER TABLE coupon_claim ADD CONSTRAINT fk_coupon_claim_redeemed_order FOREIGN KEY (redeemed_order_id) REFERENCES purchase_order(id);
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;
DO $$ BEGIN
    ALTER TABLE game_entitlement ADD CONSTRAINT fk_game_entitlement_source_order FOREIGN KEY (source_order_id) REFERENCES purchase_order(id);
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;

CREATE TABLE IF NOT EXISTS flash_sale_activity (
    id BIGSERIAL PRIMARY KEY,
    code VARCHAR(64) NOT NULL,
    edition_id BIGINT NOT NULL REFERENCES game_edition(id),
    region_code VARCHAR(16) NOT NULL,
    currency CHAR(3) NOT NULL,
    sale_price_minor BIGINT NOT NULL,
    total_stock BIGINT NOT NULL,
    allocated_stock BIGINT NOT NULL DEFAULT 0,
    status VARCHAR(16) NOT NULL DEFAULT 'draft',
    starts_at TIMESTAMPTZ NOT NULL,
    ends_at TIMESTAMPTZ NOT NULL,
    payment_timeout_seconds INTEGER NOT NULL DEFAULT 900,
    version BIGINT NOT NULL DEFAULT 0,
    created_by BIGINT NOT NULL REFERENCES user_account(id),
    activated_at TIMESTAMPTZ,
    cancelled_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT ck_flash_sale_activity_code CHECK (CHAR_LENGTH(code) BETWEEN 3 AND 64),
    CONSTRAINT ck_flash_sale_activity_region CHECK (CHAR_LENGTH(region_code) BETWEEN 2 AND 16),
    CONSTRAINT ck_flash_sale_activity_currency CHECK (currency ~ '^[A-Z]{3}$'),
    CONSTRAINT ck_flash_sale_activity_price CHECK (sale_price_minor >= 0),
    CONSTRAINT ck_flash_sale_activity_stock CHECK (total_stock > 0 AND allocated_stock BETWEEN 0 AND total_stock),
    CONSTRAINT ck_flash_sale_activity_status CHECK (status IN ('draft', 'active', 'cancelled', 'ended')),
    CONSTRAINT ck_flash_sale_activity_window CHECK (starts_at < ends_at),
    CONSTRAINT ck_flash_sale_activity_timeout CHECK (payment_timeout_seconds BETWEEN 60 AND 86400),
    CONSTRAINT ck_flash_sale_activity_version CHECK (version >= 0)
);
CREATE UNIQUE INDEX IF NOT EXISTS uk_flash_sale_activity_code ON flash_sale_activity(LOWER(code));
CREATE INDEX IF NOT EXISTS idx_flash_sale_activity_window ON flash_sale_activity(status, starts_at, ends_at, id);
CREATE INDEX IF NOT EXISTS idx_flash_sale_activity_edition ON flash_sale_activity(edition_id, created_at DESC, id DESC);

CREATE TABLE IF NOT EXISTS flash_sale_reservation (
    request_id VARCHAR(64) PRIMARY KEY,
    activity_id BIGINT NOT NULL REFERENCES flash_sale_activity(id),
    user_id BIGINT NOT NULL REFERENCES user_account(id),
    idempotency_digest BYTEA NOT NULL,
    status VARCHAR(16) NOT NULL DEFAULT 'reserved',
    order_id BIGINT REFERENCES purchase_order(id),
    failure_code VARCHAR(48),
    reserved_at TIMESTAMPTZ NOT NULL,
    payment_expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT ck_flash_sale_request_id CHECK (request_id ~ '^fsr_[1-9a-z][0-9a-z]{0,12}_[a-f0-9]{32}$'),
    CONSTRAINT ck_flash_sale_digest CHECK (OCTET_LENGTH(idempotency_digest) = 32),
    CONSTRAINT ck_flash_sale_reservation_status CHECK (status IN ('reserved', 'order_ready', 'failed', 'expired')),
    CONSTRAINT ck_flash_sale_reservation_order CHECK (
        (status IN ('reserved', 'failed') AND order_id IS NULL)
        OR (status IN ('order_ready', 'expired') AND order_id IS NOT NULL)
    )
);
CREATE UNIQUE INDEX IF NOT EXISTS uk_flash_sale_reservation_user ON flash_sale_reservation(activity_id, user_id);
CREATE UNIQUE INDEX IF NOT EXISTS uk_flash_sale_reservation_digest ON flash_sale_reservation(activity_id, user_id, idempotency_digest);
CREATE UNIQUE INDEX IF NOT EXISTS uk_flash_sale_reservation_order ON flash_sale_reservation(order_id) WHERE order_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_flash_sale_reservation_owner ON flash_sale_reservation(user_id, created_at DESC, request_id);

CREATE TABLE IF NOT EXISTS flash_sale_release_job (
    id BIGSERIAL PRIMARY KEY,
    request_id VARCHAR(64) NOT NULL,
    activity_id BIGINT NOT NULL REFERENCES flash_sale_activity(id),
    user_id BIGINT NOT NULL REFERENCES user_account(id),
    idempotency_digest BYTEA NOT NULL,
    reserved_at TIMESTAMPTZ NOT NULL,
    reason VARCHAR(32) NOT NULL,
    status VARCHAR(16) NOT NULL DEFAULT 'pending',
    attempts INTEGER NOT NULL DEFAULT 0,
    next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    lease_until TIMESTAMPTZ,
    last_error_code VARCHAR(48),
    completed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uk_flash_sale_release_job_request UNIQUE (request_id),
    CONSTRAINT ck_flash_sale_release_digest CHECK (OCTET_LENGTH(idempotency_digest) = 32),
    CONSTRAINT ck_flash_sale_release_job_reason CHECK (reason IN ('technical_rollback', 'final_guard', 'payment_expired', 'admin_repair')),
    CONSTRAINT ck_flash_sale_release_job_status CHECK (status IN ('pending', 'leased', 'done')),
    CONSTRAINT ck_flash_sale_release_job_attempts CHECK (attempts >= 0)
);
CREATE INDEX IF NOT EXISTS idx_flash_sale_release_job_due ON flash_sale_release_job(status, next_attempt_at, id);
