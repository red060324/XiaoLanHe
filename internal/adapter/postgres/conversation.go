package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/red060324/XiaoLanHe/internal/usecase"
)

type ConversationStore struct {
	pool *pgxpool.Pool
}

func NewConversationStore(pool *pgxpool.Pool) *ConversationStore {
	return &ConversationStore{pool: pool}
}

func (s *ConversationStore) FindOrCreateSession(ctx context.Context, sessionKey string, userID int64) (int64, error) {
	const query = `
		INSERT INTO conversation_session(session_key, user_id, metadata)
		VALUES ($1, NULLIF($2, 0), '{}'::jsonb)
		ON CONFLICT (session_key) DO UPDATE SET
			user_id = COALESCE(conversation_session.user_id, EXCLUDED.user_id),
			updated_at = NOW()
		WHERE conversation_session.user_id IS NULL
			OR conversation_session.user_id = EXCLUDED.user_id
		RETURNING id`
	var id int64
	if err := s.pool.QueryRow(ctx, query, sessionKey, userID).Scan(&id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, usecase.ErrConversationForbidden
		}
		return 0, fmt.Errorf("upsert conversation session: %w", err)
	}
	return id, nil
}

func (s *ConversationStore) SaveMessageWithKey(ctx context.Context, sessionID int64, messageKey, role, content, model string) error {
	return s.saveMessage(ctx, sessionID, messageKey, role, content, model, []byte("{}"))
}

func (s *ConversationStore) SaveMessageWithMetadata(ctx context.Context, sessionID int64, messageKey, role, content, model string, metadata usecase.MessageMetadata) error {
	raw, err := json.Marshal(metadata)
	if err != nil {
		return fmt.Errorf("encode message metadata: %w", err)
	}
	return s.saveMessage(ctx, sessionID, messageKey, role, content, model, raw)
}

func (s *ConversationStore) saveMessage(ctx context.Context, sessionID int64, messageKey, role, content, model string, metadata []byte) error {
	if len(metadata) == 0 {
		metadata = []byte("{}")
	}
	const query = `
		INSERT INTO conversation_message(session_id, message_key, role, content, model_name, metadata, created_at)
		VALUES ($1, NULLIF($2, ''), $3, $4, NULLIF($5, ''), $6::jsonb, NOW())
		ON CONFLICT (session_id, message_key) WHERE message_key IS NOT NULL DO NOTHING`
	if _, err := s.pool.Exec(ctx, query, sessionID, strings.TrimSpace(messageKey), role, content, model, string(metadata)); err != nil {
		return fmt.Errorf("insert conversation message: %w", err)
	}
	return nil
}

func (s *ConversationStore) LoadContext(ctx context.Context, sessionID int64, limit int) (string, error) {
	var summary string
	var summaryWatermark int64
	if err := s.pool.QueryRow(ctx, `
		SELECT COALESCE(summary_text, ''), COALESCE(summary_through_message_id, 0)
		FROM conversation_session
		WHERE id = $1`, sessionID).Scan(&summary, &summaryWatermark); err != nil {
		return "", fmt.Errorf("load session summary: %w", err)
	}
	rows, err := s.pool.Query(ctx, `
		SELECT role, content
		FROM conversation_message
		WHERE session_id = $1 AND id > $2
		ORDER BY id DESC
		LIMIT $3`, sessionID, summaryWatermark, limit)
	if err != nil {
		return "", fmt.Errorf("load recent messages: %w", err)
	}
	defer rows.Close()
	type message struct{ role, content string }
	reversed := make([]message, 0, limit)
	for rows.Next() {
		var item message
		if err := rows.Scan(&item.role, &item.content); err != nil {
			return "", err
		}
		reversed = append(reversed, item)
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	var b strings.Builder
	if summary != "" {
		fmt.Fprintf(&b, "【会话摘要】\n%s\n\n", summary)
	}
	if len(reversed) > 0 {
		b.WriteString("【最近对话】\n")
		for i := len(reversed) - 1; i >= 0; i-- {
			role := "用户"
			if reversed[i].role == "assistant" {
				role = "助手"
			}
			fmt.Fprintf(&b, "%s：%s\n", role, reversed[i].content)
		}
	}
	return strings.TrimSpace(b.String()), nil
}

func (s *ConversationStore) SaveFeedback(ctx context.Context, in usecase.ChatFeedbackInput) error {
	const query = `
		INSERT INTO chat_feedback(session_key, message_id, user_id, rating, reason, comment, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, NOW(), NOW())
		ON CONFLICT (session_key, message_id) DO UPDATE SET
			user_id = CASE WHEN EXCLUDED.user_id > 0 THEN EXCLUDED.user_id ELSE chat_feedback.user_id END,
			rating = EXCLUDED.rating,
			reason = EXCLUDED.reason,
			comment = EXCLUDED.comment,
			updated_at = NOW()`
	if _, err := s.pool.Exec(ctx, query, in.SessionID, in.MessageID, in.UserID, in.Rating, in.Reason, in.Comment); err != nil {
		return fmt.Errorf("upsert chat feedback: %w", err)
	}
	return nil
}

func (s *ConversationStore) DeleteFeedback(ctx context.Context, sessionID, messageID string) error {
	const query = `DELETE FROM chat_feedback WHERE session_key = $1 AND message_id = $2`
	if _, err := s.pool.Exec(ctx, query, sessionID, messageID); err != nil {
		return fmt.Errorf("delete chat feedback: %w", err)
	}
	return nil
}

func (s *ConversationStore) UpdateSessionTitle(ctx context.Context, sessionKey string, userID int64, title string) error {
	const query = `
		UPDATE conversation_session
		SET title = $1, updated_at = NOW()
		WHERE session_key = $2 AND (user_id IS NULL OR user_id = $3)`
	if _, err := s.pool.Exec(ctx, query, title, sessionKey, userID); err != nil {
		return fmt.Errorf("update session title: %w", err)
	}
	return nil
}

var _ usecase.ConversationStore = (*ConversationStore)(nil)
