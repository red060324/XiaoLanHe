package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/red060324/XiaoLanHe/internal/assistant/entity"
	assistant "github.com/red060324/XiaoLanHe/internal/assistant/usecase"
)

type MemoryStore struct{ pool *pgxpool.Pool }

func NewMemoryStore(pool *pgxpool.Pool) *MemoryStore { return &MemoryStore{pool: pool} }
func (s *MemoryStore) PrepareSummary(ctx context.Context, sessionID int64, recentWindow, threshold int) (entity.SummaryCandidate, bool, error) {
	var candidate entity.SummaryCandidate
	if err := s.pool.QueryRow(ctx, `select coalesce(summary_text,''),coalesce(summary_through_message_id,0) from conversation_session where id=$1`, sessionID).Scan(&candidate.PriorSummary, &candidate.PriorWatermark); err != nil {
		return candidate, false, fmt.Errorf("load summary watermark: %w", err)
	}
	rows, err := s.pool.Query(ctx, `
		select id,role,content
		from conversation_message
		where session_id=$1 and id>coalesce($2,0)
		order by id`, sessionID, candidate.PriorWatermark)
	if err != nil {
		return candidate, false, fmt.Errorf("load unsummarized messages: %w", err)
	}
	defer rows.Close()
	all := make([]entity.Message, 0)
	for rows.Next() {
		var message entity.Message
		if err := rows.Scan(&message.ID, &message.Role, &message.Content); err != nil {
			return candidate, false, err
		}
		all = append(all, message)
	}
	if err := rows.Err(); err != nil {
		return candidate, false, err
	}
	if assistant.RuneCountMessages(all) <= threshold || len(all) <= recentWindow {
		return candidate, false, nil
	}
	candidate.Messages = all[:len(all)-recentWindow]
	candidate.ThroughMessageID = candidate.Messages[len(candidate.Messages)-1].ID
	return candidate, true, nil
}
func (s *MemoryStore) UpdateSummary(ctx context.Context, sessionID, priorWatermark, throughMessageID int64, summary, promptVersion string) (bool, error) {
	result, err := s.pool.Exec(ctx, `
		update conversation_session cs
		set summary_text=$4,summary_through_message_id=$3,summary_prompt_version=$5,summary_updated_at=now(),updated_at=now()
		where cs.id=$1 and coalesce(cs.summary_through_message_id,0)=$2 and $3>$2
		  and exists(select 1 from conversation_message cm where cm.id=$3 and cm.session_id=cs.id)`, sessionID, priorWatermark, throughMessageID, summary, promptVersion)
	if err != nil {
		return false, fmt.Errorf("update conversation summary: %w", err)
	}
	return result.RowsAffected() == 1, nil
}

func (s *MemoryStore) LoadSessionContextForExtraction(ctx context.Context, sessionID int64, limit int) (int64, string, []entity.Message, error) {
	if limit <= 0 {
		limit = 16
	}
	var userID int64
	var summary string
	if err := s.pool.QueryRow(ctx, `
		select coalesce(user_id, 0), coalesce(summary_text, '')
		from conversation_session
		where id = $1`, sessionID).Scan(&userID, &summary); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, "", nil, nil
		}
		return 0, "", nil, fmt.Errorf("load session owner for extraction: %w", err)
	}
	if userID <= 0 {
		return 0, "", nil, nil
	}
	rows, err := s.pool.Query(ctx, `
		select id, role, content
		from conversation_message
		where session_id = $1
		order by id desc
		limit $2`, sessionID, limit)
	if err != nil {
		return 0, "", nil, fmt.Errorf("load recent messages for extraction: %w", err)
	}
	defer rows.Close()
	messages := make([]entity.Message, 0, limit)
	for rows.Next() {
		var m entity.Message
		if err := rows.Scan(&m.ID, &m.Role, &m.Content); err != nil {
			return 0, "", nil, fmt.Errorf("scan message for extraction: %w", err)
		}
		messages = append(messages, m)
	}
	if err := rows.Err(); err != nil {
		return 0, "", nil, fmt.Errorf("iterate messages for extraction: %w", err)
	}
	for i, j := 0, len(messages)-1; i < j; i, j = i+1, j-1 {
		messages[i], messages[j] = messages[j], messages[i]
	}
	return userID, summary, messages, nil
}

var _ assistant.MemoryStore = (*MemoryStore)(nil)
var _ assistant.ExtractionSessionReader = (*MemoryStore)(nil)
