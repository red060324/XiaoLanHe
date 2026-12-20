import { FormEvent, useEffect, useRef, useState } from 'react';
import { Channel, CommunityPost, Game, User, createCommunityPost } from '../lib/api';
import { SafeMarkdown } from '../lib/markdown';
import { IconArrowLeft } from './ui/primitives';
import { ChannelPicker, ChannelIcon, useTopics } from './ChannelPicker';

type Draft = { channels: Channel[]; title: string; content: string; topics: string[]; pending: string };
export type PostInput = { channelKeys: string[]; title: string; content: string; topics: string[] };
type Props = {
  user: User | null;
  games: Game[];
  initialGameId?: string;
  initialChannel?: Channel;
  onRequireLogin: () => void;
  onCancel: () => void;
  onPublished: (post: CommunityPost) => void;
};
const legacyKey = 'xlh_post_draft_v1';
const draftKey = (id?: string) => 'xlh_post_draft_v3:' + (id || 'guest');

export function resumeGuestDraft(id: string) {
  try {
    const guest = localStorage.getItem(draftKey());
    if (guest && !localStorage.getItem(draftKey(id))) {
      localStorage.setItem(draftKey(id), guest);
      localStorage.removeItem(draftKey());
    }
  } catch {
    /* Storage may be disabled. */
  }
}

function gameChannel(id: string, games: Game[]): Channel {
  const game = games.find((g) => g.id === id);
  return {
    key: 'game:' + id,
    kind: 'game',
    name: game?.name || '游戏 ' + id,
    iconUrl: game?.coverUrl || '',
    enabled: true,
    followed: false,
    postCount: 0,
    replyCount: 0
  };
}
function restore(key: string, games: Game[], initial?: Channel): Draft {
  const empty = { title: '', content: '', channels: initial ? [initial] : [], topics: [], pending: '' };
  try {
    const raw = localStorage.getItem(key) || localStorage.getItem(legacyKey);
    if (!raw) return empty;
    const data = JSON.parse(raw);
    return {
      title: typeof data.title === 'string' ? data.title : '',
      content: typeof data.content === 'string' ? data.content : '',
      channels: Array.isArray(data.channels)
        ? data.channels
            .filter((c: Channel) => c && /^(game|official):[1-9]\d*$/.test(c.key) && typeof c.name === 'string')
            .slice(0, 2)
        : data.gameId
          ? [gameChannel(data.gameId, games)]
          : [],
      topics: Array.isArray(data.topics) ? data.topics.filter((t: unknown) => typeof t === 'string') : [],
      pending: typeof data.pending === 'string' ? data.pending : ''
    };
  } catch {
    return empty;
  }
}

export default function PostComposerPage({
  user,
  games,
  initialGameId,
  initialChannel,
  onRequireLogin,
  onCancel,
  onPublished
}: Props) {
  const key = draftKey(user?.id);
  const initial = initialChannel || (initialGameId ? gameChannel(initialGameId, games) : undefined);
  return (
    <section className="page-stage composer-page-stage" aria-label="创作中心">
      <div className="composer-page-header">
        <button className="xlh-back-link" type="button" onClick={onCancel}>
          <IconArrowLeft />
          返回社区
        </button>
        <h1>发布新帖</h1>
      </div>
      <PostEditor
        key={key}
        viewer={user?.id || null}
        games={games}
        storageKey={key}
        initial={initial}
        cancel={onCancel}
        login={onRequireLogin}
        submit={async (data) => {
          const created = await createCommunityPost(data);
          try {
            localStorage.removeItem(key);
          } catch {
            /* optional storage */
          }
          onPublished(created);
        }}
      />
    </section>
  );
}

function clean(raw: string) {
  return raw.replace(/^[\s#＃]+|[\s#＃]+$/gu, '');
}
export function PostEditor({
  post,
  viewer,
  games,
  storageKey,
  initial,
  cancel,
  login,
  submit
}: {
  post?: CommunityPost;
  viewer: string | null;
  games: Game[];
  storageKey?: string;
  initial?: Channel;
  cancel: () => void;
  login: () => void;
  submit: (data: PostInput) => Promise<void>;
}) {
  const [draft, setDraft] = useState<Draft>(() =>
    post
      ? {
          title: post.title,
          content: post.content,
          pending: '',
          topics: post.topics ?? [],
          channels: post.channels ?? (post.game ? [gameChannel(post.game.id, games)] : [])
        }
      : restore(storageKey!, games, initial)
  );
  const { title, content, topics, pending, channels } = draft;
  const [panel, setPanel] = useState<'channels' | 'topics' | ''>(pending ? 'topics' : '');
  const [editing, setEditing] = useState<number | null>(null);
  const [preview, setPreview] = useState(false);
  const [busy, setBusy] = useState(false);
  const [warning, setWarning] = useState('');
  const input = useRef<HTMLInputElement>(null);
  const suggestions = useTopics(clean(pending), '', panel === 'topics');
  function change(values: Partial<Draft>) {
    setDraft((prev) => ({ ...prev, ...values }));
    setWarning('');
  }
  useEffect(() => {
    if (!storageKey) return;
    try {
      if (title || content || topics.length || pending) localStorage.setItem(storageKey, JSON.stringify(draft));
      else localStorage.removeItem(storageKey);
      localStorage.removeItem(legacyKey);
    } catch {
      /* Keep editing in memory. */
    }
  }, [draft, storageKey]);
  function withTopic(raw: string) {
    const name = clean(raw);
    if (!name || Array.from(name).length > 24 || /\p{Cc}/u.test(name)) {
      setWarning('话题名需为 1 至 24 个字');
      return;
    }
    if (topics.some((t, i) => i !== editing && t.toLowerCase() === name.toLowerCase())) {
      setWarning('已添加这个话题');
      return;
    }
    if (editing === null && topics.length >= 5) {
      setWarning('最多添加 5 个话题');
      return;
    }
    return editing === null ? [...topics, name] : topics.map((t, i) => (i === editing ? name : t));
  }
  function add(raw: string) {
    const next = withTopic(raw);
    if (next) {
      change({ topics: next, pending: '' });
      setEditing(null);
      input.current?.focus();
    }
  }
  async function publish(e: FormEvent) {
    e.preventDefault();
    if (busy) return;
    if (!viewer) {
      login();
      return;
    }
    if (!title.trim() || !content.trim()) {
      setWarning('请填写标题和正文');
      return;
    }
    const final = pending.trim() ? withTopic(pending) : topics;
    if (!final) {
      setPanel('topics');
      return;
    }
    setWarning('');
    setBusy(true);
    try {
      await submit({
        channelKeys: channels.map((c) => c.key),
        title: title.trim(),
        content: content.trim(),
        topics: final
      });
    } catch (error) {
      if (error instanceof Error && 'status' in error && error.status === 404 && 'code' in error &&
          (error.code === 'channel_unavailable' || error.code === 'game_not_found')) {
        setWarning('所选分区已不可用，请移除或更换后重试');
      } else {
        setWarning(error instanceof Error ? error.message : post ? '保存失败，请重试' : '发布失败，请重试');
      }
    } finally {
      setBusy(false);
    }
  }
  return (
    <form className="composer-studio-card v3-editor" onSubmit={publish}>
      <input
        aria-label="帖子标题"
        placeholder="填写标题"
        value={title}
        onChange={(e) => change({ title: e.target.value })}
        maxLength={160}
        required
      />
      <div className="composer-field-label-row">
        <div className="composer-mode-tabs" role="tablist" aria-label="正文编辑模式">
          {['编辑（支持 Markdown）', '预览效果'].map((label, i) => (
            <button
              key={label}
              type="button"
              role="tab"
              aria-selected={preview === !!i}
              className={'composer-mode-tab ' + (preview === !!i ? 'active' : '')}
              onClick={() => setPreview(!!i)}
            >
              {label}
            </button>
          ))}
        </div>
        <small>{content.length} / 10000</small>
      </div>
      {preview ? (
        <div className="composer-preview-box" data-testid="composer-markdown-preview">
          <SafeMarkdown content={content} />
        </div>
      ) : (
        <textarea
          aria-label="正文内容"
          rows={10}
          value={content}
          placeholder="分享你的游戏体验…"
          onChange={(e) => change({ content: e.target.value })}
          maxLength={10000}
          required
        />
      )}
      <div className="v3-tools">
        <button type="button" aria-expanded={panel === 'channels'} onClick={() => setPanel('channels')}>
          选择分区
        </button>
        <button
          type="button"
          aria-expanded={panel === 'topics'}
          onClick={() => setPanel(panel === 'topics' ? '' : 'topics')}
        >
          添加话题
        </button>
        {channels.map((c) => (
          <button
            key={c.key}
            type="button"
            aria-label={'移除分区' + c.name}
            onClick={() => change({ channels: channels.filter((x) => x.key !== c.key) })}
          >
            <ChannelIcon item={c} />
            {c.name} ×
          </button>
        ))}
        {topics.map((t, i) => (
          <span key={t}>
            <button
              type="button"
              aria-label={'编辑话题' + t}
              onClick={() => {
                setEditing(i);
                change({ pending: t });
                setPanel('topics');
                requestAnimationFrame(() => input.current?.select());
              }}
            >
              #{t}
            </button>
            <button
              type="button"
              aria-label={'移除话题' + t}
              onClick={() => {
                setEditing(null);
                change({ topics: topics.filter((x) => x !== t), pending: '' });
              }}
            >
              ×
            </button>
          </span>
        ))}
      </div>
      {panel === 'channels' && (
        <ChannelPicker
          viewer={viewer}
          selected={channels}
          close={() => setPanel('')}
          onPick={(c) => {
            change({
              channels: channels.some((x) => x.key === c.key)
                ? channels.filter((x) => x.key !== c.key)
                : [...channels, c]
            });
          }}
        />
      )}
      {panel === 'topics' && (
        <div className="v3-topics">
          <div>
            <input
              autoFocus
              ref={input}
              value={pending}
              aria-label="自定义话题"
              placeholder="输入话题名"
              onChange={(e) => change({ pending: e.target.value })}
              onKeyDown={(e) => {
                if (e.key === 'Enter') {
                  e.preventDefault();
                  if (!e.nativeEvent.isComposing && e.keyCode !== 229) add(pending);
                }
              }}
            />
            <button type="button" onClick={() => add(pending)}>
              {editing === null ? '添加' : '确认修改'}
            </button>
            {editing !== null && (
              <button
                type="button"
                onClick={() => {
                  setEditing(null);
                  change({ pending: '' });
                }}
              >
                取消修改
              </button>
            )}
          </div>
          {suggestions.error && (
            <button type="button" onClick={suggestions.retry}>
              推荐加载失败，重试
            </button>
          )}
          {[true, false].map((official) => {
            const list = suggestions.items.filter(
              (t) => t.official === official && !topics.some((name) => name.toLowerCase() === t.name.toLowerCase())
            );
            return (
              list.length > 0 && (
                <section key={String(official)}>
                  <h3>{official ? '官方推荐' : '大家在聊'}</h3>
                  {list.map((t) => (
                    <button type="button" key={t.name} onClick={() => add(t.name)}>
                      #{t.name}
                    </button>
                  ))}
                </section>
              )
            );
          })}
          <small>选填，最多 5 个，每个不超过 24 字</small>
        </div>
      )}
      {warning && <p role="alert">{warning}</p>}
      <footer className="composer-studio-footer">
        <div>
          <button className="secondary-btn" type="button" onClick={cancel}>
            取消
          </button>
          {storageKey && (title || content || topics.length > 0) && (
            <button
              type="button"
              className="secondary-btn"
              onClick={() => {
                change({ title: '', content: '', channels: [], topics: [], pending: '' });
                setEditing(null);
                setPreview(false);
              }}
            >
              清空草稿
            </button>
          )}
        </div>
        {viewer ? (
          <button className="primary-cta" disabled={busy || !title.trim() || !content.trim()} type="submit">
            {busy ? '提交中…' : post ? '保存' : '发布帖子'}
          </button>
        ) : (
          <button type="button" className="primary-cta" onClick={login}>
            登录后发布
          </button>
        )}
      </footer>
    </form>
  );
}
