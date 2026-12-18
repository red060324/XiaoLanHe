-- Account & Auth v2 (Phase 1): Expand password_hash for Argon2id PHC strings,
-- add user bio, and record client_ip / user_agent on sessions for multi-device management.

ALTER TABLE user_account
    ALTER COLUMN password_hash TYPE VARCHAR(255),
    ADD COLUMN IF NOT EXISTS bio VARCHAR(280) NOT NULL DEFAULT '';

ALTER TABLE user_session
    ADD COLUMN IF NOT EXISTS user_agent VARCHAR(255) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS client_ip VARCHAR(64) NOT NULL DEFAULT '';
