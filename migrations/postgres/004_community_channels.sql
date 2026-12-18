CREATE TABLE official_channel (
  id BIGSERIAL PRIMARY KEY,
  name varchar(40) NOT NULL CHECK (btrim(name) <> ''),
  icon_url text NOT NULL DEFAULT '',
  enabled boolean NOT NULL DEFAULT true
);
CREATE UNIQUE INDEX official_channel_name ON official_channel(lower(name));
INSERT INTO official_channel(name) VALUES ('蓝盒茶馆'),('Steam'),('PC 游戏'),('数码硬件');

CREATE TABLE community_topic_preset (
  position smallint PRIMARY KEY,
  name varchar(24) NOT NULL CHECK (btrim(name)<>'')
);
CREATE UNIQUE INDEX community_preset_name ON community_topic_preset(lower(name));
INSERT INTO community_topic_preset VALUES
 (1,'游戏推荐'),(2,'攻略心得'),(3,'游戏评测'),(4,'求助问答'),(5,'组队交友'),
 (6,'游戏资讯'),(7,'版本更新'),(8,'游戏优惠'),(9,'游戏杂谈'),(10,'日常分享');

CREATE TABLE community_post_channel (
  post_id bigint NOT NULL REFERENCES community_post(id) ON DELETE CASCADE,
  position smallint NOT NULL CHECK (position IN (1,2)),
  game_id bigint REFERENCES game(id) ON DELETE CASCADE,
  official_channel_id bigint REFERENCES official_channel(id) ON DELETE CASCADE,
  PRIMARY KEY(post_id,position),
  CHECK (num_nonnulls(game_id,official_channel_id)=1)
);
CREATE UNIQUE INDEX post_channel_game ON community_post_channel(game_id,post_id) WHERE game_id IS NOT NULL;
CREATE UNIQUE INDEX post_channel_official ON community_post_channel(official_channel_id,post_id) WHERE official_channel_id IS NOT NULL;

CREATE TABLE community_channel_follow (
  user_id bigint NOT NULL REFERENCES user_account(id) ON DELETE CASCADE,
  game_id bigint REFERENCES game(id) ON DELETE CASCADE,
  official_channel_id bigint REFERENCES official_channel(id) ON DELETE CASCADE,
  created_at timestamptz NOT NULL DEFAULT now(),
  CHECK (num_nonnulls(game_id,official_channel_id)=1)
);
CREATE UNIQUE INDEX channel_follow_game ON community_channel_follow(user_id,game_id) WHERE game_id IS NOT NULL;
CREATE UNIQUE INDEX channel_follow_official ON community_channel_follow(user_id,official_channel_id) WHERE official_channel_id IS NOT NULL;
CREATE INDEX channel_game_followers ON community_channel_follow(game_id) WHERE game_id IS NOT NULL;
CREATE INDEX channel_official_followers ON community_channel_follow(official_channel_id) WHERE official_channel_id IS NOT NULL;

CREATE VIEW community_channel AS
 SELECT 'game:'||id AS key, 'game'::text AS kind, name, cover_url AS icon_url,
        status='active' AS enabled, aliases || jsonb_build_array(slug) AS aliases
 FROM game
 UNION ALL
 SELECT 'official:'||id,'official',name,icon_url,enabled,'[]'::jsonb FROM official_channel;

CREATE VIEW community_membership AS
 SELECT post_id, position, coalesce('game:'||game_id::text,'official:'||official_channel_id::text) AS key
 FROM community_post_channel;

CREATE VIEW community_following AS
 SELECT user_id, created_at, coalesce('game:'||game_id,'official:'||official_channel_id) AS key
 FROM community_channel_follow;

-- The migrator commits this backfill and its version record together.
SET LOCAL lock_timeout='5s';
LOCK TABLE community_post IN SHARE ROW EXCLUSIVE MODE;
INSERT INTO community_post_channel(post_id,position,game_id)
 SELECT id,1,game_id FROM community_post WHERE game_id IS NOT NULL;
DO $$
BEGIN
 IF EXISTS (SELECT FROM community_post p LEFT JOIN community_post_channel c ON c.post_id=p.id
            WHERE p.game_id IS DISTINCT FROM c.game_id) THEN
   RAISE EXCEPTION 'community channel backfill mismatch';
 END IF;
END $$;

-- Match the public key expression used by community_membership. Build once
-- after backfill so sparse channel filters can start from matching posts.
CREATE INDEX post_channel_scope ON community_post_channel
  ((coalesce('game:'||game_id::text,'official:'||official_channel_id::text)),post_id);
ANALYZE community_post_channel;
