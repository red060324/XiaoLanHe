package postgres

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/red060324/XiaoLanHe/internal/community/entity"
	community "github.com/red060324/XiaoLanHe/internal/community/usecase"
)

func (s *Store) Channels(ctx context.Context, f community.ChannelFilter) ([]entity.Channel, error) {
	rows, err := s.pool.Query(ctx, `
 with candidates as (
 select c.*, f.created_at followed_at, matches.rank
 from community_channel c left join community_following f on c.key=f.key and f.user_id=$1
 cross join lateral (
  select min(case when lower(n)=lower($3) then 0 when starts_with(lower(n),lower($3)) then 1
    when strpos(lower(n),lower($3))>0 then 2 when length($3)>=4 and similarity(lower(n),lower($3))>=0.4 then 3 end) rank
  from jsonb_array_elements_text(c.aliases || jsonb_build_array(c.name)) n
 ) matches
 where (case when $2='manage' then c.kind='official' else c.enabled end)
 and ($2<>'following' or f.user_id is not null) and ($3='' or matches.rank is not null)
 ), activity as (
 select m.key,p.author_id,p.created_at,false reply from community_membership m join community_post p on p.id=m.post_id where p.status='published'
 union all
 select m.key,r.author_id,r.created_at,true from community_membership m join community_post p on p.id=m.post_id
 join community_comment r on r.post_id=p.id where p.status='published' and r.status='published'
 ), stats as (
 select key,count(*) filter(where not reply) posts,count(*) filter(where reply) replies,
 count(distinct author_id) filter(where created_at>=now()-interval '7 days') participants,max(created_at) recent
 from activity group by key
 )
 select c.key,c.kind,c.name,c.icon_url,c.enabled,c.followed_at is not null,coalesce(posts,0),coalesce(replies,0)
 from candidates c left join stats using(key)
 where $2<>'hot' or participants>0
 order by c.rank,case when $2='hot' then participants end desc,
 case when $2='following' then c.followed_at else recent end desc nulls last,c.key
 offset $4 limit $5`, f.ViewerID, f.View, f.Query, f.Offset, f.Limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []entity.Channel{}
	for rows.Next() {
		var c entity.Channel
		if err := rows.Scan(&c.Key, &c.Kind, &c.Name, &c.IconURL, &c.Enabled, &c.Followed, &c.PostCount, &c.ReplyCount); err != nil {
			return nil, err
		}
		result = append(result, c)
	}
	return result, rows.Err()
}

func (s *Store) Topics(ctx context.Context, key, q string, limit int) ([]entity.Topic, error) {
	rows, err := s.pool.Query(ctx, `with used as (
 select lower(btrim(t,' #＃')) normalized,min(btrim(t,' #＃')) name,count(distinct p.id) total
 from community_post p cross join lateral jsonb_array_elements_text(p.topics) t
 where p.status='published' and ($1='' or exists(select from community_membership m where m.post_id=p.id and m.key=$1))
 group by 1
 )
 select coalesce(o.name,u.name),o.position is not null,coalesce(total,0)
 from community_topic_preset o full join used u on lower(o.name)=u.normalized
 where strpos(lower(coalesce(o.name,u.name)),lower($2))>0
 order by (lower(coalesce(o.name,u.name))=lower($2)) desc,o.position nulls last,total desc,u.name limit $3`, key, q, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []entity.Topic{}
	for rows.Next() {
		var t entity.Topic
		if err := rows.Scan(&t.Name, &t.Official, &t.Count); err != nil {
			return nil, err
		}
		result = append(result, t)
	}
	return result, rows.Err()
}

// Hold the target row until commit so disabling a channel cannot race a new association.
func lockChannel(ctx context.Context, tx pgx.Tx, key string) (game, official *int64, err error) {
	kind, id, e := entity.ParseChannel(key)
	if e != nil {
		return nil, nil, community.ErrInvalidInput
	}
	sql := "select id from game where id=$1 and status='active' for share"
	if kind == "official" {
		sql = "select id from official_channel where id=$1 and enabled for share"
		official = &id
	} else {
		game = &id
	}
	err = tx.QueryRow(ctx, sql, id).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		err = community.ErrNotFound
	}
	return
}
func (s *Store) Follow(ctx context.Context, uid int64, key string, on bool) error {
	if !on {
		_, err := s.pool.Exec(ctx, `delete from community_channel_follow where user_id=$1 and coalesce('game:'||game_id,'official:'||official_channel_id)=$2`, uid, key)
		return err
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		g, o, err := lockChannel(ctx, tx, key)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `insert into community_channel_follow(user_id,game_id,official_channel_id) values($1,$2,$3) on conflict do nothing`, uid, g, o)
		return err
	})
}
func (s *Store) SaveChannel(ctx context.Context, id int64, c entity.Channel) (entity.Channel, error) {
	sql := `insert into official_channel(name,icon_url,enabled) values($1,$2,$3) returning 'official:'||id`
	args := []any{c.Name, c.IconURL, c.Enabled}
	if id != 0 {
		sql = `update official_channel set name=$1,icon_url=$2,enabled=$3 where id=$4 returning 'official:'||id`
		args = append(args, id)
	}
	err := s.pool.QueryRow(ctx, sql, args...).Scan(&c.Key)
	c.Kind = "official"
	if errors.Is(err, pgx.ErrNoRows) {
		return c, community.ErrNotFound
	}
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" {
		return c, community.ErrConflict
	}
	return c, err
}
func (s *Store) SetPresets(ctx context.Context, names []string) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "lock table community_topic_preset in share row exclusive mode; delete from community_topic_preset"); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `insert into community_topic_preset(position,name) select ordinality,name from unnest($1::text[]) with ordinality t(name,ordinality)`, names)
		return err
	})
}

func replaceChannels(ctx context.Context, tx pgx.Tx, id int64, keys []string) error {
	if _, err := tx.Exec(ctx, "delete from community_post_channel where post_id=$1", id); err != nil {
		return err
	}
	for i, key := range keys {
		g, o, err := lockChannel(ctx, tx, key)
		if errors.Is(err, community.ErrNotFound) {
			return community.ErrChannelUnavailable
		}
		if err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `insert into community_post_channel(post_id,position,game_id,official_channel_id) values ($1,$2,$3,$4)`, id, i+1, g, o); err != nil {
			return err
		}
	}
	return nil
}

// Only positional placeholders supplied by the repository enter the SQL text.
func scopeSQL(key, topic, featured string) string {
	return strings.NewReplacer("@key", key, "@topic", topic, "@featured", featured).Replace(`
 and (@key='' or exists(select from community_membership m where m.post_id=p.id and m.key=@key))
 and (@topic='' or exists(select from jsonb_array_elements_text(p.topics) t where lower(btrim(t,' #＃'))=lower(@topic)))
 and (not @featured::boolean or p.is_featured) `)
}
