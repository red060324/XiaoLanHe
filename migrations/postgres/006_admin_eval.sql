CREATE TABLE IF NOT EXISTS eval_case (
    id BIGSERIAL PRIMARY KEY,
    case_key VARCHAR(128) NOT NULL UNIQUE,
    title VARCHAR(160) NOT NULL,
    case_type VARCHAR(32) NOT NULL,
    source VARCHAR(32) NOT NULL DEFAULT 'manual',
    source_ref VARCHAR(128) NOT NULL DEFAULT '',
    input_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    expected_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    tags JSONB NOT NULL DEFAULT '[]'::jsonb,
    created_by BIGINT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT ck_eval_case_type CHECK (case_type IN ('assistant_e2e', 'kb_recall', 'web_extract', 'preference_extract')),
    CONSTRAINT ck_eval_case_source CHECK (source IN ('manual', 'badcase', 'seed')),
    CONSTRAINT ck_eval_case_input_size CHECK (octet_length(input_json::text) <= 16384),
    CONSTRAINT ck_eval_case_expected_size CHECK (octet_length(expected_json::text) <= 8192),
    CONSTRAINT ck_eval_case_tags_size CHECK (octet_length(tags::text) <= 2048)
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_eval_case_source_ref
    ON eval_case(source, source_ref)
    WHERE source_ref <> '';

CREATE INDEX IF NOT EXISTS idx_eval_case_type_updated
    ON eval_case(case_type, updated_at DESC);

CREATE TABLE IF NOT EXISTS eval_run (
    id BIGSERIAL PRIMARY KEY,
    run_type VARCHAR(32) NOT NULL,
    status VARCHAR(24) NOT NULL,
    label VARCHAR(120) NOT NULL DEFAULT '',
    git_sha VARCHAR(64) NOT NULL DEFAULT '',
    model_name VARCHAR(128) NOT NULL DEFAULT '',
    enable_judge BOOLEAN NOT NULL DEFAULT FALSE,
    total_cases INT NOT NULL DEFAULT 0,
    passed_cases INT NOT NULL DEFAULT 0,
    pass_rate DOUBLE PRECISION NOT NULL DEFAULT 0,
    summary_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_by BIGINT NOT NULL DEFAULT 0,
    started_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    finished_at TIMESTAMPTZ,
    CONSTRAINT ck_eval_run_type CHECK (run_type IN ('offline_suite', 'live_batch', 'live_single')),
    CONSTRAINT ck_eval_run_status CHECK (status IN ('running', 'completed', 'failed', 'cancelled')),
    CONSTRAINT ck_eval_run_summary_size CHECK (octet_length(summary_json::text) <= 32768)
);

CREATE INDEX IF NOT EXISTS idx_eval_run_started
    ON eval_run(started_at DESC);

CREATE INDEX IF NOT EXISTS idx_eval_run_status
    ON eval_run(status);

CREATE TABLE IF NOT EXISTS eval_run_item (
    id BIGSERIAL PRIMARY KEY,
    run_id BIGINT NOT NULL REFERENCES eval_run(id) ON DELETE CASCADE,
    case_id BIGINT REFERENCES eval_case(id) ON DELETE SET NULL,
    case_key VARCHAR(128) NOT NULL DEFAULT '',
    case_type VARCHAR(64) NOT NULL,
    title VARCHAR(160) NOT NULL DEFAULT '',
    passed BOOLEAN NOT NULL DEFAULT FALSE,
    latency_ms BIGINT NOT NULL DEFAULT 0,
    metrics_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    judge_json JSONB,
    output_preview TEXT NOT NULL DEFAULT '',
    error_class VARCHAR(64) NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT ck_eval_run_item_metrics_size CHECK (octet_length(metrics_json::text) <= 16384),
    CONSTRAINT ck_eval_run_item_judge_size CHECK (judge_json IS NULL OR octet_length(judge_json::text) <= 4096),
    CONSTRAINT ck_eval_run_item_output_len CHECK (char_length(output_preview) <= 4000)
);

CREATE INDEX IF NOT EXISTS idx_eval_run_item_run
    ON eval_run_item(run_id, id);
