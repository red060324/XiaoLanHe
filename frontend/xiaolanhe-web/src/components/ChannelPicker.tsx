import { useEffect, useRef, useState } from 'react';
import {
  Channel,
  Topic,
  listChannels,
  listTopics,
  followChannel,
  saveOfficialChannel,
  savePresets
} from '../lib/api';
import './community-v3.css';

export function ChannelIcon({ item }: { item: Channel }) {
  const [failed, setFailed] = useState('');
  return item.iconUrl && failed !== item.iconUrl ? (
    <img
      className="v3-icon"
      src={item.iconUrl}
      alt=""
      referrerPolicy="no-referrer"
      onError={() => setFailed(item.iconUrl)}
    />
  ) : (
    <span className={'v3-icon ' + item.kind} aria-hidden>
      {Array.from(item.name)[0]}
    </span>
  );
}

export function useTopics(query: string, key = '', enabled = true) {
  const [items, setItems] = useState<Topic[]>([]);
  const [error, setError] = useState(false);
  const [revision, retry] = useState(0);
  useEffect(() => {
    setItems([]);
    setError(false);
    if (!enabled) return;
    const ctrl = new AbortController();
    const timer = setTimeout(
      async () => {
        try {
          const data = await listTopics(query, key, ctrl.signal);
          if (!ctrl.signal.aborted) setItems(data.items);
        } catch {
          if (!ctrl.signal.aborted) setError(true);
        }
      },
      query ? 250 : 0
    );
    return () => {
      clearTimeout(timer);
      ctrl.abort();
    };
  }, [query, key, enabled, revision]);
  return { items, error, retry: () => retry(revision + 1) };
}

type PickerProps = {
  viewer: string | null;
  selected: Channel[];
  onPick: (item: Channel) => void;
  onFollow?: (item: Channel) => void;
  onLogin?: () => void;
  close: () => void;
};

export function ChannelPicker({ viewer, selected, onPick, onFollow, close, onLogin }: PickerProps) {
  const dialog = useRef<HTMLDialogElement>(null);
  const [view, setView] = useState('hot');
  const [query, setQuery] = useState('');
  const [cursor, setCursor] = useState('');
  const [next, setNext] = useState('');
  const [items, setItems] = useState<Channel[]>([]);
  const [busy, setBusy] = useState(true);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState(false);
  const [notice, setNotice] = useState('');
  const [retry, setRetry] = useState(0);
  const mode = query.trim() ? 'all' : view;
  useEffect(() => {
    const el = dialog.current!;
    if (el.showModal) el.showModal();
    else el.open = true;
    return () => el.close?.();
  }, []);
  useEffect(() => {
    const ctrl = new AbortController();
    setError(false);
    setBusy(true);
    if (!cursor) {
      setItems([]);
      setNext('');
    }
    const timer = setTimeout(
      async () => {
        try {
          const page = await listChannels(mode, query.trim(), cursor, ctrl.signal);
          if (ctrl.signal.aborted) return;
          setItems((old) =>
            cursor ? [...new Map([...old, ...page.items].map((c) => [c.key, c])).values()] : page.items
          );
          setNext(page.nextCursor || '');
        } catch {
          if (!ctrl.signal.aborted) setError(true);
        } finally {
          if (!ctrl.signal.aborted) setBusy(false);
        }
      },
      query ? 250 : 0
    );
    return () => {
      clearTimeout(timer);
      ctrl.abort();
    };
  }, [mode, query, cursor, retry, viewer]);

  function switchView(tab: string) {
    setCursor('');
    setQuery('');
    setView(tab);
  }
  async function toggle(item: Channel) {
    if (!viewer) {
      close();
      onLogin?.();
      return;
    }
    setSaving(true);
    setNotice('');
    try {
      await followChannel(item.key, !item.followed);
      const updated = { ...item, followed: !item.followed };
      onFollow?.(updated);
      setItems((old) =>
        old.map((c) => (c.key === item.key ? updated : c)).filter((c) => mode !== 'following' || c.followed)
      );
      if (mode === 'following') {
        setCursor('');
        setRetry((v) => v + 1);
      }
    } catch {
      setNotice('关注状态更新失败，请重试');
    } finally {
      setSaving(false);
    }
  }
  return (
    <dialog
      ref={dialog}
      className="v3-picker"
      onCancel={close}
      aria-label={onFollow ? '发现分区' : '选择分区'}
      onKeyDown={(e) => {
        if (e.key === 'Enter' && e.target instanceof HTMLInputElement) e.preventDefault();
      }}
    >
      <header>
        <h2>{onFollow ? '发现分区' : '选择分区'}</h2>
        <button type="button" aria-label="关闭" onClick={close}>
          ×
        </button>
      </header>
      <input
        autoFocus
        type="search"
        maxLength={100}
        placeholder="搜索游戏、平台或别名"
        aria-label="搜索分区"
        value={query}
        onChange={(e) => {
          setCursor('');
          setQuery(e.target.value);
        }}
      />
      {!query.trim() && (
        <nav>
          {[
            ['hot', '近期热门'],
            ['all', '全部分区'],
            ['following', '已关注']
          ].map(([v, name]) =>
            v === 'following' && !viewer ? null : (
              <button type="button" aria-pressed={v === view} key={v} onClick={() => switchView(v)}>
                {name}
              </button>
            )
          )}
        </nav>
      )}
      <div className="v3-results" aria-live="polite">
        {notice && <p role="alert">{notice}</p>}
        {items.map((item) => {
          const chosen = selected.some((c) => c.key === item.key);
          return (
            <div className="v3-result" key={item.key}>
              <button
                type="button"
                aria-pressed={chosen}
                onClick={() => onPick(item)}
                disabled={!onFollow && !chosen && selected.length >= 2}
              >
                <ChannelIcon item={item} />
                <span>
                  {item.name}
                  <small>
                    {item.postCount} 帖 · {item.replyCount} 回复
                  </small>
                </span>
                {chosen && '✓'}
              </button>
              {onFollow && (
                <button type="button" disabled={saving} onClick={() => void toggle(item)}>
                  {item.followed ? '已关注' : '+ 关注'}
                </button>
              )}
            </div>
          );
        })}
        {busy ? (
          <p>加载中…</p>
        ) : error ? (
          <button type="button" onClick={() => setRetry(retry + 1)}>
            加载失败，重试
          </button>
        ) : !items.length ? (
          <p>
            {query ? '未找到匹配分区' : mode === 'following' ? '还没有关注分区' : '暂无活跃分区'}{' '}
            <button type="button" onClick={() => switchView('all')}>
              浏览全部
            </button>
          </p>
        ) : (
          next && (
            <button type="button" onClick={() => setCursor(next)}>
              加载更多分区
            </button>
          )
        )}
      </div>
      {!onFollow && (
        <footer>
          <span>已选 {selected.length}/2</span>
          <button type="button" onClick={close}>
            完成
          </button>
        </footer>
      )}
    </dialog>
  );
}

export function ChannelSidebar({
  viewer,
  active,
  select,
  login
}: {
  viewer: string | null;
  active?: Channel;
  select: (item?: Channel) => void;
  login: () => void;
}) {
  const [open, setOpen] = useState(false);
  const [items, setItems] = useState<Channel[]>([]);
  const [revision, refresh] = useState(0);
  const [failed, setFailed] = useState(false);
  useEffect(() => {
    setItems([]);
    setFailed(false);
    if (!viewer) return;
    const ctrl = new AbortController();
    listChannels('following', '', '', ctrl.signal)
      .then((page) => {
        if (!ctrl.signal.aborted) setItems(page.items);
      })
      .catch(() => {
        if (!ctrl.signal.aborted) setFailed(true);
      });
    return () => ctrl.abort();
  }, [viewer, revision]);
  return (
    <aside className="v3-sidebar" aria-label="社区分区">
      <button type="button" aria-pressed={!active} onClick={() => select()}>
        全部讨论
      </button>
      <button type="button" onClick={() => setOpen(true)}>
        发现分区 <span>＋</span>
      </button>
      <div className="v3-following">
        <h3>我的分区</h3>
        {items.map((c) => (
          <button key={c.key} type="button" aria-pressed={c.key === active?.key} onClick={() => select(c)}>
            <ChannelIcon item={c} />
            {c.name}
          </button>
        ))}
        {failed ? (
          <button onClick={() => refresh(revision + 1)}>加载失败，重试</button>
        ) : (
          !items.length && (
            <button onClick={viewer ? () => setOpen(true) : login}>
              {viewer ? '去关注感兴趣的分区' : '登录查看关注'}
            </button>
          )
        )}
      </div>
      {open && (
        <ChannelPicker
          viewer={viewer}
          selected={active ? [active] : []}
          onPick={(c) => {
            select(c);
            setOpen(false);
          }}
          onFollow={() => refresh((x) => x + 1)}
          onLogin={login}
          close={() => setOpen(false)}
        />
      )}
    </aside>
  );
}

export function CommunityAdmin({ section }: { section: 'channels' | 'topics' }) {
  return (
    <section className="settings-card">
      {section === 'channels' ? <ChannelsAdmin /> : <TopicsAdmin />}
    </section>
  );
}
function ChannelsAdmin() {
  const [items, setItems] = useState<Channel[]>([]);
  const [editing, setEditing] = useState<Channel>();
  const [status, setStatus] = useState('');
  const [ready, setReady] = useState(false);
  const [saving, setSaving] = useState(false);
  const [rev, reload] = useState(0);
  const submittingRef = useRef(false);
  useEffect(() => {
    const ctrl = new AbortController();
    setStatus('');
    async function load() {
      const all: Channel[] = [];
      let cursor = '';
      do {
        const page = await listChannels('manage', '', cursor, ctrl.signal);
        all.push(...page.items);
        cursor = page.nextCursor || '';
      } while (cursor && !ctrl.signal.aborted);
      if (ctrl.signal.aborted) return;
      setItems(all);
      setReady(true);
    }
    load().catch(() => {
      if (!ctrl.signal.aborted) setStatus('加载失败');
    });
    return () => ctrl.abort();
  }, [rev]);
  return (
    <div className="v3-admin">
      <p role="status">{status}</p>
      {!ready ? (
        <button type="button" onClick={() => reload((n) => n + 1)}>
          重新加载
        </button>
      ) : (
        <>
          <select
            aria-label="编辑官方分区"
            disabled={saving}
            value={editing?.key || ''}
            onChange={(e) => setEditing(items.find((c) => c.key === e.target.value))}
          >
            <option value="">新增官方分区</option>
            {items.map((c) => (
              <option key={c.key} value={c.key}>
                {c.name}
                {c.enabled ? '' : '（已停用）'}
              </option>
            ))}
          </select>
          <form
            key={editing?.key ?? ''}
            onSubmit={async (e) => {
              e.preventDefault();
              if (submittingRef.current) return;
              const data = new FormData(e.currentTarget);
              submittingRef.current = true;
              setSaving(true);
              try {
                const result = await saveOfficialChannel(
                  editing?.key.split(':')[1] || '',
                  String(data.get('name')),
                  String(data.get('icon')),
                  data.has('enabled')
                );
                setItems((old) => [...old.filter((c) => c.key !== result.key), result]);
                setEditing(result);
                setStatus('分区已保存');
              } catch {
                setStatus('保存失败，请检查名称和图标地址');
              } finally {
                submittingRef.current = false;
                setSaving(false);
              }
            }}
          >
            <input
              aria-label="分区名称"
              name="name"
              required
              maxLength={40}
              placeholder="分区名称"
              defaultValue={editing?.name}
            />
            <input
              aria-label="分区图标"
              name="icon"
              placeholder="HTTPS 图标地址（可选）"
              defaultValue={editing?.iconUrl}
            />
            <label>
              <input type="checkbox" name="enabled" defaultChecked={editing?.enabled ?? true} /> 启用
            </label>
            <button type="submit" className="secondary-btn" disabled={saving}>
              保存分区
            </button>
          </form>
        </>
      )}
    </div>
  );
}
function TopicsAdmin() {
  const [names, setNames] = useState('');
  const [status, setStatus] = useState('');
  const [ready, setReady] = useState(false);
  const [saving, setSaving] = useState(false);
  const [rev, reload] = useState(0);
  const submittingRef = useRef(false);
  useEffect(() => {
    const ctrl = new AbortController();
    setStatus('');
    listTopics('', '', ctrl.signal)
      .then((data) => {
        if (ctrl.signal.aborted) return;
        setNames(
          data.items
            .filter((t) => t.official)
            .map((t) => t.name)
            .join('\n')
        );
        setReady(true);
      })
      .catch(() => {
        if (!ctrl.signal.aborted) setStatus('加载失败');
      });
    return () => ctrl.abort();
  }, [rev]);
  return (
    <div className="v3-admin">
      <p role="status">{status}</p>
      {!ready ? (
        <button type="button" onClick={() => reload((n) => n + 1)}>
          重新加载
        </button>
      ) : (
        <>
          <label>
            官方推荐话题，每行一个
            <textarea value={names} onChange={(e) => setNames(e.target.value)} />
          </label>
          <button
            type="button"
            className="secondary-btn"
            disabled={saving}
            onClick={async () => {
              if (submittingRef.current) return;
              submittingRef.current = true;
              setSaving(true);
              try {
                await savePresets(
                  names
                    .split('\n')
                    .map((s) => s.trim())
                    .filter(Boolean)
                );
                setStatus('推荐话题已保存');
              } catch {
                setStatus('保存失败，请检查话题名称和重复项');
              } finally {
                submittingRef.current = false;
                setSaving(false);
              }
            }}
          >
            保存推荐话题
          </button>
        </>
      )}
    </div>
  );
}
