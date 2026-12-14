CREATE TABLE chat_feedback (
    id BIGINT NOT NULL AUTO_INCREMENT,
    session_key VARCHAR(64) NOT NULL,
    message_id VARCHAR(64) NOT NULL,
    user_id BIGINT NOT NULL DEFAULT 0,
    rating VARCHAR(16) NOT NULL,
    reason VARCHAR(64) NOT NULL DEFAULT '',
    comment VARCHAR(500) NOT NULL DEFAULT '',
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    PRIMARY KEY (id),
    CONSTRAINT uk_chat_feedback_session_msg UNIQUE (session_key, message_id),
    CONSTRAINT ck_chat_feedback_rating CHECK (rating IN ('up', 'down')),
    KEY idx_chat_feedback_rating_created (rating, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
