import { FormEvent, useCallback, useEffect, useMemo, useRef, useState } from 'react';
import {
  CommunityPost,
  ContentOrigin,
  getAdminCommunityPost,
  listAdminCommunityPosts,
  moderateCommunityPost,
  updateAdminCommunityPost
} from '../lib/api';
import { SafeMarkdown, toSafeHttpsUrl } from '../lib/markdown';
import './AdminCommunityPostsPage.css';

type StatusFilter = 'all' | 'published' | 'hidden';
type OriginFilter = '' | ContentOrigin;

type EditFormState = {
  title: string;
  summary: string;
  topicsText: string;
  contentOrigin: ContentOrigin;
  sourceName: string;
  sourceUrl: string;
  sourcePublishedAt: string;
  status: 'published' | 'hidden';
};

type SourceDraft = {
  sourceName: string;
  sourceUrl: string;
  sourcePublishedAt: string;
};

const DATE_ONLY_RE = /^\d{4}-\d{2}-\d{2}$/;

function isAbortError(error: unknown): boolean {
  return error instanceof DOMException && error.name === 'AbortError'
    || (error instanceof Error && error.name === 'AbortError');
}

function errorMessage(error: unknown, fallback: string): string {
  return error instanceof Error && error.message ? error.message : fallback;
}

function parseTopicsInput(raw: string): { topics: string[]; error?: string } {
  const parts = raw
    .split(/[\n,，、]+/)
    .map((item) => item.trim().replace(/^[#＃]+|[#＃]+$/gu, '').trim())
    .filter(Boolean);
  const seen = new Set<string>();
  const topics: string[] = [];
  for (const item of parts) {
    const runes = Array.from(item);
    if (runes.length < 1 || runes.length > 24) {
      return { topics: [], error: `话题「${item}」长度须为 1–24 个字符` };
    }
    const key = item.toLowerCase();
    if (seen.has(key)) continue;
    seen.add(key);
    topics.push(item);
  }
  if (topics.length > 5) {
    return { topics: [], error: '最多设置 5 个话题' };
  }
  return { topics };
}

function postToFormState(post: CommunityPost): EditFormState {
  const origin: ContentOrigin = post.contentOrigin ?? 'original';
  return {
    title: post.title,
    summary: post.summary ?? '',
    topicsText: (post.topics ?? []).join('，'),
    contentOrigin: origin,
    sourceName: post.sourceName ?? '',
    sourceUrl: post.sourceUrl ?? '',
    sourcePublishedAt: post.sourcePublishedAt ?? '',
    status: post.status === 'hidden' ? 'hidden' : 'published'
  };
}

function isFormDirty(form: EditFormState | null, baseline: EditFormState | null): boolean {
  if (!form || !baseline) return false;
  if (
    form.title !== baseline.title
    || form.summary !== baseline.summary
    || form.topicsText !== baseline.topicsText
    || form.contentOrigin !== baseline.contentOrigin
    || form.status !== baseline.status
  ) {
    return true;
  }
  if (form.contentOrigin !== 'original') {
    return (
      form.sourceName !== baseline.sourceName
      || form.sourceUrl !== baseline.sourceUrl
      || form.sourcePublishedAt !== baseline.sourcePublishedAt
    );
  }
  return false;
}

function isValidISODate(value: string): boolean {
  if (!DATE_ONLY_RE.test(value)) return false;
  const [y, m, d] = value.split('-').map(Number);
  const dt = new Date(Date.UTC(y, m - 1, d));
  return dt.getUTCFullYear() === y && dt.getUTCMonth() === m - 1 && dt.getUTCDate() === d;
}

function formatOriginLabel(origin?: ContentOrigin): string {
  if (origin === 'repost') return '转载';
  if (origin === 'official_notice') return '游戏方公告';
  return '原创';
}

function formatDate(value: string): string {
  try {
    return new Intl.DateTimeFormat('zh-CN', { dateStyle: 'medium' }).format(new Date(value));
  } catch {
    return value;
  }
}

export default function AdminCommunityPostsPage() {
  const [statusFilter, setStatusFilter] = useState<StatusFilter>('all');
  const [originFilter, setOriginFilter] = useState<OriginFilter>('');
  const [searchInput, setSearchInput] = useState('');
  const [searchQuery, setSearchQuery] = useState('');

  const [posts, setPosts] = useState<CommunityPost[]>([]);
  const [nextCursor, setNextCursor] = useState('');
  const [loading, setLoading] = useState(true);
  const [loadingMore, setLoadingMore] = useState(false);
  const [listError, setListError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [actionError, setActionError] = useState<string | null>(null);
  const [busyPostIds, setBusyPostIds] = useState<Set<string>>(() => new Set());

  const [editingPostId, setEditingPostId] = useState<string | null>(null);
  const [detailPost, setDetailPost] = useState<CommunityPost | null>(null);
  const [detailLoading, setDetailLoading] = useState(false);
  const [detailError, setDetailError] = useState<string | null>(null);
  const [form, setForm] = useState<EditFormState | null>(null);
  const [baseline, setBaseline] = useState<EditFormState | null>(null);
  const [saveError, setSaveError] = useState<string | null>(null);

  const sourceDraftRef = useRef<SourceDraft>({ sourceName: '', sourceUrl: '', sourcePublishedAt: '' });
  const listAbortRef = useRef<AbortController | null>(null);
  const listSeqRef = useRef(0);
  const detailAbortRef = useRef<AbortController | null>(null);
  const detailSeqRef = useRef(0);
  const busyIdsRef = useRef<Set<string>>(new Set());

  const dirty = useMemo(() => isFormDirty(form, baseline), [form, baseline]);

  const setPostBusy = useCallback((postId: string, busy: boolean) => {
    if (busy) busyIdsRef.current.add(postId);
    else busyIdsRef.current.delete(postId);
    setBusyPostIds(new Set(busyIdsRef.current));
  }, []);

  const fetchPosts = useCallback(
    async (
      opts: {
        status: StatusFilter;
        origin: OriginFilter;
        query: string;
        cursor?: string;
        append?: boolean;
      }
    ) => {
      listAbortRef.current?.abort();
      const controller = new AbortController();
      listAbortRef.current = controller;
      const seq = ++listSeqRef.current;

      if (opts.append) {
        setLoadingMore(true);
      } else {
        setLoading(true);
        setListError(null);
      }

      try {
        const page = await listAdminCommunityPosts(
          {
            status: opts.status,
            contentOrigin: opts.origin,
            query: opts.query,
            cursor: opts.cursor ?? '',
            limit: 20
          },
          controller.signal
        );
        if (seq !== listSeqRef.current || controller.signal.aborted) return;
        setPosts((current) =>
          opts.append
            ? [...new Map([...current, ...page.items].map((item) => [item.id, item])).values()]
            : page.items
        );
        setNextCursor(page.nextCursor ?? '');
        setListError(null);
      } catch (err) {
        if (seq !== listSeqRef.current || controller.signal.aborted || isAbortError(err)) return;
        setListError(errorMessage(err, '加载后台帖子列表失败'));
      } finally {
        if (seq === listSeqRef.current && !controller.signal.aborted) {
          setLoading(false);
          setLoadingMore(false);
        }
      }
    },
    []
  );

  useEffect(() => {
    void fetchPosts({ status: statusFilter, origin: originFilter, query: searchQuery });
  }, [statusFilter, originFilter, searchQuery, fetchPosts]);

  useEffect(() => {
    return () => {
      listAbortRef.current?.abort();
      detailAbortRef.current?.abort();
    };
  }, []);

  const loadDetail = useCallback(async (postId: string) => {
    detailAbortRef.current?.abort();
    const controller = new AbortController();
    detailAbortRef.current = controller;
    const seq = ++detailSeqRef.current;

    setEditingPostId(postId);
    setDetailPost(null);
    setForm(null);
    setBaseline(null);
    setDetailLoading(true);
    setDetailError(null);
    setSaveError(null);

    try {
      const post = await getAdminCommunityPost(postId, controller.signal);
      if (seq !== detailSeqRef.current || controller.signal.aborted) return;
      const initial = postToFormState(post);
      sourceDraftRef.current = {
        sourceName: initial.sourceName,
        sourceUrl: initial.sourceUrl,
        sourcePublishedAt: initial.sourcePublishedAt
      };
      setDetailPost(post);
      setForm(initial);
      setBaseline(initial);
    } catch (err) {
      if (seq !== detailSeqRef.current || controller.signal.aborted || isAbortError(err)) return;
      setDetailError(errorMessage(err, '加载帖子详情失败'));
    } finally {
      if (seq === detailSeqRef.current && !controller.signal.aborted) {
        setDetailLoading(false);
      }
    }
  }, []);

  function confirmDiscardIfDirty(): boolean {
    if (!dirty) return true;
    return window.confirm('当前有未保存的编辑内容，确定放弃更改吗？');
  }

  function openEditor(postId: string) {
    if (editingPostId === postId && !detailError) return;
    if (!confirmDiscardIfDirty()) return;
    void loadDetail(postId);
  }

  function closeEditor() {
    if (!confirmDiscardIfDirty()) return;
    detailAbortRef.current?.abort();
    detailSeqRef.current++;
    setEditingPostId(null);
    setDetailPost(null);
    setForm(null);
    setBaseline(null);
    setDetailError(null);
    setSaveError(null);
  }

  function reconcileUpdatedPost(updated: CommunityPost, sourceAction: 'toggle' | 'save') {
    const statusMismatch =
      (statusFilter === 'published' && updated.status !== 'published')
      || (statusFilter === 'hidden' && updated.status !== 'hidden');
    const originMismatch =
      originFilter !== '' && (updated.contentOrigin ?? 'original') !== originFilter;

    if (statusMismatch || originMismatch) {
      setPosts((current) => current.filter((item) => item.id !== updated.id));
      if (statusMismatch) {
        const destLabel = updated.status === 'hidden' ? '待审（已隐藏）' : '已发布';
        const curLabel = statusFilter === 'hidden' ? '待审（已隐藏）' : '已发布';
        setNotice(`帖子 #${updated.id} 已切换为「${destLabel}」，已从当前「${curLabel}」列表移出；可切至「${destLabel}」查看或恢复。`);
      } else {
        setNotice(`帖子 #${updated.id} 来源已更新为「${formatOriginLabel(updated.contentOrigin)}」，已从当前来源筛选列表移出。`);
      }
    } else {
      setPosts((current) => current.map((item) => (item.id === updated.id ? updated : item)));
      if (sourceAction === 'toggle') {
        const statusText = updated.status === 'hidden' ? '待审隐藏' : '已发布';
        setNotice(`帖子 #${updated.id} 状态已更新为「${statusText}」。`);
      } else {
        setNotice(`帖子 #${updated.id} 已保存更新。`);
      }
    }

    if (editingPostId === updated.id) {
      setDetailPost(updated);
      if (sourceAction === 'toggle') {
        // Keep open editor's status and baseline synchronized with quick-toggle result.
        setForm((prev) => (prev ? { ...prev, status: updated.status } : prev));
        setBaseline((prev) => (prev ? { ...prev, status: updated.status } : prev));
      } else {
        const synced = postToFormState(updated);
        sourceDraftRef.current = {
          sourceName: synced.sourceName,
          sourceUrl: synced.sourceUrl,
          sourcePublishedAt: synced.sourcePublishedAt
        };
        setForm(synced);
        setBaseline(synced);
      }
    }
  }

  async function handleQuickToggleStatus(post: CommunityPost) {
    if (busyIdsRef.current.has(post.id)) return;
    const nextStatus: 'published' | 'hidden' = post.status === 'published' ? 'hidden' : 'published';
    setActionError(null);
    setNotice(null);
    setPostBusy(post.id, true);
    try {
      const updated = await moderateCommunityPost(post.id, nextStatus);
      reconcileUpdatedPost(updated, 'toggle');
    } catch (err) {
      if (!isAbortError(err)) {
        setActionError(`帖子 #${post.id} 状态切换失败：${errorMessage(err, '请稍后重试')}`);
      }
    } finally {
      setPostBusy(post.id, false);
    }
  }

  function handleOriginChange(nextOrigin: ContentOrigin) {
    setForm((prev) => {
      if (!prev) return prev;
      if (prev.contentOrigin !== 'original' && nextOrigin === 'original') {
        sourceDraftRef.current = {
          sourceName: prev.sourceName,
          sourceUrl: prev.sourceUrl,
          sourcePublishedAt: prev.sourcePublishedAt
        };
        return { ...prev, contentOrigin: nextOrigin };
      }
      if (prev.contentOrigin === 'original' && nextOrigin !== 'original') {
        return {
          ...prev,
          contentOrigin: nextOrigin,
          sourceName: prev.sourceName || sourceDraftRef.current.sourceName,
          sourceUrl: prev.sourceUrl || sourceDraftRef.current.sourceUrl,
          sourcePublishedAt: prev.sourcePublishedAt || sourceDraftRef.current.sourcePublishedAt
        };
      }
      return { ...prev, contentOrigin: nextOrigin };
    });
  }

  async function handleSaveForm(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!detailPost || !form) return;
    if (busyIdsRef.current.has(detailPost.id)) return;

    const title = form.title.trim();
    if (!title || Array.from(title).length > 160) {
      setSaveError('标题不能为空且不超过 160 个字符');
      return;
    }
    const summary = form.summary.replace(/\r?\n/g, ' ').trim();
    if (Array.from(summary).length > 300) {
      setSaveError('卡片摘要不能超过 300 个字符');
      return;
    }
    const parsedTopics = parseTopicsInput(form.topicsText);
    if (parsedTopics.error) {
      setSaveError(parsedTopics.error);
      return;
    }

    let sourceName = '';
    let sourceUrl = '';
    let sourcePublishedAt: string | null = null;
    if (form.contentOrigin !== 'original') {
      sourceName = form.sourceName.trim();
      if (!sourceName || Array.from(sourceName).length > 80) {
        setSaveError('非原创帖子必须填写来源名称（1–80 个字符）');
        return;
      }
      const rawUrl = form.sourceUrl.trim();
      if (rawUrl) {
        const safeUrl = toSafeHttpsUrl(rawUrl);
        if (!safeUrl) {
          setSaveError('原文链接仅支持合法的 https:// 地址');
          return;
        }
        sourceUrl = safeUrl;
      }
      const rawDate = form.sourcePublishedAt.trim();
      if (rawDate) {
        if (!isValidISODate(rawDate)) {
          setSaveError('原发日期格式须为 YYYY-MM-DD');
          return;
        }
        sourcePublishedAt = rawDate;
      }
    }

    setSaveError(null);
    setActionError(null);
    setNotice(null);
    setPostBusy(detailPost.id, true);
    try {
      const updated = await updateAdminCommunityPost(detailPost.id, {
        title,
        summary,
        topics: parsedTopics.topics,
        contentOrigin: form.contentOrigin,
        sourceName,
        sourceUrl,
        sourcePublishedAt,
        status: form.status
      });
      reconcileUpdatedPost(updated, 'save');
    } catch (err) {
      if (!isAbortError(err)) {
        setSaveError(errorMessage(err, '保存失败，请检查输入后重试'));
      }
    } finally {
      setPostBusy(detailPost.id, false);
    }
  }

  function handleSearchSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setNotice(null);
    setSearchQuery(searchInput.trim());
  }

  function handleResetFilters() {
    setStatusFilter('all');
    setOriginFilter('');
    setSearchInput('');
    setSearchQuery('');
    setNotice(null);
    setActionError(null);
  }

  const summaryRuneCount = form ? Array.from(form.summary).length : 0;
  const parsedTopicPreview = useMemo(
    () => (form ? parseTopicsInput(form.topicsText) : { topics: [] }),
    [form]
  );

  return (
    <div className="xlh-ap">
      <div className="xlh-ap-toolbar">
        <div className="xlh-ap-tabs" role="tablist" aria-label="帖子状态筛选">
          {(
            [
              ['all', '全部'],
              ['published', '已发布'],
              ['hidden', '待审（已隐藏）']
            ] as const
          ).map(([key, label]) => (
            <button
              key={key}
              type="button"
              role="tab"
              aria-selected={statusFilter === key}
              className={`xlh-ap-tab${statusFilter === key ? ' is-active' : ''}`}
              onClick={() => {
                setNotice(null);
                setStatusFilter(key);
              }}
            >
              {label}
            </button>
          ))}
        </div>

        <div className="xlh-ap-controls">
          <select
            aria-label="内容来源筛选"
            className="xlh-ap-select"
            value={originFilter}
            onChange={(event) => {
              setNotice(null);
              setOriginFilter(event.target.value as OriginFilter);
            }}
          >
            <option value="">全部来源</option>
            <option value="original">原创</option>
            <option value="repost">转载</option>
            <option value="official_notice">游戏方公告</option>
          </select>

          <form className="xlh-ap-search" onSubmit={handleSearchSubmit}>
            <input
              type="search"
              aria-label="搜索后台帖子"
              className="xlh-ap-input"
              value={searchInput}
              onChange={(event) => setSearchInput(event.target.value)}
              placeholder="搜索 #ID、标题、游戏别名或来源名"
            />
            <button type="submit" className="xlh-ap-btn is-primary">搜索</button>
          </form>

          <button type="button" className="xlh-ap-btn" onClick={handleResetFilters}>
            重置筛选
          </button>
          <button
            type="button"
            className="xlh-ap-btn"
            disabled={loading}
            onClick={() => void fetchPosts({ status: statusFilter, origin: originFilter, query: searchQuery })}
          >
            刷新
          </button>
        </div>
      </div>

      {notice ? (
        <div className="xlh-ap-alert is-ok" role="status">
          {notice}
        </div>
      ) : null}
      {actionError ? (
        <div className="xlh-ap-alert is-err" role="alert">
          {actionError}
        </div>
      ) : null}

      <div className={`xlh-ap-layout${editingPostId ? ' has-editor' : ''}`}>
        <section className="xlh-ap-list-pane" aria-label="社区帖子管理列表">
          {listError ? (
            <div className="xlh-ap-error-box" role="alert">
              <p>{listError}</p>
              <button
                type="button"
                className="xlh-ap-btn"
                onClick={() => void fetchPosts({ status: statusFilter, origin: originFilter, query: searchQuery })}
              >
                重试
              </button>
            </div>
          ) : loading ? (
            <p className="xlh-ap-empty" role="status">正在加载帖子列表…</p>
          ) : posts.length === 0 ? (
            <div className="xlh-ap-empty">
              <p>
                {statusFilter === 'hidden'
                  ? '当前「待审（已隐藏）」下暂无帖子。'
                  : '当前筛选条件下暂无符合条件的帖子。'}
              </p>
              <button type="button" className="xlh-ap-btn" onClick={handleResetFilters}>
                重置筛选
              </button>
            </div>
          ) : (
            <>
              <div className="xlh-ap-rows">
                {posts.map((post) => {
                  const isBusy = busyPostIds.has(post.id);
                  const isSelected = editingPostId === post.id;
                  const origin = post.contentOrigin ?? 'original';
                  return (
                    <article
                      key={post.id}
                      className={`xlh-ap-row${isSelected ? ' is-selected' : ''}`}
                    >
                      <div className="xlh-ap-row-head">
                        <span className="xlh-ap-id">#{post.id}</span>
                        <span className={`xlh-ap-badge is-status-${post.status}`}>
                          {post.status === 'hidden' ? '待审隐藏' : '已发布'}
                        </span>
                        <span className={`xlh-ap-badge is-origin-${origin}`}>
                          {formatOriginLabel(origin)}
                        </span>
                        {(post.channels ?? []).map((ch) => (
                          <span key={ch.key} className="xlh-ap-channel">
                            {ch.name}
                          </span>
                        ))}
                      </div>

                      <h2 className="xlh-ap-row-title">{post.title}</h2>

                      <div className="xlh-ap-row-meta">
                        <span>整理账号：{post.author.displayName}</span>
                        {origin !== 'original' && post.sourceName ? (
                          <span>来源：{post.sourceName}</span>
                        ) : null}
                        <span>
                          {post.sourcePublishedAt
                            ? `原发于 ${post.sourcePublishedAt}`
                            : `入库于 ${formatDate(post.createdAt)}`}
                        </span>
                      </div>

                      {post.topics && post.topics.length > 0 ? (
                        <div className="xlh-ap-topics">
                          {post.topics.map((topic) => (
                            <span key={topic} className="xlh-ap-topic">
                              #{topic}
                            </span>
                          ))}
                        </div>
                      ) : null}

                      <div className="xlh-ap-row-actions">
                        <button
                          type="button"
                          className="xlh-ap-btn"
                          onClick={() => openEditor(post.id)}
                        >
                          编辑
                        </button>
                        <button
                          type="button"
                          className={`xlh-ap-btn${post.status === 'hidden' ? ' is-publish' : ' is-hide'}`}
                          disabled={isBusy}
                          aria-busy={isBusy}
                          onClick={() => void handleQuickToggleStatus(post)}
                        >
                          {isBusy
                            ? '处理中…'
                            : post.status === 'published'
                              ? '转待审隐藏'
                              : '一键发布'}
                        </button>
                      </div>
                    </article>
                  );
                })}
              </div>

              {nextCursor ? (
                <button
                  type="button"
                  className="xlh-ap-load-more"
                  disabled={loadingMore}
                  onClick={() =>
                    void fetchPosts({
                      status: statusFilter,
                      origin: originFilter,
                      query: searchQuery,
                      cursor: nextCursor,
                      append: true
                    })
                  }
                >
                  {loadingMore ? '加载中…' : '加载更多'}
                </button>
              ) : null}
            </>
          )}
        </section>

        {editingPostId ? (
          <aside className="xlh-ap-editor-pane" aria-label="帖子治理编辑面板">
            <div className="xlh-ap-editor-head">
              <h2>治理帖子 #{editingPostId}</h2>
              <button type="button" className="xlh-ap-btn" onClick={closeEditor}>
                关闭
              </button>
            </div>

            {detailLoading ? (
              <p className="xlh-ap-empty" role="status">正在加载帖子详情…</p>
            ) : detailError ? (
              <div className="xlh-ap-error-box" role="alert">
                <p>{detailError}</p>
                <button type="button" className="xlh-ap-btn" onClick={() => void loadDetail(editingPostId)}>
                  重试
                </button>
              </div>
            ) : detailPost && form ? (
              <>
                <section className="xlh-ap-readonly" aria-label="帖子只读信息">
                  <div className="xlh-ap-readonly-meta">
                    <span>帖号 #{detailPost.id}</span>
                    <span>账号：{detailPost.author.displayName}</span>
                    <span>入库：{formatDate(detailPost.createdAt)}</span>
                  </div>
                  {(detailPost.channels ?? []).length > 0 ? (
                    <div className="xlh-ap-readonly-channels">
                      {(detailPost.channels ?? []).map((ch) => (
                        <span key={ch.key} className="xlh-ap-channel">
                          {ch.name}
                        </span>
                      ))}
                    </div>
                  ) : null}
                  <div className="xlh-ap-readonly-body-label">正文预览（只读）</div>
                  <div className="xlh-ap-readonly-content" tabIndex={0}>
                    <SafeMarkdown content={detailPost.content} />
                  </div>
                </section>

                <form className="xlh-ap-form" onSubmit={handleSaveForm}>
                  {saveError ? (
                    <div className="xlh-ap-alert is-err" role="alert">
                      {saveError}
                    </div>
                  ) : null}

                  <label className="xlh-ap-field" htmlFor="ap-title">
                    <span>标题</span>
                    <input
                      id="ap-title"
                      className="xlh-ap-input"
                      value={form.title}
                      maxLength={160}
                      required
                      onChange={(event) => setForm((prev) => (prev ? { ...prev, title: event.target.value } : prev))}
                    />
                  </label>

                  <label className="xlh-ap-field" htmlFor="ap-summary">
                    <span className="xlh-ap-field-row">
                      <span>卡片摘要（选填）</span>
                      <small>{summaryRuneCount}/300</small>
                    </span>
                    <textarea
                      id="ap-summary"
                      className="xlh-ap-textarea"
                      rows={3}
                      maxLength={300}
                      value={form.summary}
                      placeholder="留空时卡片将自动从正文剥离纯文本摘要"
                      onChange={(event) => setForm((prev) => (prev ? { ...prev, summary: event.target.value } : prev))}
                    />
                  </label>

                  <label className="xlh-ap-field" htmlFor="ap-topics">
                    <span>话题（逗号分隔，最多 5 个）</span>
                    <input
                      id="ap-topics"
                      className="xlh-ap-input"
                      value={form.topicsText}
                      placeholder="例如：游戏评测，日常分享"
                      onChange={(event) => setForm((prev) => (prev ? { ...prev, topicsText: event.target.value } : prev))}
                    />
                    {parsedTopicPreview.topics.length > 0 ? (
                      <div className="xlh-ap-topics">
                        {parsedTopicPreview.topics.map((topic) => (
                          <span key={topic} className="xlh-ap-topic">
                            #{topic}
                          </span>
                        ))}
                      </div>
                    ) : null}
                  </label>

                  <label className="xlh-ap-field" htmlFor="ap-origin">
                    <span>来源类型</span>
                    <select
                      id="ap-origin"
                      className="xlh-ap-select"
                      value={form.contentOrigin}
                      onChange={(event) => handleOriginChange(event.target.value as ContentOrigin)}
                    >
                      <option value="original">原创</option>
                      <option value="repost">转载</option>
                      <option value="official_notice">游戏方公告</option>
                    </select>
                  </label>

                  {form.contentOrigin !== 'original' ? (
                    <>
                      <label className="xlh-ap-field" htmlFor="ap-source-name">
                        <span>来源名称（必填）</span>
                        <input
                          id="ap-source-name"
                          className="xlh-ap-input"
                          maxLength={80}
                          required
                          value={form.sourceName}
                          placeholder={form.contentOrigin === 'official_notice' ? '例如：Steam 游戏方公告' : '例如：Steam 玩家原评'}
                          onChange={(event) =>
                            setForm((prev) => (prev ? { ...prev, sourceName: event.target.value } : prev))
                          }
                        />
                      </label>

                      <label className="xlh-ap-field" htmlFor="ap-source-url">
                        <span>原文链接（选填，仅支持 https://）</span>
                        <input
                          id="ap-source-url"
                          className="xlh-ap-input"
                          type="url"
                          value={form.sourceUrl}
                          placeholder="https://steamcommunity.com/..."
                          onChange={(event) =>
                            setForm((prev) => (prev ? { ...prev, sourceUrl: event.target.value } : prev))
                          }
                        />
                      </label>

                      <label className="xlh-ap-field" htmlFor="ap-source-date">
                        <span>原发日期（选填）</span>
                        <input
                          id="ap-source-date"
                          className="xlh-ap-input"
                          type="date"
                          value={form.sourcePublishedAt}
                          onChange={(event) =>
                            setForm((prev) => (prev ? { ...prev, sourcePublishedAt: event.target.value } : prev))
                          }
                        />
                      </label>
                    </>
                  ) : null}

                  <label className="xlh-ap-field" htmlFor="ap-status">
                    <span>发布状态</span>
                    <select
                      id="ap-status"
                      className="xlh-ap-select"
                      value={form.status}
                      onChange={(event) =>
                        setForm((prev) =>
                          prev ? { ...prev, status: event.target.value as 'published' | 'hidden' } : prev
                        )
                      }
                    >
                      <option value="published">已发布</option>
                      <option value="hidden">待审（已隐藏）</option>
                    </select>
                  </label>

                  <div className="xlh-ap-form-actions">
                    <button
                      type="submit"
                      className="xlh-ap-btn is-primary"
                      disabled={busyPostIds.has(detailPost.id)}
                      aria-busy={busyPostIds.has(detailPost.id)}
                    >
                      {busyPostIds.has(detailPost.id) ? '保存中…' : '保存修改'}
                    </button>
                    <button type="button" className="xlh-ap-btn" onClick={closeEditor}>
                      取消
                    </button>
                  </div>
                </form>
              </>
            ) : null}
          </aside>
        ) : null}
      </div>
    </div>
  );
}
