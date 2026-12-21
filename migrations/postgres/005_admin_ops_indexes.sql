-- P2 Admin Ops Workbench: lightweight time-range indexes for Beijing calendar-day
-- aggregations under 2G shared ECS constraints. Applied inside the single-transaction
-- migrator with bounded lock wait.

SET LOCAL lock_timeout = '5s';

CREATE INDEX IF NOT EXISTS idx_user_account_created_at
    ON user_account (created_at);

CREATE INDEX IF NOT EXISTS idx_community_post_created_at_author
    ON community_post (created_at, author_id);

CREATE INDEX IF NOT EXISTS idx_community_comment_created_at
    ON community_comment (created_at);

CREATE INDEX IF NOT EXISTS idx_conversation_message_assistant_created_at
    ON conversation_message (created_at)
    WHERE role = 'assistant';
