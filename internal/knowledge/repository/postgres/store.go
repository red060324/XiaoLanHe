package postgres

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/red060324/XiaoLanHe/internal/knowledge/entity"
	knowledgeuc "github.com/red060324/XiaoLanHe/internal/knowledge/usecase"
)

// Store implements knowledgeuc.TruthStore backed by PostgreSQL 17.
type Store struct {
	pool *pgxpool.Pool
}

func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

var _ knowledgeuc.TruthStore = (*Store)(nil)

func (s *Store) CreateOrGetDocument(
	ctx context.Context,
	doc knowledgeuc.TruthDocument,
	episodes []knowledgeuc.TruthEpisode,
) (knowledgeuc.TruthDocument, bool, bool, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return knowledgeuc.TruthDocument{}, false, false, fmt.Errorf("begin knowledge doc tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	existing, found, err := getDocumentBySourceKeyTx(ctx, tx, doc.SourceKey)
	if err != nil {
		return knowledgeuc.TruthDocument{}, false, false, err
	}
	if found {
		switch existing.Status {
		case knowledgeuc.DocStatusProcessed, knowledgeuc.DocStatusPending, knowledgeuc.DocStatusProcessing:
			if err := tx.Commit(ctx); err != nil {
				return knowledgeuc.TruthDocument{}, false, false, err
			}
			return existing, true, false, nil
		case knowledgeuc.DocStatusFailed:
			// Resume failed document: preserve already PROCESSED episodes, reset doc & failed episodes to PENDING.
			if _, err := tx.Exec(ctx, `
				UPDATE knowledge_documents
				SET status = $2, failure_code = '', updated_at = NOW()
				WHERE id = $1
			`, existing.ID, knowledgeuc.DocStatusPending); err != nil {
				return knowledgeuc.TruthDocument{}, false, false, fmt.Errorf("reset failed document: %w", err)
			}
			if _, err := tx.Exec(ctx, `
				UPDATE knowledge_document_episodes
				SET status = $2, error_message = '', updated_at = NOW()
				WHERE document_id = $1 AND status <> $3
			`, existing.ID, knowledgeuc.DocStatusPending, knowledgeuc.DocStatusProcessed); err != nil {
				return knowledgeuc.TruthDocument{}, false, false, fmt.Errorf("reset failed episodes: %w", err)
			}
			existing.Status = knowledgeuc.DocStatusPending
			existing.FailureCode = ""
			if err := tx.Commit(ctx); err != nil {
				return knowledgeuc.TruthDocument{}, false, false, err
			}
			return existing, false, true, nil
		}
	}

	if doc.Status == "" {
		doc.Status = knowledgeuc.DocStatusPending
	}
	doc.ChunksCount = len(episodes)

	err = tx.QueryRow(ctx, `
		INSERT INTO knowledge_documents (
			id, source_key, game_code, group_id, source_type, title, source_url,
			region_code, patch_version, content_sha256, content_text, content_length,
			chunks_count, status, track_id, failure_code
		) VALUES (
			$1, $2, $3, $4, $5, $6, $7,
			$8, $9, $10, $11, $12,
			$13, $14, $15, ''
		)
		RETURNING created_at, updated_at
	`,
		doc.ID, doc.SourceKey, doc.GameCode, doc.GroupID, doc.SourceType, doc.Title, doc.SourceURL,
		doc.RegionCode, doc.PatchVersion, doc.ContentSHA256, doc.ContentText, doc.ContentLength,
		doc.ChunksCount, doc.Status, doc.TrackID,
	).Scan(&doc.CreatedAt, &doc.UpdatedAt)
	if err != nil {
		return knowledgeuc.TruthDocument{}, false, false, fmt.Errorf("insert knowledge_documents: %w", err)
	}

	for _, ep := range episodes {
		epStatus := ep.Status
		if epStatus == "" {
			epStatus = knowledgeuc.DocStatusPending
		}
		tokens := ep.SearchTokens
		if tokens == nil {
			tokens = []string{}
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO knowledge_document_episodes (
				document_id, seq_index, heading_path, content, search_tokens, episode_uuid, status, error_message
			) VALUES ($1, $2, $3, $4, $5, $6, $7, '')
		`, doc.ID, ep.SeqIndex, ep.HeadingPath, ep.Content, tokens, ep.EpisodeUUID, epStatus); err != nil {
			return knowledgeuc.TruthDocument{}, false, false, fmt.Errorf("insert knowledge_document_episodes seq=%d: %w", ep.SeqIndex, err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return knowledgeuc.TruthDocument{}, false, false, fmt.Errorf("commit knowledge doc tx: %w", err)
	}
	return doc, false, true, nil
}

func getDocumentBySourceKeyTx(ctx context.Context, tx pgx.Tx, sourceKey string) (knowledgeuc.TruthDocument, bool, error) {
	var d knowledgeuc.TruthDocument
	err := tx.QueryRow(ctx, `
		SELECT id, source_key, game_code, group_id, source_type, title, source_url,
		       region_code, patch_version, content_sha256, content_text, content_length,
		       chunks_count, status, track_id, failure_code, created_at, updated_at
		FROM knowledge_documents
		WHERE source_key = $1
		FOR UPDATE
	`, sourceKey).Scan(
		&d.ID, &d.SourceKey, &d.GameCode, &d.GroupID, &d.SourceType, &d.Title, &d.SourceURL,
		&d.RegionCode, &d.PatchVersion, &d.ContentSHA256, &d.ContentText, &d.ContentLength,
		&d.ChunksCount, &d.Status, &d.TrackID, &d.FailureCode, &d.CreatedAt, &d.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return knowledgeuc.TruthDocument{}, false, nil
	}
	if err != nil {
		return knowledgeuc.TruthDocument{}, false, fmt.Errorf("select knowledge_documents by source_key: %w", err)
	}
	return d, true, nil
}

func (s *Store) GetDocumentByID(ctx context.Context, id string) (knowledgeuc.TruthDocument, error) {
	var d knowledgeuc.TruthDocument
	err := s.pool.QueryRow(ctx, `
		SELECT id, source_key, game_code, group_id, source_type, title, source_url,
		       region_code, patch_version, content_sha256, content_text, content_length,
		       chunks_count, status, track_id, failure_code, created_at, updated_at
		FROM knowledge_documents
		WHERE id = $1
	`, id).Scan(
		&d.ID, &d.SourceKey, &d.GameCode, &d.GroupID, &d.SourceType, &d.Title, &d.SourceURL,
		&d.RegionCode, &d.PatchVersion, &d.ContentSHA256, &d.ContentText, &d.ContentLength,
		&d.ChunksCount, &d.Status, &d.TrackID, &d.FailureCode, &d.CreatedAt, &d.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return knowledgeuc.TruthDocument{}, entity.ErrNotFound
	}
	if err != nil {
		return knowledgeuc.TruthDocument{}, fmt.Errorf("select knowledge_documents by id: %w", err)
	}
	return d, nil
}

func (s *Store) GetDocumentBySourceKey(ctx context.Context, sourceKey string) (knowledgeuc.TruthDocument, error) {
	var d knowledgeuc.TruthDocument
	err := s.pool.QueryRow(ctx, `
		SELECT id, source_key, game_code, group_id, source_type, title, source_url,
		       region_code, patch_version, content_sha256, content_text, content_length,
		       chunks_count, status, track_id, failure_code, created_at, updated_at
		FROM knowledge_documents
		WHERE source_key = $1
	`, sourceKey).Scan(
		&d.ID, &d.SourceKey, &d.GameCode, &d.GroupID, &d.SourceType, &d.Title, &d.SourceURL,
		&d.RegionCode, &d.PatchVersion, &d.ContentSHA256, &d.ContentText, &d.ContentLength,
		&d.ChunksCount, &d.Status, &d.TrackID, &d.FailureCode, &d.CreatedAt, &d.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return knowledgeuc.TruthDocument{}, entity.ErrNotFound
	}
	if err != nil {
		return knowledgeuc.TruthDocument{}, fmt.Errorf("select knowledge_documents by source_key: %w", err)
	}
	return d, nil
}

func listSortColumn(sortField string) string {
	switch sortField {
	case "createdAt":
		return "created_at"
	case "documentId":
		return "id"
	case "sourceKey":
		return "source_key"
	default:
		return "updated_at"
	}
}

func listSortDirection(dir string) string {
	if strings.EqualFold(dir, "asc") {
		return "ASC"
	}
	return "DESC"
}

func (s *Store) ListDocuments(ctx context.Context, in entity.ListInput) (entity.DocumentList, error) {
	statusFilter := strings.ToUpper(strings.TrimSpace(in.Status))
	var total int
	if statusFilter != "" {
		if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM knowledge_documents WHERE status = $1`, statusFilter).Scan(&total); err != nil {
			return entity.DocumentList{}, fmt.Errorf("count knowledge_documents: %w", err)
		}
	} else {
		if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM knowledge_documents`).Scan(&total); err != nil {
			return entity.DocumentList{}, fmt.Errorf("count knowledge_documents: %w", err)
		}
	}

	col := listSortColumn(in.SortField)
	dir := listSortDirection(in.SortDirection)
	offset := (in.Page - 1) * in.PageSize

	var (
		rows pgx.Rows
		err  error
	)
	if statusFilter != "" {
		rows, err = s.pool.Query(ctx, fmt.Sprintf(`
			SELECT id, source_key, status, title, source_type, game_code,
			       content_length, chunks_count, created_at, updated_at, failure_code, track_id
			FROM knowledge_documents
			WHERE status = $1
			ORDER BY %s %s, id ASC
			LIMIT $2 OFFSET $3
		`, col, dir), statusFilter, in.PageSize, offset)
	} else {
		rows, err = s.pool.Query(ctx, fmt.Sprintf(`
			SELECT id, source_key, status, title, source_type, game_code,
			       content_length, chunks_count, created_at, updated_at, failure_code, track_id
			FROM knowledge_documents
			ORDER BY %s %s, id ASC
			LIMIT $1 OFFSET $2
		`, col, dir), in.PageSize, offset)
	}
	if err != nil {
		return entity.DocumentList{}, fmt.Errorf("list knowledge_documents: %w", err)
	}
	defer rows.Close()

	items := make([]entity.Document, 0)
	for rows.Next() {
		var d entity.Document
		if err := rows.Scan(
			&d.DocumentID, &d.SourceKey, &d.Status, &d.Title, &d.SourceType, &d.GameCode,
			&d.ContentLength, &d.ChunksCount, &d.CreatedAt, &d.UpdatedAt, &d.FailureCode, &d.TrackID,
		); err != nil {
			return entity.DocumentList{}, fmt.Errorf("scan knowledge_documents: %w", err)
		}
		items = append(items, d)
	}
	if err := rows.Err(); err != nil {
		return entity.DocumentList{}, err
	}
	totalPages := 0
	if total > 0 && in.PageSize > 0 {
		totalPages = int(math.Ceil(float64(total) / float64(in.PageSize)))
	}
	return entity.DocumentList{
		Items:      items,
		Page:       in.Page,
		PageSize:   in.PageSize,
		TotalCount: total,
		TotalPages: totalPages,
	}, nil
}

func (s *Store) CountDocumentsByStatus(ctx context.Context) (map[string]int, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT UPPER(status), COUNT(*)
		FROM knowledge_documents
		GROUP BY UPPER(status)
	`)
	if err != nil {
		return nil, fmt.Errorf("count knowledge_documents by status: %w", err)
	}
	defer rows.Close()

	counts := make(map[string]int)
	for rows.Next() {
		var status string
		var n int
		if err := rows.Scan(&status, &n); err != nil {
			return nil, fmt.Errorf("scan knowledge_documents status count: %w", err)
		}
		key := strings.ToUpper(strings.TrimSpace(status))
		if key != "" {
			counts[key] = n
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return counts, nil
}

func (s *Store) GetTrack(ctx context.Context, trackID string) (entity.Track, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, source_key, status, title, source_type, game_code,
		       content_length, chunks_count, created_at, updated_at, failure_code, track_id
		FROM knowledge_documents
		WHERE track_id = $1
		ORDER BY created_at ASC, id ASC
	`, trackID)
	if err != nil {
		return entity.Track{}, fmt.Errorf("query knowledge track: %w", err)
	}
	defer rows.Close()

	docs := make([]entity.Document, 0)
	counts := make(map[string]int)
	for rows.Next() {
		var d entity.Document
		if err := rows.Scan(
			&d.DocumentID, &d.SourceKey, &d.Status, &d.Title, &d.SourceType, &d.GameCode,
			&d.ContentLength, &d.ChunksCount, &d.CreatedAt, &d.UpdatedAt, &d.FailureCode, &d.TrackID,
		); err != nil {
			return entity.Track{}, fmt.Errorf("scan knowledge track: %w", err)
		}
		d.Status = strings.ToUpper(strings.TrimSpace(d.Status))
		docs = append(docs, d)
		counts[d.Status]++
	}
	if err := rows.Err(); err != nil {
		return entity.Track{}, err
	}
	if len(docs) == 0 {
		return entity.Track{}, entity.ErrNotFound
	}
	return entity.Track{
		TrackID:      trackID,
		Documents:    docs,
		TotalCount:   len(docs),
		StatusCounts: counts,
	}, nil
}

func (s *Store) ListDocumentEpisodes(ctx context.Context, documentID string) ([]knowledgeuc.TruthEpisode, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, document_id, seq_index, heading_path, content, search_tokens,
		       episode_uuid, status, error_message, created_at, updated_at
		FROM knowledge_document_episodes
		WHERE document_id = $1
		ORDER BY seq_index ASC
	`, documentID)
	if err != nil {
		return nil, fmt.Errorf("list knowledge_document_episodes: %w", err)
	}
	defer rows.Close()

	var out []knowledgeuc.TruthEpisode
	for rows.Next() {
		var ep knowledgeuc.TruthEpisode
		if err := rows.Scan(
			&ep.ID, &ep.DocumentID, &ep.SeqIndex, &ep.HeadingPath, &ep.Content, &ep.SearchTokens,
			&ep.EpisodeUUID, &ep.Status, &ep.ErrorMessage, &ep.CreatedAt, &ep.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan knowledge_document_episodes: %w", err)
		}
		out = append(out, ep)
	}
	return out, rows.Err()
}

func (s *Store) MarkDocumentProcessing(ctx context.Context, documentID string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE knowledge_documents
		SET status = $2, failure_code = '', updated_at = NOW()
		WHERE id = $1
	`, documentID, knowledgeuc.DocStatusProcessing)
	return err
}

func (s *Store) UpdateEpisodeResult(ctx context.Context, episodeID int64, status, episodeUUID, errMsg string) error {
	status = strings.ToUpper(strings.TrimSpace(status))
	_, err := s.pool.Exec(ctx, `
		UPDATE knowledge_document_episodes
		SET status = $2, episode_uuid = $3, error_message = $4, updated_at = NOW()
		WHERE id = $1
	`, episodeID, status, strings.TrimSpace(episodeUUID), errMsg)
	return err
}

func (s *Store) FinalizeDocumentStatus(ctx context.Context, documentID, status, failureCode string) error {
	status = strings.ToUpper(strings.TrimSpace(status))
	_, err := s.pool.Exec(ctx, `
		UPDATE knowledge_documents
		SET status = $2, failure_code = $3, updated_at = NOW()
		WHERE id = $1
	`, documentID, status, strings.TrimSpace(failureCode))
	return err
}

func (s *Store) RecoverStaleProcessing(ctx context.Context) (int64, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("begin recover stale tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tag, err := tx.Exec(ctx, `
		UPDATE knowledge_documents
		SET status = $1, failure_code = 'interrupted_on_restart', updated_at = NOW()
		WHERE status IN ($2, $3)
	`, knowledgeuc.DocStatusFailed, knowledgeuc.DocStatusProcessing, knowledgeuc.DocStatusPending)
	if err != nil {
		return 0, fmt.Errorf("recover stale documents: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE knowledge_document_episodes e
		SET status = $1, error_message = 'interrupted_on_restart', updated_at = NOW()
		FROM knowledge_documents d
		WHERE e.document_id = d.id AND d.failure_code = 'interrupted_on_restart' AND e.status <> $2
	`, knowledgeuc.DocStatusFailed, knowledgeuc.DocStatusProcessed); err != nil {
		return 0, fmt.Errorf("recover stale episodes: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

func (s *Store) DeleteDocument(ctx context.Context, documentID string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM knowledge_documents WHERE id = $1`, documentID)
	if err != nil {
		return fmt.Errorf("delete knowledge_documents: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return entity.ErrNotFound
	}
	return nil
}

// buildExactSearchSQL constructs the parameterized GIN token-overlap + ILIKE exact-term query.
func buildExactSearchSQL(gameCode string, rawTerms []string) (string, int) {
	where := []string{"d.status = 'PROCESSED'", "e.status = 'PROCESSED'", "e.search_tokens && $1::text[]"}
	argIdx := 2
	if strings.TrimSpace(gameCode) != "" {
		where = append(where, fmt.Sprintf("d.game_code = $%d", argIdx))
		argIdx++
	}
	ilikeScoreParts := make([]string, 0, len(rawTerms))
	for range rawTerms {
		ilikeScoreParts = append(ilikeScoreParts, fmt.Sprintf("CASE WHEN e.content ILIKE $%d THEN 2.0 ELSE 0.0 END", argIdx))
		argIdx++
	}
	ilikeBonus := "0.0"
	if len(ilikeScoreParts) > 0 {
		ilikeBonus = "(" + strings.Join(ilikeScoreParts, " + ") + ")"
	}
	limitPlaceholder := fmt.Sprintf("$%d", argIdx)
	sql := fmt.Sprintf(`
		WITH scored AS (
			SELECT d.id AS document_id, e.id AS episode_id, e.episode_uuid, d.source_key, d.game_code, d.group_id,
			       d.title, d.patch_version, e.heading_path, e.content, d.updated_at, e.seq_index,
			       ((SELECT count(*)::double precision FROM unnest(e.search_tokens) t WHERE t = ANY($1::text[])) + %s) AS score
			FROM knowledge_document_episodes e
			JOIN knowledge_documents d ON d.id = e.document_id
			WHERE %s
		),
		ranked AS (
			SELECT *, ROW_NUMBER() OVER (PARTITION BY document_id ORDER BY score DESC, seq_index ASC) AS doc_rank
			FROM scored
		)
		SELECT document_id, episode_id, episode_uuid, source_key, game_code, group_id,
		       title, patch_version, heading_path, content, score
		FROM ranked
		ORDER BY (doc_rank <= 2) DESC, score DESC, doc_rank ASC, updated_at DESC, seq_index ASC
		LIMIT %s
	`, ilikeBonus, strings.Join(where, " AND "), limitPlaceholder)
	return sql, argIdx
}

func (s *Store) SearchEpisodesByTokens(
	ctx context.Context,
	gameCode string,
	tokens []string,
	rawTerms []string,
	limit int,
) ([]knowledgeuc.TruthEpisodeCandidate, error) {
	if len(tokens) == 0 || limit <= 0 {
		return nil, nil
	}
	gameCode = strings.ToLower(strings.TrimSpace(gameCode))
	cappedRaw := make([]string, 0, min(len(rawTerms), 6))
	for _, rt := range rawTerms {
		rt = strings.TrimSpace(rt)
		if rt == "" {
			continue
		}
		cappedRaw = append(cappedRaw, "%"+escapeILIKE(rt)+"%")
		if len(cappedRaw) >= 6 {
			break
		}
	}

	querySQL, _ := buildExactSearchSQL(gameCode, cappedRaw)
	args := make([]any, 0, 2+len(cappedRaw)+1)
	args = append(args, tokens)
	if gameCode != "" {
		args = append(args, gameCode)
	}
	for _, pattern := range cappedRaw {
		args = append(args, pattern)
	}
	args = append(args, limit)

	rows, err := s.pool.Query(ctx, querySQL, args...)
	if err != nil {
		return nil, fmt.Errorf("search knowledge_document_episodes: %w", err)
	}
	defer rows.Close()

	out := make([]knowledgeuc.TruthEpisodeCandidate, 0, limit)
	for rows.Next() {
		var c knowledgeuc.TruthEpisodeCandidate
		if err := rows.Scan(
			&c.DocumentID, &c.EpisodeID, &c.EpisodeUUID, &c.SourceKey, &c.GameCode, &c.GroupID,
			&c.Title, &c.PatchVersion, &c.HeadingPath, &c.Content, &c.Score,
		); err != nil {
			return nil, fmt.Errorf("scan search episode candidate: %w", err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func escapeILIKE(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}

func (s *Store) ResolveEpisodeSources(ctx context.Context, episodeUUIDs []string) (map[string]knowledgeuc.TruthEpisodeSource, error) {
	if len(episodeUUIDs) == 0 {
		return map[string]knowledgeuc.TruthEpisodeSource{}, nil
	}
	rows, err := s.pool.Query(ctx, `
		SELECT e.episode_uuid, d.id, d.source_key, d.game_code, d.patch_version, d.title
		FROM knowledge_document_episodes e
		JOIN knowledge_documents d ON d.id = e.document_id
		WHERE e.episode_uuid = ANY($1::text[])
	`, episodeUUIDs)
	if err != nil {
		return nil, fmt.Errorf("resolve episode sources: %w", err)
	}
	defer rows.Close()

	out := make(map[string]knowledgeuc.TruthEpisodeSource, len(episodeUUIDs))
	for rows.Next() {
		var src knowledgeuc.TruthEpisodeSource
		if err := rows.Scan(&src.EpisodeUUID, &src.DocumentID, &src.SourceKey, &src.GameCode, &src.PatchVersion, &src.Title); err != nil {
			return nil, fmt.Errorf("scan episode source: %w", err)
		}
		out[src.EpisodeUUID] = src
	}
	return out, rows.Err()
}

func (s *Store) ListActiveGroupIDs(ctx context.Context) ([]string, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT DISTINCT group_id
		FROM knowledge_documents
		WHERE status = $1 AND group_id <> ''
		ORDER BY group_id ASC
	`, knowledgeuc.DocStatusProcessed)
	if err != nil {
		return nil, fmt.Errorf("list active group_ids: %w", err)
	}
	defer rows.Close()

	var out []string
	for rows.Next() {
		var g string
		if err := rows.Scan(&g); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

func (s *Store) KnowledgeVersion(ctx context.Context) (string, error) {
	var (
		count        int64
		maxUpdatedUs int64
		xorHash      int64
	)
	err := s.pool.QueryRow(ctx, `
		SELECT COUNT(*)::bigint,
		       COALESCE((EXTRACT(EPOCH FROM MAX(updated_at)) * 1000000)::bigint, 0),
		       COALESCE(BIT_XOR(hashtextextended(concat(id, ':', content_sha256), 0)), 0)::bigint
		FROM knowledge_documents
		WHERE status = $1
	`, knowledgeuc.DocStatusProcessed).Scan(&count, &maxUpdatedUs, &xorHash)
	if err != nil {
		return "", fmt.Errorf("query knowledge version: %w", err)
	}
	return fmt.Sprintf("%d:%d:%016x", count, maxUpdatedUs, uint64(xorHash)), nil
}

var _ knowledgeuc.KnowledgeVersionProvider = (*Store)(nil)
