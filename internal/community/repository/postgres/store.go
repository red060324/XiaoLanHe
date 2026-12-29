package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/red060324/XiaoLanHe/internal/community/entity"
	community "github.com/red060324/XiaoLanHe/internal/community/usecase"
)

type Store struct{ pool *pgxpool.Pool }

func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

const postColumns = `
	p.id,p.author_id,u.user_name,coalesce(u.display_name,''),p.game_id,g.slug,g.name,
	p.title,p.summary,p.content,coalesce(p.topics,'[]'::jsonb),
	p.content_origin,p.source_name,p.source_url,to_char(p.source_published_at,'YYYY-MM-DD'),
	p.status,p.created_at,p.updated_at,
	p.view_count,p.comment_count,p.bookmark_count,p.is_pinned,p.is_featured,p.hot_score,
	p.like_count,p.helpful_count,p.funny_count,
	exists(select 1 from community_reaction r where r.post_id=p.id and r.user_id=$1 and r.reaction_type='like'),
	exists(select 1 from community_reaction r where r.post_id=p.id and r.user_id=$1 and r.reaction_type='helpful'),
	exists(select 1 from community_reaction r where r.post_id=p.id and r.user_id=$1 and r.reaction_type='funny'),
	exists(select 1 from community_bookmark b where b.post_id=p.id and b.user_id=$1),
    coalesce((
      select jsonb_agg(jsonb_build_object(
        'key',coalesce('game:'||m.game_id,'official:'||m.official_channel_id),
        'kind',case when m.game_id is not null then 'game' else 'official' end,
        'name',coalesce(cg.name,oc.name),'iconUrl',coalesce(cg.cover_url,oc.icon_url),
        'enabled',coalesce(cg.status='active',oc.enabled),
        'followed',exists(select from community_channel_follow f where f.user_id=$1
                          and (f.game_id=m.game_id or f.official_channel_id=m.official_channel_id))
      ) order by m.position)
      from community_post_channel m
      left join game cg on cg.id=m.game_id
      left join official_channel oc on oc.id=m.official_channel_id
      where m.post_id=p.id
    ),'[]'::jsonb)`

const hotScoreExpr = `(
	1.0
	+ 1.0 * like_count
	+ 2.0 * helpful_count
	+ 1.5 * funny_count
	+ 3.0 * comment_count
	+ 2.5 * bookmark_count
	+ 0.05 * view_count
) / power(greatest(extract(epoch from (now() - created_at)) / 3600.0, 0.0) + 2.0, 1.5)`

// primarySearchMatchSQL matches title or linked game name/slug/aliases via strpos
// so literal '%' and '_' never act as SQL LIKE wildcards.
func primarySearchMatchSQL(qParam string) string {
	return strings.ReplaceAll(`(
		strpos(lower(p.title), lower(@q)) > 0
		or (g.id is not null and (
			strpos(lower(g.name), lower(@q)) > 0
			or strpos(lower(g.slug), lower(@q)) > 0
			or exists(select 1 from jsonb_array_elements_text(coalesce(g.aliases, '[]'::jsonb)) a where strpos(lower(a), lower(@q)) > 0)
		))
		or exists(
			select 1 from community_post_channel sm
			join game sg on sg.id = sm.game_id
			where sm.post_id = p.id and (
				strpos(lower(sg.name), lower(@q)) > 0
				or strpos(lower(sg.slug), lower(@q)) > 0
				or exists(select 1 from jsonb_array_elements_text(coalesce(sg.aliases, '[]'::jsonb)) a where strpos(lower(a), lower(@q)) > 0)
			)
		)
	)`, "@q", qParam)
}

func bodySearchMatchSQL(qParam string) string {
	return strings.ReplaceAll(`(strpos(lower(p.summary), lower(@q)) > 0 or strpos(lower(p.content), lower(@q)) > 0)`, "@q", qParam)
}

func publicSearchWhereSQL(qParam string) string {
	return ` and (` + qParam + `='' or ` + primarySearchMatchSQL(qParam) + ` or ` + bodySearchMatchSQL(qParam) + `)`
}

func (s *Store) ListPosts(ctx context.Context, filter community.PostFilter) ([]entity.Post, error) {
	if filter.ChannelKey == "" && filter.GameID > 0 {
		filter.ChannelKey = entity.GameKey(filter.GameID)
	}
	joins := ""
	order := "p.is_pinned desc,p.created_at desc,p.id desc"
	paging := "offset $6 limit $7"
	useCursor := !filter.Bookmarked && filter.Sort != entity.SortHot && filter.Sort != entity.SortFeatured && filter.Query == ""
	args := []any{filter.ViewerID, filter.ChannelKey, filter.Topic, filter.FeaturedOnly || filter.Sort == entity.SortFeatured, filter.Query}
	switch {
	case filter.Bookmarked:
		joins = " join community_bookmark bm on bm.post_id=p.id and bm.user_id=$1 "
		order = "bm.created_at desc,bm.id desc"
	case filter.Sort == entity.SortHot:
		order = "p.is_pinned desc,p.hot_score desc,p.created_at desc,p.id desc"
	}
	if filter.Query != "" {
		primaryOrder := "case when " + primarySearchMatchSQL("$5") + " then 0 else 1 end asc"
		switch {
		case filter.Bookmarked:
			order = primaryOrder + ", bm.created_at desc, bm.id desc"
		case filter.Sort == entity.SortHot:
			order = "p.is_pinned desc, " + primaryOrder + ", p.hot_score desc, p.created_at desc, p.id desc"
		default:
			order = "p.is_pinned desc, " + primaryOrder + ", p.created_at desc, p.id desc"
		}
	}
	querySQL := `select ` + postColumns + ` from community_post p join user_account u on u.id=p.author_id
 left join game g on g.id=p.game_id` + joins + ` where p.status='published'` + scopeSQL("$2", "$3", "$4") +
		publicSearchWhereSQL("$5")
	if useCursor {
		paging = "limit $7"
		querySQL += ` and ($6::bigint=0 or (p.is_pinned,p.created_at,p.id)<(coalesce((select is_pinned from community_post where id=$6),false),$8,$6))`
		args = append(args, filter.Cursor.ID, filter.Limit, filter.Cursor.CreatedAt)
	} else {
		args = append(args, filter.Offset, filter.Limit)
	}
	rows, err := s.pool.Query(ctx, querySQL+" order by "+order+" "+paging, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanPosts(rows, filter.Limit)
}

func (s *Store) AdminListPosts(ctx context.Context, filter community.AdminPostFilter) ([]entity.Post, error) {
	adminPrimary := `(` + primarySearchMatchSQL("$5") + ` or strpos(lower(p.source_name), lower($5)) > 0)`
	whereSQL := `
		where p.status <> 'deleted'
		and ($2 = '' or p.status = $2)
		and ($3 = '' or p.content_origin = $3)
		and ($4 = '' or exists(select 1 from community_membership m where m.post_id=p.id and m.key=$4))
		and ($5 = '' or ($6::bigint > 0 and p.id = $6::bigint) or ` + adminPrimary + ` or ` + bodySearchMatchSQL("$5") + `)`

	args := []any{int64(0), string(filter.Status), string(filter.ContentOrigin), filter.ChannelKey, filter.Query, filter.ExactID}
	var order, paging string
	if filter.Query != "" {
		order = `case when $6::bigint > 0 and p.id = $6::bigint then 0 when ` + adminPrimary + ` then 1 else 2 end asc, p.created_at desc, p.id desc`
		paging = `offset $7 limit $8`
		args = append(args, filter.Offset, filter.Limit)
	} else {
		whereSQL += ` and ($7::bigint = 0 or (p.created_at, p.id) < ($9, $7::bigint))`
		order = `p.created_at desc, p.id desc`
		paging = `limit $8`
		args = append(args, filter.Cursor.ID, filter.Limit, filter.Cursor.CreatedAt)
	}
	querySQL := `select ` + postColumns + ` from community_post p join user_account u on u.id=p.author_id
		left join game g on g.id=p.game_id ` + whereSQL + ` order by ` + order + ` ` + paging
	rows, err := s.pool.Query(ctx, querySQL, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanPosts(rows, filter.Limit)
}

func (s *Store) AdminUpdatePost(ctx context.Context, id int64, update entity.AdminPostUpdate) (entity.Post, error) {
	topicsJSON, err := marshalTopics(update.Topics)
	if err != nil {
		return entity.Post{}, err
	}
	var pubDate any
	if update.Attribution.SourcePublishedAt != nil {
		pubDate = *update.Attribution.SourcePublishedAt
	}
	tag, err := s.pool.Exec(ctx, `
		update community_post
		set title=$2,
			summary=$3,
			topics=$4::jsonb,
			content_origin=$5,
			source_name=$6,
			source_url=$7,
			source_published_at=$8::date,
			status=$9,
			updated_at=now()
		where id=$1 and status<>'deleted'`,
		id,
		update.Title,
		update.Summary,
		topicsJSON,
		string(update.Attribution.ContentOrigin),
		update.Attribution.SourceName,
		update.Attribution.SourceURL,
		pubDate,
		string(update.Status),
	)
	if err != nil {
		return entity.Post{}, err
	}
	if tag.RowsAffected() == 0 {
		return entity.Post{}, community.ErrNotFound
	}
	return s.GetPost(ctx, id, 0, true)
}

func (s *Store) ListImportDedupKeys(ctx context.Context, gameID int64) (map[string]bool, map[string]bool, error) {
	refs := make(map[string]bool)
	refRows, err := s.pool.Query(ctx, `select source_ref from community_post where source_ref <> '' and status <> 'deleted'`)
	if err != nil {
		return nil, nil, err
	}
	defer refRows.Close()
	for refRows.Next() {
		var ref string
		if scanErr := refRows.Scan(&ref); scanErr != nil {
			return nil, nil, scanErr
		}
		refs[ref] = true
	}
	if err := refRows.Err(); err != nil {
		return nil, nil, err
	}

	titles := make(map[string]bool)
	titleRows, err := s.pool.Query(ctx, `
		select lower(btrim(p.title))
		from community_post p
		where p.status <> 'deleted'
			and (p.game_id = $1 or exists(select 1 from community_post_channel m where m.post_id = p.id and m.game_id = $1))`, gameID)
	if err != nil {
		return nil, nil, err
	}
	defer titleRows.Close()
	for titleRows.Next() {
		var title string
		if scanErr := titleRows.Scan(&title); scanErr != nil {
			return nil, nil, scanErr
		}
		titles[title] = true
	}
	if err := titleRows.Err(); err != nil {
		return nil, nil, err
	}
	return refs, titles, nil
}

func (s *Store) CreateImportedPost(ctx context.Context, authorID int64, draft entity.PostDraft, meta entity.ImportPostMeta) (entity.Post, error) {
	normalizedDraft, err := draft.Normalize()
	if err != nil {
		return entity.Post{}, community.ErrInvalidInput
	}
	normalizedMeta, err := meta.Normalize()
	if err != nil {
		return entity.Post{}, community.ErrInvalidInput
	}
	topicsJSON, err := marshalTopics(normalizedDraft.Topics)
	if err != nil {
		return entity.Post{}, err
	}
	var pubDate any
	if normalizedMeta.Attribution.SourcePublishedAt != nil {
		pubDate = *normalizedMeta.Attribution.SourcePublishedAt
	}
	var id int64
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `
			insert into community_post(
				author_id,game_id,title,summary,content,topics,
				content_origin,source_name,source_url,source_published_at,source_ref,
				status,hot_score
			) values (
				$1,nullif($2::bigint,0),$3,$4,$5,$6::jsonb,
				$7,$8,$9,$10::date,$11,
				$12, 1.0 / power(2.0, 1.5)
			) returning id`,
			authorID,
			normalizedDraft.GameID,
			normalizedDraft.Title,
			normalizedMeta.Summary,
			normalizedDraft.Content,
			topicsJSON,
			string(normalizedMeta.Attribution.ContentOrigin),
			normalizedMeta.Attribution.SourceName,
			normalizedMeta.Attribution.SourceURL,
			pubDate,
			normalizedMeta.SourceRef,
			string(normalizedMeta.Status),
		).Scan(&id); err != nil {
			var pe *pgconn.PgError
			if errors.As(err, &pe) && pe.Code == "23505" {
				return community.ErrConflict
			}
			return err
		}
		keys := normalizedDraft.ChannelKeys
		if keys == nil && normalizedDraft.GameID > 0 {
			keys = []string{entity.GameKey(normalizedDraft.GameID)}
		}
		if err := replaceChannels(ctx, tx, id, keys); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `insert into community_event(user_id,post_id,event_type,weight) values ($1,$2,'create_post',4.0)`, authorID, id)
		return err
	})
	if err != nil {
		return entity.Post{}, err
	}
	return s.GetPost(ctx, id, authorID, true)
}

func (s *Store) GetPost(ctx context.Context, id, viewerID int64, includeNonPublic bool) (entity.Post, error) {
	row := s.pool.QueryRow(ctx, `select `+postColumns+`
		from community_post p
		join user_account u on u.id=p.author_id
		left join game g on g.id=p.game_id
		where p.id=$2 and p.status<>'deleted' and ($3 or p.status='published')`, viewerID, id, includeNonPublic)
	post, err := scanPost(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return entity.Post{}, community.ErrNotFound
	}
	return post, err
}

func (s *Store) CreatePost(ctx context.Context, authorID int64, draft entity.PostDraft) (entity.Post, error) {
	topicsJSON, err := marshalTopics(draft.Topics)
	if err != nil {
		return entity.Post{}, err
	}
	var id int64
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `
			insert into community_post(author_id,game_id,title,content,topics,hot_score)
			values ($1,nullif($2::bigint,0),$3,$4,$5::jsonb, 1.0 / power(2.0, 1.5)) returning id`,
			authorID, draft.GameID, draft.Title, draft.Content, topicsJSON).Scan(&id); err != nil {
			return err
		}
		keys := draft.ChannelKeys
		if keys == nil && draft.GameID > 0 {
			keys = []string{entity.GameKey(draft.GameID)}
		}
		if err := replaceChannels(ctx, tx, id, keys); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `insert into community_event(user_id,post_id,event_type,weight) values ($1,$2,'create_post',4.0)`, authorID, id)
		return err
	})
	if err != nil {
		return entity.Post{}, err
	}
	return s.GetPost(ctx, id, authorID, true)
}

func (s *Store) UpdatePost(ctx context.Context, id, viewerID int64, draft entity.PostDraft) (entity.Post, error) {
	topicsJSON, err := marshalTopics(draft.Topics)
	if err != nil {
		return entity.Post{}, err
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var oldGame int64
		err := tx.QueryRow(ctx, `select coalesce(game_id,0) from community_post where id=$1 and author_id=$2 and status<>'deleted' for update`, id, viewerID).Scan(&oldGame)
		if errors.Is(err, pgx.ErrNoRows) {
			return community.ErrNotFound
		}
		if err != nil {
			return err
		}
		keys := draft.ChannelKeys
		if keys == nil {
			if (!draft.GameSpecified && draft.GameID == 0) || draft.GameID == oldGame {
				draft.GameID = oldGame
			} else {
				var protected bool
				if err = tx.QueryRow(ctx, `select exists(select from community_post_channel where post_id=$1 and (position=2 or official_channel_id is not null))`, id).Scan(&protected); err != nil {
					return err
				}
				if protected {
					return community.ErrConflict
				}
				keys = []string{}
				if draft.GameID > 0 {
					keys = append(keys, entity.GameKey(draft.GameID))
				}
			}
		}
		if keys != nil {
			// Editing body text must not re-enroll the post in a retired channel.
			var unchanged bool
			if err = tx.QueryRow(ctx, `select array(select key from community_membership where post_id=$1 order by position)=$2::text[]`, id, keys).Scan(&unchanged); err != nil {
				return err
			}
			if !unchanged {
				if err = replaceChannels(ctx, tx, id, keys); err != nil {
					return err
				}
			}
		}
		_, err = tx.Exec(ctx, `update community_post set game_id=nullif($2::bigint,0),title=$3,content=$4,topics=$5::jsonb,updated_at=now() where id=$1`, id, draft.GameID, draft.Title, draft.Content, topicsJSON)
		return err
	})
	if err != nil {
		return entity.Post{}, err
	}
	return s.GetPost(ctx, id, viewerID, true)
}

func (s *Store) DeletePost(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx, `update community_post set status='deleted',deleted_at=now(),updated_at=now() where id=$1 and status<>'deleted'`, id)
	if err == nil && tag.RowsAffected() == 0 {
		return community.ErrNotFound
	}
	return err
}

func (s *Store) ModeratePost(ctx context.Context, id int64, status entity.Status) (entity.Post, error) {
	tag, err := s.pool.Exec(ctx, `update community_post set status=$2,updated_at=now() where id=$1 and status<>'deleted'`, id, status)
	if err != nil {
		return entity.Post{}, err
	}
	if tag.RowsAffected() == 0 {
		return entity.Post{}, community.ErrNotFound
	}
	return s.GetPost(ctx, id, 0, true)
}

func (s *Store) SetPostFlags(ctx context.Context, postID int64, flags entity.PostFlags) (entity.Post, error) {
	tag, err := s.pool.Exec(ctx, `
		update community_post
		set is_pinned = coalesce($2, is_pinned),
			is_featured = coalesce($3, is_featured),
			updated_at = now()
		where id=$1 and status<>'deleted'`, postID, flags.IsPinned, flags.IsFeatured)
	if err != nil {
		return entity.Post{}, err
	}
	if tag.RowsAffected() == 0 {
		return entity.Post{}, community.ErrNotFound
	}
	return s.GetPost(ctx, postID, 0, true)
}

func (s *Store) IncrementView(ctx context.Context, postID, viewerID int64) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			update community_post
			set view_count = view_count + 1,
				hot_score = `+hotScoreExpr+`
			where id=$1 and status='published'`, postID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return community.ErrNotFound
		}
		if viewerID > 0 {
			_, err = tx.Exec(ctx, `insert into community_event(user_id,post_id,event_type,weight) values ($1,$2,'view',0.5)`, viewerID, postID)
			return err
		}
		return nil
	})
}

func (s *Store) SetBookmark(ctx context.Context, postID, userID int64, active bool) (entity.BookmarkResult, error) {
	var count int64
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := lockPublishedPost(ctx, tx, postID); err != nil {
			return err
		}
		if active {
			tag, err := tx.Exec(ctx, `insert into community_bookmark(post_id,user_id) values ($1,$2) on conflict do nothing`, postID, userID)
			if err != nil {
				return err
			}
			if tag.RowsAffected() > 0 {
				if _, err := tx.Exec(ctx, `insert into community_event(user_id,post_id,event_type,weight) values ($1,$2,'bookmark',3.0)`, userID, postID); err != nil {
					return err
				}
			}
		} else {
			if _, err := tx.Exec(ctx, `delete from community_bookmark where post_id=$1 and user_id=$2`, postID, userID); err != nil {
				return err
			}
		}
		if err := refreshPostCountersTx(ctx, tx, postID); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `select bookmark_count from community_post where id=$1`, postID).Scan(&count)
	})
	if err != nil {
		return entity.BookmarkResult{}, err
	}
	return entity.BookmarkResult{Bookmarked: active, BookmarkCount: count}, nil
}

// ListComments returns paginated Level-1 root comments with top-3 Level-2 replies embedded (zero N+1).
func (s *Store) ListComments(ctx context.Context, filter community.CommentFilter) ([]entity.Comment, error) {
	rows, err := s.pool.Query(ctx, `
		select p.id,c.id,c.post_id,c.root_id,c.reply_to_comment_id,c.reply_to_user_id,
			ru.user_name,ru.display_name,
			c.author_id,u.user_name,u.display_name,c.content,c.status,c.created_at,c.updated_at
		from community_post p
		left join community_comment c on c.post_id=p.id and c.status='published' and c.root_id is null
			and ($2::bigint=0 or (c.created_at,c.id)>($3,$2))
		left join user_account u on u.id=c.author_id
		left join user_account ru on ru.id=c.reply_to_user_id
		where p.id=$1 and p.status='published'
		order by c.created_at,c.id limit $4`, filter.PostID, filter.Cursor.ID, filter.Cursor.CreatedAt, filter.Limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]entity.Comment, 0, filter.Limit)
	parentFound := false
	for rows.Next() {
		var parentID int64
		item, present, err := scanNullableComment(rows, &parentID)
		if err != nil {
			return nil, err
		}
		parentFound = true
		if present {
			items = append(items, item)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if !parentFound {
		return nil, community.ErrNotFound
	}
	if len(items) == 0 {
		return items, nil
	}
	if err := s.attachReplyPreviews(ctx, items); err != nil {
		return nil, err
	}
	return items, nil
}

func (s *Store) attachReplyPreviews(ctx context.Context, roots []entity.Comment) error {
	rootIDs := make([]int64, len(roots))
	indexByID := make(map[int64]int, len(roots))
	for i, c := range roots {
		rootIDs[i] = c.ID
		indexByID[c.ID] = i
	}

	// Batch count all L2 replies per root_id.
	countRows, err := s.pool.Query(ctx, `
		select root_id, count(*) from community_comment
		where root_id = any($1) and status='published'
		group by root_id`, rootIDs)
	if err != nil {
		return err
	}
	defer countRows.Close()
	for countRows.Next() {
		var rid, cnt int64
		if err := countRows.Scan(&rid, &cnt); err != nil {
			return err
		}
		if idx, ok := indexByID[rid]; ok {
			roots[idx].ReplyCount = cnt
		}
	}
	if err := countRows.Err(); err != nil {
		return err
	}

	// Batch fetch top-3 L2 replies per root_id in chronological order.
	replyRows, err := s.pool.Query(ctx, `
		with ranked as (
			select c.id,c.post_id,c.root_id,c.reply_to_comment_id,c.reply_to_user_id,
				ru.user_name as reply_user_name, coalesce(ru.display_name,'') as reply_display_name,
				c.author_id,u.user_name,coalesce(u.display_name,'') as author_display_name,
				c.content,c.status,c.created_at,c.updated_at,
				row_number() over (partition by c.root_id order by c.created_at asc, c.id asc) as rn
			from community_comment c
			join user_account u on u.id=c.author_id
			left join user_account ru on ru.id=c.reply_to_user_id
			where c.root_id = any($1) and c.status='published'
		)
		select id,post_id,root_id,reply_to_comment_id,reply_to_user_id,
			reply_user_name,reply_display_name,
			author_id,user_name,author_display_name,content,status,created_at,updated_at
		from ranked where rn <= 3
		order by root_id asc, created_at asc, id asc`, rootIDs)
	if err != nil {
		return err
	}
	defer replyRows.Close()
	for replyRows.Next() {
		reply, err := scanComment(replyRows)
		if err != nil {
			return err
		}
		if idx, ok := indexByID[reply.RootID]; ok {
			roots[idx].Replies = append(roots[idx].Replies, reply)
		}
	}
	return replyRows.Err()
}

func (s *Store) ListReplies(ctx context.Context, postID, rootID int64, cursor community.Cursor, limit int) ([]entity.Comment, error) {
	var visible int
	err := s.pool.QueryRow(ctx, `
		select 1
		from community_post p
		join community_comment r on r.id=$2 and r.post_id=p.id
		where p.id=$1 and p.status='published' and r.status='published' and r.root_id is null`,
		postID, rootID).Scan(&visible)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, community.ErrNotFound
	}
	if err != nil {
		return nil, err
	}

	rows, err := s.pool.Query(ctx, `
		select c.id,c.post_id,c.root_id,c.reply_to_comment_id,c.reply_to_user_id,
			ru.user_name,coalesce(ru.display_name,''),
			c.author_id,u.user_name,coalesce(u.display_name,''),c.content,c.status,c.created_at,c.updated_at
		from community_comment c
		join community_post p on p.id=c.post_id and p.status='published'
		join user_account u on u.id=c.author_id
		left join user_account ru on ru.id=c.reply_to_user_id
		where c.post_id=$1 and c.root_id=$2 and c.status='published'
			and ($3::bigint=0 or (c.created_at,c.id)>($4,$3))
		order by c.created_at asc, c.id asc limit $5`, postID, rootID, cursor.ID, cursor.CreatedAt, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]entity.Comment, 0, limit)
	for rows.Next() {
		item, err := scanComment(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) GetComment(ctx context.Context, id int64, includeNonPublic bool) (entity.Comment, error) {
	row := s.pool.QueryRow(ctx, `
		select c.id,c.post_id,c.root_id,c.reply_to_comment_id,c.reply_to_user_id,
			ru.user_name,coalesce(ru.display_name,''),
			c.author_id,u.user_name,coalesce(u.display_name,''),c.content,c.status,c.created_at,c.updated_at
		from community_comment c
		join user_account u on u.id=c.author_id
		left join user_account ru on ru.id=c.reply_to_user_id
		where c.id=$1 and c.status<>'deleted' and ($2 or c.status='published')`, id, includeNonPublic)
	comment, err := scanComment(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return entity.Comment{}, community.ErrNotFound
	}
	return comment, err
}

func (s *Store) CreateComment(ctx context.Context, postID, authorID int64, content string) (entity.Comment, error) {
	return s.CreateReply(ctx, postID, authorID, 0, 0, 0, content)
}

func (s *Store) CreateReply(ctx context.Context, postID, authorID, rootID, replyToCommentID, replyToUserID int64, content string) (entity.Comment, error) {
	var id int64
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := lockPublishedPost(ctx, tx, postID); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `
			insert into community_comment(post_id,author_id,root_id,reply_to_comment_id,reply_to_user_id,content)
			values ($1,$2,nullif($3,0),nullif($4,0),nullif($5,0),$6) returning id`,
			postID, authorID, rootID, replyToCommentID, replyToUserID, content).Scan(&id); err != nil {
			return err
		}
		if err := refreshPostCountersTx(ctx, tx, postID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `insert into community_event(user_id,post_id,event_type,weight) values ($1,$2,'comment',2.5)`, authorID, postID)
		return err
	})
	if err != nil {
		return entity.Comment{}, err
	}
	return s.GetComment(ctx, id, true)
}

func (s *Store) UpdateComment(ctx context.Context, id int64, content string) (entity.Comment, error) {
	tag, err := s.pool.Exec(ctx, `update community_comment set content=$2,updated_at=now() where id=$1 and status<>'deleted'`, id, content)
	if err != nil {
		return entity.Comment{}, err
	}
	if tag.RowsAffected() == 0 {
		return entity.Comment{}, community.ErrNotFound
	}
	return s.GetComment(ctx, id, true)
}

func (s *Store) DeleteComment(ctx context.Context, id int64) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var postID int64
		err := tx.QueryRow(ctx, `update community_comment set status='deleted',deleted_at=now(),updated_at=now() where id=$1 and status<>'deleted' returning post_id`, id).Scan(&postID)
		if errors.Is(err, pgx.ErrNoRows) {
			return community.ErrNotFound
		}
		if err != nil {
			return err
		}
		return refreshPostCountersTx(ctx, tx, postID)
	})
}

func (s *Store) ModerateComment(ctx context.Context, id int64, status entity.Status) (entity.Comment, error) {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var postID int64
		err := tx.QueryRow(ctx, `update community_comment set status=$2,updated_at=now() where id=$1 and status<>'deleted' returning post_id`, id, status).Scan(&postID)
		if errors.Is(err, pgx.ErrNoRows) {
			return community.ErrNotFound
		}
		if err != nil {
			return err
		}
		return refreshPostCountersTx(ctx, tx, postID)
	})
	if err != nil {
		return entity.Comment{}, err
	}
	return s.GetComment(ctx, id, true)
}

func (s *Store) SetReaction(ctx context.Context, postID, userID int64, reaction entity.ReactionType, active bool) (entity.ReactionSummary, error) {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) (err error) {
		if err = lockPublishedPost(ctx, tx, postID); err != nil {
			return err
		}
		if active {
			tag, err := tx.Exec(ctx, `insert into community_reaction(post_id,user_id,reaction_type) values ($1,$2,$3) on conflict do nothing`, postID, userID, reaction)
			if err != nil {
				return err
			}
			if tag.RowsAffected() > 0 {
				weight := 1.5
				if reaction == entity.ReactionHelpful {
					weight = 2.0
				}
				if _, err := tx.Exec(ctx, `insert into community_event(user_id,post_id,event_type,weight) values ($1,$2,$3,$4)`, userID, postID, string(reaction), weight); err != nil {
					return err
				}
			}
		} else {
			if _, err := tx.Exec(ctx, `delete from community_reaction where post_id=$1 and user_id=$2 and reaction_type=$3`, postID, userID, reaction); err != nil {
				return err
			}
		}
		return refreshPostCountersTx(ctx, tx, postID)
	})
	if err != nil {
		return entity.ReactionSummary{}, err
	}
	return s.reactionSummary(ctx, postID, userID)
}

func refreshPostCountersTx(ctx context.Context, tx pgx.Tx, postID int64) error {
	_, err := tx.Exec(ctx, `
		update community_post p
		set
			like_count = coalesce((select count(*) from community_reaction r where r.post_id=p.id and r.reaction_type='like'), 0),
			helpful_count = coalesce((select count(*) from community_reaction r where r.post_id=p.id and r.reaction_type='helpful'), 0),
			funny_count = coalesce((select count(*) from community_reaction r where r.post_id=p.id and r.reaction_type='funny'), 0),
			comment_count = coalesce((select count(*) from community_comment c where c.post_id=p.id and c.status='published'), 0),
			bookmark_count = coalesce((select count(*) from community_bookmark b where b.post_id=p.id), 0)
		where p.id=$1`, postID)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `update community_post set hot_score = `+hotScoreExpr+` where id=$1`, postID)
	return err
}

func lockPublishedPost(ctx context.Context, tx pgx.Tx, postID int64) error {
	var id int64
	err := tx.QueryRow(ctx, `select id from community_post where id=$1 and status='published' for update`, postID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return community.ErrNotFound
	}
	return err
}

func (s *Store) reactionSummary(ctx context.Context, postID, viewerID int64) (entity.ReactionSummary, error) {
	var like, helpful, funny int64
	var viewerLike, viewerHelpful, viewerFunny bool
	err := s.pool.QueryRow(ctx, `
		select
			count(*) filter (where reaction_type='like'),
			count(*) filter (where reaction_type='helpful'),
			count(*) filter (where reaction_type='funny'),
			coalesce(bool_or(user_id=$2 and reaction_type='like'),false),
			coalesce(bool_or(user_id=$2 and reaction_type='helpful'),false),
			coalesce(bool_or(user_id=$2 and reaction_type='funny'),false)
		from community_reaction where post_id=$1`, postID, viewerID).
		Scan(&like, &helpful, &funny, &viewerLike, &viewerHelpful, &viewerFunny)
	if err != nil {
		return entity.ReactionSummary{}, err
	}
	return newReactionSummary(like, helpful, funny, viewerLike, viewerHelpful, viewerFunny), nil
}

type scanner interface{ Scan(...any) error }

func marshalTopics(topics []string) (string, error) {
	if len(topics) == 0 {
		return "[]", nil
	}
	raw, err := json.Marshal(topics)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

func scanPosts(rows pgx.Rows, capHint int) ([]entity.Post, error) {
	items := make([]entity.Post, 0, capHint)
	for rows.Next() {
		item, err := scanPost(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func scanPost(row scanner) (entity.Post, error) {
	var post entity.Post
	var gameID *int64
	var gameSlug, gameName *string
	var topicsRaw []byte
	var origin string
	var sourcePublishedAt sql.NullString
	var status string
	var like, helpful, funny int64
	var viewerLike, viewerHelpful, viewerFunny bool
	err := row.Scan(
		&post.ID, &post.Author.ID, &post.Author.Username, &post.Author.DisplayName,
		&gameID, &gameSlug, &gameName,
		&post.Title, &post.Summary, &post.Content, &topicsRaw,
		&origin, &post.SourceName, &post.SourceURL, &sourcePublishedAt,
		&status, &post.CreatedAt, &post.UpdatedAt,
		&post.ViewCount, &post.CommentCount, &post.BookmarkCount, &post.IsPinned, &post.IsFeatured, &post.HotScore,
		&like, &helpful, &funny, &viewerLike, &viewerHelpful, &viewerFunny, &post.ViewerBookmarked, &post.Channels,
	)
	if err != nil {
		return entity.Post{}, err
	}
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
	return post, nil
}

func scanComment(row scanner) (entity.Comment, error) {
	var comment entity.Comment
	var rootID, replyToCommentID, replyToUserID sql.NullInt64
	var replyToUsername, replyToDisplayName sql.NullString
	var status string
	err := row.Scan(
		&comment.ID, &comment.PostID, &rootID, &replyToCommentID, &replyToUserID,
		&replyToUsername, &replyToDisplayName,
		&comment.Author.ID, &comment.Author.Username, &comment.Author.DisplayName,
		&comment.Content, &status, &comment.CreatedAt, &comment.UpdatedAt,
	)
	if err != nil {
		return entity.Comment{}, err
	}
	comment.Status = entity.Status(status)
	if rootID.Valid {
		comment.RootID = rootID.Int64
	}
	if replyToCommentID.Valid {
		comment.ReplyToCommentID = replyToCommentID.Int64
	}
	if replyToUserID.Valid {
		comment.ReplyToUser = &entity.Author{
			ID:          replyToUserID.Int64,
			Username:    replyToUsername.String,
			DisplayName: replyToDisplayName.String,
		}
	}
	return comment, nil
}

func scanNullableComment(row scanner, parentID *int64) (entity.Comment, bool, error) {
	var (
		id, postID, rootID, replyToCommentID, replyToUserID sql.NullInt64
		replyToUsername, replyToDisplayName                 sql.NullString
		authorID                                            sql.NullInt64
		username, displayName                               sql.NullString
		content, status                                     sql.NullString
		createdAt, updatedAt                                sql.NullTime
	)
	if err := row.Scan(
		parentID, &id, &postID, &rootID, &replyToCommentID, &replyToUserID,
		&replyToUsername, &replyToDisplayName,
		&authorID, &username, &displayName,
		&content, &status, &createdAt, &updatedAt,
	); err != nil {
		return entity.Comment{}, false, err
	}
	if !id.Valid {
		return entity.Comment{}, false, nil
	}
	comment := entity.Comment{
		ID:     id.Int64,
		PostID: postID.Int64,
		Author: entity.Author{
			ID:          authorID.Int64,
			Username:    username.String,
			DisplayName: displayName.String,
		},
		Content:   content.String,
		Status:    entity.Status(status.String),
		CreatedAt: createdAt.Time,
		UpdatedAt: updatedAt.Time,
	}
	if rootID.Valid {
		comment.RootID = rootID.Int64
	}
	if replyToCommentID.Valid {
		comment.ReplyToCommentID = replyToCommentID.Int64
	}
	if replyToUserID.Valid {
		comment.ReplyToUser = &entity.Author{
			ID:          replyToUserID.Int64,
			Username:    replyToUsername.String,
			DisplayName: replyToDisplayName.String,
		}
	}
	return comment, true, nil
}

func newReactionSummary(like, helpful, funny int64, viewerLike, viewerHelpful, viewerFunny bool) entity.ReactionSummary {
	result := entity.ReactionSummary{Counts: map[entity.ReactionType]int64{
		entity.ReactionLike: like, entity.ReactionHelpful: helpful, entity.ReactionFunny: funny,
	}}
	if viewerLike {
		result.ViewerReactions = append(result.ViewerReactions, entity.ReactionLike)
	}
	if viewerHelpful {
		result.ViewerReactions = append(result.ViewerReactions, entity.ReactionHelpful)
	}
	if viewerFunny {
		result.ViewerReactions = append(result.ViewerReactions, entity.ReactionFunny)
	}
	return result
}

var (
	_ community.Store          = (*Store)(nil)
	_ community.V2Store        = (*Store)(nil)
	_ community.RecommendStore = (*Store)(nil)
	_ community.AdminStore     = (*Store)(nil)
	_ community.ImportStore    = (*Store)(nil)
)
