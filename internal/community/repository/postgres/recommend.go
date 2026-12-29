package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/red060324/XiaoLanHe/internal/community/entity"
	community "github.com/red060324/XiaoLanHe/internal/community/usecase"
)

func (s *Store) ListUserRecentEvents(ctx context.Context, userID int64, limit int) ([]community.UserEventRecord, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.pool.Query(ctx, `
		select e.post_id, e.event_type, e.created_at, coalesce(p.game_id, 0),
			coalesce(p.topics, '[]'::jsonb), p.embedding::text
		from community_event e
		join community_post p on p.id = e.post_id
		where e.user_id = $1 and p.status = 'published'
		order by e.created_at desc, e.id desc
		limit $2`, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	records := make([]community.UserEventRecord, 0, limit)
	for rows.Next() {
		var rec community.UserEventRecord
		var evType string
		var topicsRaw []byte
		var embText sql.NullString
		if err := rows.Scan(&rec.PostID, &evType, &rec.CreatedAt, &rec.GameID, &topicsRaw, &embText); err != nil {
			return nil, err
		}
		rec.EventType = entity.EventType(evType)
		if len(topicsRaw) > 0 {
			_ = json.Unmarshal(topicsRaw, &rec.Topics)
		}
		if embText.Valid && embText.String != "" {
			rec.Embedding = parsePGVector(embText.String)
		}
		records = append(records, rec)
	}
	return records, rows.Err()
}

func (s *Store) RecallSemanticPosts(
	ctx context.Context,
	viewerID int64,
	vector []float32,
	filter community.PostFilter,
	limit int,
) ([]community.SemanticCandidate, error) {
	vecLiteral := formatPGVector(vector)
	if vecLiteral == "" {
		return nil, nil
	}
	primaryExpr := `($4 <> '' and ` + primarySearchMatchSQL("$4") + `)`
	order := `p.embedding <=> $2::vector asc`
	if filter.Query != "" {
		order = `case when ` + primaryExpr + ` then 0 else 1 end asc, ` + order
	}
	rows, err := s.pool.Query(ctx, `select `+postColumns+`,
			greatest(0.0, 1.0 - (p.embedding <=> $2::vector)) as sim,
			`+primaryExpr+` as primary_match
		from community_post p
		join user_account u on u.id=p.author_id
		left join game g on g.id=p.game_id
		where p.status='published' and p.embedding is not null
			`+scopeSQL("$3", "$5", "$7")+publicSearchWhereSQL("$4")+`
		order by `+order+`
		limit $6`, viewerID, vecLiteral, filter.ChannelKey, filter.Query, filter.Topic, limit, filter.FeaturedOnly)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]community.SemanticCandidate, 0, limit)
	for rows.Next() {
		post, sim, primaryMatch, err := scanPostWithSim(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, community.SemanticCandidate{Post: post, Similarity: sim, PrimaryMatch: primaryMatch})
	}
	return out, rows.Err()
}

func (s *Store) RecallAffinityPosts(
	ctx context.Context,
	viewerID int64,
	gameIDs []int64,
	topics []string,
	filter community.PostFilter,
	limit int,
) ([]community.RecallCandidate, error) {
	if viewerID == 0 && len(gameIDs) == 0 && len(topics) == 0 {
		return nil, nil
	}
	primaryExpr := `($5 <> '' and ` + primarySearchMatchSQL("$5") + `)`
	order := `p.hot_score desc, p.created_at desc, p.id desc`
	if filter.Query != "" {
		order = `case when ` + primaryExpr + ` then 0 else 1 end asc, ` + order
	}
	rows, err := s.pool.Query(ctx, `select `+postColumns+`, `+primaryExpr+` as primary_match
		from community_post p
		join user_account u on u.id=p.author_id
		left join game g on g.id=p.game_id
		where p.status='published'
			and (
				(cardinality($2::bigint[]) > 0 and exists(select from community_post_channel m where m.post_id=p.id and m.game_id=any($2::bigint[])))
				or exists(select from jsonb_array_elements_text(p.topics) t where lower(t)=any($3::text[]))
				or exists(select from community_membership m join community_following f using(key) join community_channel c using(key) where c.enabled and m.post_id=p.id and f.user_id=$1)
			)
			`+scopeSQL("$4", "$6", "$8")+publicSearchWhereSQL("$5")+`
		order by `+order+`
		limit $7`, viewerID, gameIDs, topics, filter.ChannelKey, filter.Query, filter.Topic, limit, filter.FeaturedOnly)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanRecallCandidates(rows, limit)
}

func (s *Store) RecallExplorePosts(
	ctx context.Context,
	viewerID int64,
	filter community.PostFilter,
	limit int,
) ([]community.RecallCandidate, error) {
	primaryExpr := `($3 <> '' and ` + primarySearchMatchSQL("$3") + `)`
	order := `p.is_pinned desc, p.is_featured desc, p.hot_score desc, p.created_at desc, p.id desc`
	if filter.Query != "" {
		order = `p.is_pinned desc, case when ` + primaryExpr + ` then 0 else 1 end asc, p.is_featured desc, p.hot_score desc, p.created_at desc, p.id desc`
	}
	rows, err := s.pool.Query(ctx, `select `+postColumns+`, `+primaryExpr+` as primary_match
		from community_post p
		join user_account u on u.id=p.author_id
		left join game g on g.id=p.game_id
		where p.status='published'
			`+scopeSQL("$2", "$4", "$6")+publicSearchWhereSQL("$3")+`
		order by `+order+`
		limit $5`, viewerID, filter.ChannelKey, filter.Query, filter.Topic, limit, filter.FeaturedOnly)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanRecallCandidates(rows, limit)
}

func (s *Store) GetPostForEmbedding(ctx context.Context, postID int64) (string, error) {
	var title, content string
	var topicsRaw []byte
	var gameName sql.NullString
	err := s.pool.QueryRow(ctx, `
		select p.title, p.content, coalesce(p.topics,'[]'::jsonb), g.name
		from community_post p
		left join game g on g.id=p.game_id
		where p.id=$1 and p.status<>'deleted'`, postID).Scan(&title, &content, &topicsRaw, &gameName)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", community.ErrNotFound
	}
	if err != nil {
		return "", err
	}
	var topics []string
	if len(topicsRaw) > 0 {
		_ = json.Unmarshal(topicsRaw, &topics)
	}
	runes := []rune(strings.TrimSpace(content))
	if len(runes) > 800 {
		runes = runes[:800]
	}
	var b strings.Builder
	b.WriteString(strings.TrimSpace(title))
	if gameName.Valid && strings.TrimSpace(gameName.String) != "" {
		b.WriteString(" | 游戏: ")
		b.WriteString(strings.TrimSpace(gameName.String))
	}
	if len(topics) > 0 {
		b.WriteString(" | 话题: ")
		b.WriteString(strings.Join(topics, ", "))
	}
	b.WriteString("\n")
	b.WriteString(string(runes))
	return b.String(), nil
}

func (s *Store) UpdatePostEmbedding(ctx context.Context, postID int64, vec []float32) error {
	literal := formatPGVector(vec)
	if literal == "" {
		return nil
	}
	_, err := s.pool.Exec(ctx, `update community_post set embedding=$2::vector where id=$1`, postID, literal)
	return err
}

func scanRecallCandidates(rows pgx.Rows, capHint int) ([]community.RecallCandidate, error) {
	items := make([]community.RecallCandidate, 0, capHint)
	for rows.Next() {
		post, primaryMatch, err := scanPostWithPrimary(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, community.RecallCandidate{Post: post, PrimaryMatch: primaryMatch})
	}
	return items, rows.Err()
}

func scanPostWithPrimary(row scanner) (entity.Post, bool, error) {
	var post entity.Post
	var gameID *int64
	var gameSlug, gameName *string
	var topicsRaw []byte
	var origin string
	var sourcePublishedAt sql.NullString
	var status string
	var like, helpful, funny int64
	var viewerLike, viewerHelpful, viewerFunny bool
	var primaryMatch bool
	err := row.Scan(
		&post.ID, &post.Author.ID, &post.Author.Username, &post.Author.DisplayName,
		&gameID, &gameSlug, &gameName,
		&post.Title, &post.Summary, &post.Content, &topicsRaw,
		&origin, &post.SourceName, &post.SourceURL, &sourcePublishedAt,
		&status, &post.CreatedAt, &post.UpdatedAt,
		&post.ViewCount, &post.CommentCount, &post.BookmarkCount, &post.IsPinned, &post.IsFeatured, &post.HotScore,
		&like, &helpful, &funny, &viewerLike, &viewerHelpful, &viewerFunny, &post.ViewerBookmarked, &post.Channels,
		&primaryMatch,
	)
	if err != nil {
		return entity.Post{}, false, err
	}
	populatePostExtras(&post, topicsRaw, origin, sourcePublishedAt, status, gameID, gameSlug, gameName, like, helpful, funny, viewerLike, viewerHelpful, viewerFunny)
	return post, primaryMatch, nil
}

func scanPostWithSim(row scanner) (entity.Post, float64, bool, error) {
	var post entity.Post
	var gameID *int64
	var gameSlug, gameName *string
	var topicsRaw []byte
	var origin string
	var sourcePublishedAt sql.NullString
	var status string
	var like, helpful, funny int64
	var viewerLike, viewerHelpful, viewerFunny bool
	var sim float64
	var primaryMatch bool
	err := row.Scan(
		&post.ID, &post.Author.ID, &post.Author.Username, &post.Author.DisplayName,
		&gameID, &gameSlug, &gameName,
		&post.Title, &post.Summary, &post.Content, &topicsRaw,
		&origin, &post.SourceName, &post.SourceURL, &sourcePublishedAt,
		&status, &post.CreatedAt, &post.UpdatedAt,
		&post.ViewCount, &post.CommentCount, &post.BookmarkCount, &post.IsPinned, &post.IsFeatured, &post.HotScore,
		&like, &helpful, &funny, &viewerLike, &viewerHelpful, &viewerFunny, &post.ViewerBookmarked, &post.Channels,
		&sim, &primaryMatch,
	)
	if err != nil {
		return entity.Post{}, 0, false, err
	}
	populatePostExtras(&post, topicsRaw, origin, sourcePublishedAt, status, gameID, gameSlug, gameName, like, helpful, funny, viewerLike, viewerHelpful, viewerFunny)
	return post, sim, primaryMatch, nil
}

func populatePostExtras(
	post *entity.Post,
	topicsRaw []byte,
	origin string,
	sourcePublishedAt sql.NullString,
	status string,
	gameID *int64,
	gameSlug, gameName *string,
	like, helpful, funny int64,
	viewerLike, viewerHelpful, viewerFunny bool,
) {
	if len(topicsRaw) > 0 {
		_ = json.Unmarshal(topicsRaw, &post.Topics)
	}
	if origin == "" {
		post.ContentOrigin = entity.OriginOriginal
	} else {
		post.ContentOrigin = entity.ContentOrigin(origin)
	}
	if sourcePublishedAt.Valid && strings.TrimSpace(sourcePublishedAt.String) != "" {
		v := strings.TrimSpace(sourcePublishedAt.String)
		post.SourcePublishedAt = &v
	}
	post.Status = entity.Status(status)
	if gameID != nil {
		post.Game = &entity.Game{ID: *gameID, Slug: *gameSlug, Name: *gameName}
	}
	post.Reactions = newReactionSummary(like, helpful, funny, viewerLike, viewerHelpful, viewerFunny)
}

func formatPGVector(vec []float32) string {
	if len(vec) == 0 {
		return ""
	}
	var b strings.Builder
	b.Grow(len(vec) * 10)
	b.WriteByte('[')
	for i, v := range vec {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(strconv.FormatFloat(float64(v), 'f', 6, 32))
	}
	b.WriteByte(']')
	return b.String()
}

func parsePGVector(text string) []float32 {
	trimmed := strings.TrimSpace(text)
	trimmed = strings.TrimPrefix(trimmed, "[")
	trimmed = strings.TrimSuffix(trimmed, "]")
	if trimmed == "" {
		return nil
	}
	parts := strings.Split(trimmed, ",")
	out := make([]float32, 0, len(parts))
	for _, p := range parts {
		v, err := strconv.ParseFloat(strings.TrimSpace(p), 32)
		if err != nil {
			return nil
		}
		out = append(out, float32(v))
	}
	return out
}
