CREATE TABLE IF NOT EXISTS knowledge_documents (
    id TEXT PRIMARY KEY,
    source_key TEXT NOT NULL UNIQUE,
    game_code VARCHAR(64) NOT NULL DEFAULT '',
    group_id VARCHAR(64) NOT NULL,
    source_type VARCHAR(32) NOT NULL,
    title VARCHAR(512) NOT NULL,
    source_url TEXT NOT NULL DEFAULT '',
    region_code VARCHAR(32) NOT NULL DEFAULT '',
    patch_version VARCHAR(64) NOT NULL DEFAULT '',
    content_sha256 CHAR(64) NOT NULL,
    content_text TEXT NOT NULL,
    content_length INT NOT NULL DEFAULT 0,
    chunks_count INT NOT NULL DEFAULT 0,
    status VARCHAR(24) NOT NULL,
    track_id VARCHAR(64) NOT NULL,
    failure_code VARCHAR(64) NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT ck_knowledge_documents_status CHECK (status IN ('PENDING', 'PROCESSING', 'PROCESSED', 'FAILED'))
);

CREATE INDEX IF NOT EXISTS idx_knowledge_documents_status_updated
    ON knowledge_documents(status, updated_at DESC);

CREATE INDEX IF NOT EXISTS idx_knowledge_documents_game_status
    ON knowledge_documents(game_code, status);

CREATE INDEX IF NOT EXISTS idx_knowledge_documents_track_id
    ON knowledge_documents(track_id);

CREATE TABLE IF NOT EXISTS knowledge_document_episodes (
    id BIGSERIAL PRIMARY KEY,
    document_id TEXT NOT NULL REFERENCES knowledge_documents(id) ON DELETE CASCADE,
    seq_index INT NOT NULL,
    heading_path VARCHAR(512) NOT NULL DEFAULT '',
    content TEXT NOT NULL,
    search_tokens TEXT[] NOT NULL DEFAULT '{}'::text[],
    episode_uuid VARCHAR(64) NOT NULL DEFAULT '',
    status VARCHAR(24) NOT NULL,
    error_message TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT ck_knowledge_doc_episodes_status CHECK (status IN ('PENDING', 'PROCESSED', 'FAILED')),
    CONSTRAINT uk_knowledge_doc_episodes_doc_seq UNIQUE (document_id, seq_index)
);

CREATE INDEX IF NOT EXISTS idx_knowledge_doc_episodes_doc_status
    ON knowledge_document_episodes(document_id, status);

CREATE INDEX IF NOT EXISTS idx_knowledge_doc_episodes_tokens_gin
    ON knowledge_document_episodes USING GIN (search_tokens);

CREATE INDEX IF NOT EXISTS idx_knowledge_doc_episodes_uuid
    ON knowledge_document_episodes(episode_uuid)
    WHERE episode_uuid <> '';
