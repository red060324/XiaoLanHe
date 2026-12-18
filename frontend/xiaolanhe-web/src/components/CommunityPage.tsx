import { FormEvent, useEffect, useRef, useState } from 'react';
import {
  CommunityComment,
  CommunityPost,
  CommunitySort,
  Game,
  User,
  createCommunityComment,
  deleteCommunityComment,
  deleteCommunityPost,
  getCommunityPost,
  listCommunityComments,
  listCommunityPosts,
  recordCommunityPostView,
  setCommunityBookmark,
  setCommunityPostFlags,
  setCommunityReaction,
  updateCommunityComment,
  updateCommunityPost
} from '../lib/api';
import { SafeMarkdown } from '../lib/markdown';
import { PRESET_TOPICS } from './PostComposerPage';
import {
  GameCoverTile,
  IconArrowLeft,
  IconAward,
  IconChevronRight,
  IconGamepad,
  IconMessage,
  IconPenLine,
  IconSparkles,
  IconThumbsUp,
  UserAvatar
} from './ui/primitives';

type Props = {
  user: User | null;
  games: Game[];
  initialPost?: CommunityPost | null;
  onInitialPostConsumed?: () => void;
  onRequireLogin: () => void;
  onCreatePost?: (gameId?: string) => void;
  onActivePostChange?: (post: CommunityPost | null) => void;
  onAskAssistant?: (prompt: string) => void;
  onOpenGame?: (slug: string) => void;
  onBrowseGames?: () => void;
};

const reactions = [
  { type: 'like' as const, label: '赞' },
  { type: 'helpful' as const, label: '有帮助' },
  { type: 'funny' as const, label: '有趣' }
];

export default function CommunityPage({
  user,
  games,
  initialPost,
  onInitialPostConsumed,
  onRequireLogin,
  onCreatePost,
  onActivePostChange,
  onAskAssistant,
  onOpenGame,
  onBrowseGames
}: Props) {
  const viewerId = user?.id ?? null;
  const [posts, setPosts] = useState<CommunityPost[]>([]);
  const [nextCursor, setNextCursor] = useState('');
  const [gameId, setGameId] = useState('');
  const [selectedTopic, setSelectedTopic] = useState('');
  const [sortMode, setSortMode] = useState<CommunitySort>('latest');
  const [bookmarkedOnly, setBookmarkedOnly] = useState(false);
  const [searchInput, setSearchInput] = useState('');
  const [searchQuery, setSearchQuery] = useState('');
  const [selectedPost, setSelectedPost] = useState<CommunityPost | null>(null);
  const [selectedPostViewerId, setSelectedPostViewerId] = useState<string | null | undefined>(viewerId);
  const [comments, setComments] = useState<CommunityComment[]>([]);
  const [commentCursor, setCommentCursor] = useState('');
  const [replyTarget, setReplyTarget] = useState<{ rootId: string; replyToCommentId: string; replyToName: string } | null>(null);
  const [replyContent, setReplyContent] = useState('');
  const [replySubmitting, setReplySubmitting] = useState(false);
  const [expandedRoots, setExpandedRoots] = useState<Record<string, boolean>>({});
  const [bookmarkBusy, setBookmarkBusy] = useState(false);
  const [flagsBusy, setFlagsBusy] = useState(false);
  const [title, setTitle] = useState('');
  const [content, setContent] = useState('');
  const [postGameId, setPostGameId] = useState('');
  const [postTopicsText, setPostTopicsText] = useState('');
  const [comment, setComment] = useState('');
  const [editingPost, setEditingPost] = useState(false);
  const [editingComment, setEditingComment] = useState<string | null>(null);
  const [editingCommentContent, setEditingCommentContent] = useState('');
  const [reactingPostIds, setReactingPostIds] = useState<Set<string>>(() => new Set());
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const postRequest = useRef(0);
  const feedRevision = useRef(0);
  const detailRequest = useRef(0);
  const detailGeneration = useRef(0);
  const viewerGeneration = useRef(0);
  const activeViewerId = useRef(viewerId);
  const selectedPostId = useRef<string | null>(null);
  const commentSubmitting = useRef<{ postId: string; generation: number } | null>(null);
  const reactionSubmitting = useRef(new Set<string>());

  useEffect(() => {
    const postId = selectedPostId.current;
    if (activeViewerId.current !== viewerId) {
      activeViewerId.current = viewerId;
      viewerGeneration.current++;
      postRequest.current++;
      detailRequest.current++;
      detailGeneration.current++;
      commentSubmitting.current = null;
      setPosts((current) => current.map((item) => item.viewerReactions.length === 0 ? item : { ...item, viewerReactions: [] }));
      setNextCursor('');
      setSelectedPost((current) => current ? { ...current, viewerReactions: [] } : current);
      setSelectedPostViewerId(undefined);
      setEditingPost(false);
      setEditingComment(null);
      setEditingCommentContent('');
      setComment('');
    }
    setError(null);
    void loadPosts('', false, !postId);
    if (postId) void openPost(postId);
  }, [viewerId]);

  useEffect(() => {
    onActivePostChange?.(selectedPost);
  }, [selectedPost, onActivePostChange]);

  useEffect(() => {
    if (!initialPost) return;
    selectedPostId.current = initialPost.id;
    setPosts((current) => [initialPost, ...current.filter((p) => p.id !== initialPost.id)]);
    setSelectedPost(initialPost);
    setSelectedPostViewerId(activeViewerId.current);
    setComments([]);
    setCommentCursor('');
    onInitialPostConsumed?.();
  }, [initialPost, onInitialPostConsumed]);

  function isCurrentDetail(postId: string, generation: number, requestViewer: number) {
    return selectedPostId.current === postId
      && detailGeneration.current === generation
      && viewerGeneration.current === requestViewer;
  }

  async function loadPosts(
    cursor: string,
    append: boolean,
    manageStatus = true,
    nextGameId = gameId,
    nextTopic = selectedTopic,
    nextSort: CommunitySort = sortMode,
    nextQuery = searchQuery,
    nextBookmarked = bookmarkedOnly
  ) {
    const request = ++postRequest.current;
    const revision = feedRevision.current;
    const requestViewer = viewerGeneration.current;
    if (manageStatus) {
      setLoading(true);
      setError(null);
    }
    try {
      const page =
        nextSort === 'latest' && !nextQuery.trim() && !nextBookmarked
          ? await listCommunityPosts(nextGameId, cursor, nextTopic)
          : await listCommunityPosts(nextGameId, cursor, nextTopic, nextSort, nextQuery, nextBookmarked);
      if (request !== postRequest.current || revision !== feedRevision.current || viewerGeneration.current !== requestViewer) return;
      setPosts((current) => append ? [...current, ...page.items] : page.items);
      setNextCursor(page.nextCursor ?? '');
    } catch (requestError) {
      if (manageStatus && request === postRequest.current && revision === feedRevision.current && viewerGeneration.current === requestViewer && selectedPostId.current === null) setError(messageOf(requestError, '社区加载失败'));
    } finally {
      if (manageStatus && request === postRequest.current && viewerGeneration.current === requestViewer && selectedPostId.current === null) setLoading(false);
    }
  }

  async function openPost(id: string) {
    selectedPostId.current = id;
    const generation = ++detailGeneration.current;
    const requestViewer = viewerGeneration.current;
    const requestViewerId = activeViewerId.current;
    const request = ++detailRequest.current;
    commentSubmitting.current = null;
    setEditingPost(false);
    setEditingComment(null);
    setEditingCommentContent('');
    setReplyTarget(null);
    setReplyContent('');
    setExpandedRoots({});
    setLoading(true);
    setError(null);
    void recordCommunityPostView(id).catch(() => {});
    try {
      const [post, page] = await Promise.all([getCommunityPost(id), listCommunityComments(id)]);
      if (request !== detailRequest.current || !isCurrentDetail(id, generation, requestViewer)) return;
      setSelectedPostViewerId(requestViewerId);
      setSelectedPost(post);
      setComments(page.items);
      setCommentCursor(page.nextCursor ?? '');
    } catch (requestError) {
      if (request === detailRequest.current && isCurrentDetail(id, generation, requestViewer)) setError(messageOf(requestError, '帖子加载失败'));
    } finally {
      if (request === detailRequest.current && isCurrentDetail(id, generation, requestViewer)) setLoading(false);
    }
  }

  async function savePost(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!selectedPost) return;
    const postId = selectedPost.id;
    const generation = detailGeneration.current;
    const requestViewer = viewerGeneration.current;
    const requestViewerId = activeViewerId.current;
    setLoading(true);
    setError(null);
    const parsedTopics = postTopicsText
      .split(/[,，\s]+/)
      .map((item) => item.trim().replace(/^[#＃]+/, ''))
      .filter(Boolean)
      .slice(0, 5);
    try {
      const updated = await updateCommunityPost(postId, {
        gameId: postGameId || undefined,
        title,
        content,
        topics: parsedTopics
      });
      if (viewerGeneration.current === requestViewer) {
        feedRevision.current++;
        setPosts((current) => current.map((item) => item.id === updated.id ? updated : item));
      }
      if (!isCurrentDetail(postId, generation, requestViewer)) return;
      setSelectedPostViewerId(requestViewerId);
      setSelectedPost(updated);
      setEditingPost(false);
    } catch (requestError) {
      if (isCurrentDetail(postId, generation, requestViewer)) setError(messageOf(requestError, '保存失败'));
    } finally {
      if (isCurrentDetail(postId, generation, requestViewer)) setLoading(false);
    }
  }

  function beginPostEdit() {
    if (!selectedPost) return;
    setTitle(selectedPost.title);
    setContent(selectedPost.content);
    setPostGameId(selectedPost.game?.id ?? '');
    setPostTopicsText((selectedPost.topics ?? []).join(' '));
    setEditingPost(true);
  }

  function handleSelectTopic(topic: string) {
    const nextTopic = selectedTopic === topic ? '' : topic;
    setSelectedTopic(nextTopic);
    void loadPosts('', false, true, gameId, nextTopic, sortMode, searchQuery, bookmarkedOnly);
  }

  function handleSelectSort(nextSort: CommunitySort, nextBookmarked = false) {
    if (nextBookmarked && !user) {
      onRequireLogin();
      return;
    }
    setSortMode(nextSort);
    setBookmarkedOnly(nextBookmarked);
    void loadPosts('', false, true, gameId, selectedTopic, nextSort, searchQuery, nextBookmarked);
  }

  function handleSearchSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const trimmed = searchInput.trim();
    setSearchQuery(trimmed);
    void loadPosts('', false, true, gameId, selectedTopic, sortMode, trimmed, bookmarkedOnly);
  }

  function handleClearSearch() {
    setSearchInput('');
    setSearchQuery('');
    void loadPosts('', false, true, gameId, selectedTopic, sortMode, '', bookmarkedOnly);
  }

  async function toggleBookmark() {
    if (!selectedPost) return;
    if (!user) {
      onRequireLogin();
      return;
    }
    if (bookmarkBusy) return;
    const postId = selectedPost.id;
    const nextActive = !selectedPost.viewerBookmarked;
    setBookmarkBusy(true);
    try {
      const res = await setCommunityBookmark(postId, nextActive);
      setPosts((current) =>
        current.map((item) =>
          item.id === postId ? { ...item, viewerBookmarked: res.bookmarked, bookmarkCount: res.bookmarkCount } : item
        )
      );
      setSelectedPost((current) =>
        current?.id === postId ? { ...current, viewerBookmarked: res.bookmarked, bookmarkCount: res.bookmarkCount } : current
      );
    } catch (requestError) {
      setError(messageOf(requestError, '收藏操作失败'));
    } finally {
      setBookmarkBusy(false);
    }
  }

  async function togglePostFlag(flag: 'isPinned' | 'isFeatured') {
    if (!selectedPost || user?.role !== 'admin' || flagsBusy) return;
    const postId = selectedPost.id;
    const nextValue = !selectedPost[flag];
    setFlagsBusy(true);
    try {
      const updated = await setCommunityPostFlags(postId, { [flag]: nextValue });
      setPosts((current) => current.map((item) => (item.id === postId ? updated : item)));
      setSelectedPost(updated);
    } catch (requestError) {
      setError(messageOf(requestError, '管理操作失败'));
    } finally {
      setFlagsBusy(false);
    }
  }

  async function submitReply(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!selectedPost || !replyTarget) return;
    if (!user) {
      onRequireLogin();
      return;
    }
    const text = replyContent.trim();
    if (!text || replySubmitting) return;
    setReplySubmitting(true);
    setError(null);
    try {
      const created = await createCommunityComment(selectedPost.id, text, {
        rootId: replyTarget.rootId,
        replyToCommentId: replyTarget.replyToCommentId
      });
      setComments((current) =>
        current.map((item) =>
          item.id === replyTarget.rootId
            ? {
                ...item,
                replyCount: (item.replyCount ?? item.replies?.length ?? 0) + 1,
                replies: [...(item.replies ?? []), created]
              }
            : item
        )
      );
      setSelectedPost((current) => (current ? { ...current, commentCount: current.commentCount + 1 } : current));
      setPosts((current) =>
        current.map((item) => (item.id === selectedPost.id ? { ...item, commentCount: item.commentCount + 1 } : item))
      );
      setReplyTarget(null);
      setReplyContent('');
    } catch (requestError) {
      setError(messageOf(requestError, '回复发布失败'));
    } finally {
      setReplySubmitting(false);
    }
  }

  async function expandReplies(rootId: string) {
    if (!selectedPost) return;
    try {
      const page = await listCommunityComments(selectedPost.id, '', rootId);
      setComments((current) =>
        current.map((item) => (item.id === rootId ? { ...item, replies: page.items, replyCount: page.items.length } : item))
      );
      setExpandedRoots((prev) => ({ ...prev, [rootId]: true }));
    } catch (requestError) {
      setError(messageOf(requestError, '回复加载失败'));
    }
  }

  function handleSelectGameFilter(nextGameId: string) {
    setGameId(nextGameId);
    void loadPosts('', false, true, nextGameId, selectedTopic);
  }

  function closePost() {
    detailRequest.current++;
    detailGeneration.current++;
    selectedPostId.current = null;
    commentSubmitting.current = null;
    setSelectedPost(null);
    setSelectedPostViewerId(undefined);
    setEditingPost(false);
    setEditingComment(null);
    setEditingCommentContent('');
    setTitle('');
    setContent('');
    setPostGameId('');
    setLoading(false);
    setError(null);
  }

  async function removePost() {
    if (!selectedPost || !window.confirm('确定删除这篇帖子吗？')) return;
    const postId = selectedPost.id;
    const generation = detailGeneration.current;
    const requestViewer = viewerGeneration.current;
    try {
      await deleteCommunityPost(postId);
      feedRevision.current++;
      setPosts((current) => current.filter((item) => item.id !== postId));
      if (!isCurrentDetail(postId, generation, requestViewer)) return;
      closePost();
    } catch (requestError) {
      if (isCurrentDetail(postId, generation, requestViewer)) setError(messageOf(requestError, '删除失败'));
    }
  }

  async function submitComment(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!selectedPost) return;
    if (!user) {
      onRequireLogin();
      return;
    }
    const postId = selectedPost.id;
    const generation = detailGeneration.current;
    const requestViewer = viewerGeneration.current;
    if (commentSubmitting.current?.postId === postId && commentSubmitting.current.generation === generation) return;
    const submission = { postId, generation };
    commentSubmitting.current = submission;
    setLoading(true);
    setError(null);
    try {
      const created = await createCommunityComment(postId, comment);
      if (!isCurrentDetail(postId, generation, requestViewer)) return;
      setComments((current) => current.some((item) => item.id === created.id) ? current : [...current, created]);
      setSelectedPost((current) => current?.id === postId ? { ...current, commentCount: current.commentCount + 1 } : current);
      setComment('');
    } catch (requestError) {
      if (isCurrentDetail(postId, generation, requestViewer)) setError(messageOf(requestError, '评论失败'));
    } finally {
      if (commentSubmitting.current === submission) commentSubmitting.current = null;
      if (isCurrentDetail(postId, generation, requestViewer)) setLoading(false);
    }
  }

  async function saveComment(id: string) {
    const postId = selectedPostId.current;
    if (!postId) return;
    const generation = detailGeneration.current;
    const requestViewer = viewerGeneration.current;
    try {
      const updated = await updateCommunityComment(id, editingCommentContent);
      if (!isCurrentDetail(postId, generation, requestViewer)) return;
      setComments((current) => current.map((item) => item.id === id ? updated : item));
      setEditingComment((current) => current === id ? null : current);
    } catch (requestError) {
      if (isCurrentDetail(postId, generation, requestViewer)) setError(messageOf(requestError, '评论保存失败'));
    }
  }

  async function removeComment(id: string) {
    if (!window.confirm('确定删除这条评论吗？')) return;
    const postId = selectedPostId.current;
    if (!postId) return;
    const generation = detailGeneration.current;
    const requestViewer = viewerGeneration.current;
    try {
      await deleteCommunityComment(id);
      feedRevision.current++;
      setPosts((current) => current.map((item) => item.id === postId ? { ...item, commentCount: Math.max(0, item.commentCount - 1) } : item));
      if (!isCurrentDetail(postId, generation, requestViewer)) return;
      setComments((current) => current.filter((item) => item.id !== id));
      setSelectedPost((current) => current ? { ...current, commentCount: Math.max(0, current.commentCount - 1) } : current);
    } catch (requestError) {
      if (isCurrentDetail(postId, generation, requestViewer)) setError(messageOf(requestError, '评论删除失败'));
    }
  }

  async function toggleReaction(type: 'like' | 'helpful' | 'funny') {
    if (!selectedPost) return;
    if (!user) {
      onRequireLogin();
      return;
    }
    if (selectedPostViewerId !== viewerId) return;
    const postId = selectedPost.id;
    if (reactionSubmitting.current.has(postId)) return;
    reactionSubmitting.current.add(postId);
    setReactingPostIds((current) => {
      const next = new Set(current);
      next.add(postId);
      return next;
    });
    const generation = detailGeneration.current;
    const requestViewer = viewerGeneration.current;
    const viewerReactions = selectedPostViewerId === viewerId ? selectedPost.viewerReactions : [];
    const active = !viewerReactions.includes(type);
    try {
      const summary = await setCommunityReaction(postId, type, active);
      if (viewerGeneration.current !== requestViewer) return;
      feedRevision.current++;
      setPosts((current) => current.map((item) => item.id === postId ? { ...item, ...summary } : item));
      if (!isCurrentDetail(postId, generation, requestViewer)) return;
      setSelectedPostViewerId(viewerId);
      setSelectedPost((current) => current?.id === postId ? { ...current, ...summary } : current);
    } catch (requestError) {
      if (isCurrentDetail(postId, generation, requestViewer)) setError(messageOf(requestError, '反应更新失败'));
    } finally {
      reactionSubmitting.current.delete(postId);
      setReactingPostIds((current) => {
        if (!current.has(postId)) return current;
        const next = new Set(current);
        next.delete(postId);
        return next;
      });
    }
  }

  async function loadMoreComments() {
    if (!selectedPost || !commentCursor) return;
    const postId = selectedPost.id;
    const generation = detailGeneration.current;
    const requestViewer = viewerGeneration.current;
    const request = ++detailRequest.current;
    try {
      const page = await listCommunityComments(postId, commentCursor);
      if (request !== detailRequest.current || !isCurrentDetail(postId, generation, requestViewer)) return;
      setComments((current) => [...current, ...page.items]);
      setCommentCursor(page.nextCursor ?? '');
    } catch (requestError) {
      if (request === detailRequest.current && isCurrentDetail(postId, generation, requestViewer)) setError(messageOf(requestError, '评论加载失败'));
    }
  }

  if (selectedPost) {
    const ownsPost = user?.id === selectedPost.author.id;
    const reactionsReady = selectedPostViewerId === viewerId;
    const reactionBusy = reactingPostIds.has(selectedPost.id);
    const viewerReactions = reactionsReady ? selectedPost.viewerReactions : [];
    return (
      <section className="page-stage community-stage">
        <div className="xlh-container xlh-detail-container">
          <button className="xlh-back-link" type="button" onClick={closePost}>
            <IconArrowLeft />
            <span>返回社区</span>
          </button>
          {error ? <div className="error-banner" role="alert">{error}</div> : null}
          <article className="community-detail">
            {editingPost ? (
              <form className="community-form" onSubmit={savePost}>
                <PostFields games={games} gameId={postGameId} title={title} content={content} topicsText={postTopicsText} onGameId={setPostGameId} onTitle={setTitle} onContent={setContent} onTopicsText={setPostTopicsText} />
                <div className="row-actions"><button type="submit" disabled={loading}>保存</button><button type="button" onClick={() => setEditingPost(false)}>取消</button></div>
              </form>
            ) : (
              <>
                <div className="xlh-post-author-bar">
                  <UserAvatar name={selectedPost.author.displayName} size="md" />
                  <div className="xlh-post-author-meta">
                    <strong>{selectedPost.author.displayName}</strong>
                    <span>{formatDate(selectedPost.createdAt)}</span>
                  </div>
                  <span className="community-game-pill">
                    <IconGamepad />
                    {selectedPost.game?.name ?? '综合讨论'}
                  </span>
                </div>
                <h1>
                  {selectedPost.isPinned ? <span className="xlh-post-badge pinned">置顶</span> : null}
                  {selectedPost.isFeatured ? <span className="xlh-post-badge featured">精华</span> : null}
                  {selectedPost.title}
                </h1>
                {selectedPost.topics && selectedPost.topics.length > 0 ? (
                  <div className="post-topic-tags">
                    {selectedPost.topics.map((topic) => (
                      <button key={topic} type="button" className="post-topic-badge" onClick={() => { closePost(); handleSelectTopic(topic); }}>
                        #{topic}
                      </button>
                    ))}
                  </div>
                ) : null}
                <div className="community-content">
                  <SafeMarkdown content={selectedPost.content} />
                </div>
                <div className="row-actions">
                  {onAskAssistant ? (
                    <button
                      type="button"
                      className="copilot-inline-btn"
                      onClick={() => onAskAssistant(`帮我总结并核实这篇社区帖子的核心要点：「${selectedPost.title}」\n${selectedPost.content.slice(0, 400)}`)}
                    >
                      <IconSparkles />
                      <span>问小蓝盒这篇帖子</span>
                    </button>
                  ) : null}
                  {ownsPost ? <><button type="button" onClick={beginPostEdit}>编辑</button><button type="button" onClick={() => void removePost()}>删除</button></> : null}
                  {user?.role === 'admin' ? (
                    <>
                      <button type="button" disabled={flagsBusy} onClick={() => void togglePostFlag('isPinned')}>
                        {selectedPost.isPinned ? '取消置顶' : '置顶'}
                      </button>
                      <button type="button" disabled={flagsBusy} onClick={() => void togglePostFlag('isFeatured')}>
                        {selectedPost.isFeatured ? '取消精华' : '设为精华'}
                      </button>
                    </>
                  ) : null}
                </div>
              </>
            )}
            <div className="reaction-row" aria-label="帖子反应">
              {reactions.map(({ type, label }) => <button className={viewerReactions.includes(type) ? 'active' : ''} type="button" key={type} disabled={!reactionsReady || reactionBusy} aria-busy={reactionBusy} aria-pressed={viewerReactions.includes(type)} onClick={() => void toggleReaction(type)}>{label} {selectedPost.reactionCounts[type] ?? 0}</button>)}
              <button
                type="button"
                className={selectedPost.viewerBookmarked ? 'active' : ''}
                disabled={bookmarkBusy}
                aria-pressed={Boolean(selectedPost.viewerBookmarked)}
                onClick={() => void toggleBookmark()}
              >
                {selectedPost.viewerBookmarked ? '已收藏' : '收藏'} {selectedPost.bookmarkCount ?? 0}
              </button>
              {typeof selectedPost.viewCount === 'number' && selectedPost.viewCount > 0 ? (
                <span className="xlh-detail-views">浏览 {selectedPost.viewCount}</span>
              ) : null}
            </div>
          </article>

          <section className="comment-section">
            <h2>评论 {selectedPost.commentCount}</h2>
            <form className="comment-form" onSubmit={submitComment}>
              <label htmlFor="community-comment">写评论</label>
              <div><input id="community-comment" value={comment} onChange={(event) => setComment(event.target.value)} placeholder={user ? '分享你的看法…' : '登录后参与讨论…'} required />{user ? <button type="submit" disabled={loading}>{loading ? '发布中…' : '发布'}</button> : <button type="button" onClick={onRequireLogin}>登录后发布</button>}</div>
            </form>
            {comments.length === 0 ? <p className="empty-state compact">还没有评论，来发表第一条看法吧。</p> : comments.map((item) => {
              const replies = item.replies ?? [];
              const totalReplies = item.replyCount ?? replies.length;
              const hasMoreReplies = totalReplies > replies.length && !expandedRoots[item.id];
              return (
                <article className="comment-card" key={item.id}>
                  <div className="xlh-comment-header">
                    <UserAvatar name={item.author.displayName} size="sm" />
                    <span className="xlh-comment-author">{item.author.displayName}</span>
                    <span className="xlh-comment-date">{formatDate(item.createdAt)}</span>
                  </div>
                  {editingComment === item.id ? (
                    <div className="comment-edit">
                      <input value={editingCommentContent} onChange={(event) => setEditingCommentContent(event.target.value)} />
                      <button type="button" onClick={() => void saveComment(item.id)}>保存</button>
                      <button type="button" onClick={() => setEditingComment(null)}>取消</button>
                    </div>
                  ) : (
                    <p>{item.content}</p>
                  )}
                  <div className="row-actions">
                    <button
                      type="button"
                      onClick={() => {
                        if (!user) {
                          onRequireLogin();
                          return;
                        }
                        setReplyTarget({ rootId: item.id, replyToCommentId: item.id, replyToName: item.author.displayName });
                        setReplyContent('');
                      }}
                    >
                      回复
                    </button>
                    {user?.id === item.author.id && editingComment !== item.id ? (
                      <>
                        <button type="button" onClick={() => { setEditingComment(item.id); setEditingCommentContent(item.content); }}>编辑</button>
                        <button type="button" onClick={() => void removeComment(item.id)}>删除</button>
                      </>
                    ) : null}
                  </div>

                  {replies.length > 0 ? (
                    <div className="xlh-reply-thread" aria-label="楼中楼回复">
                      {replies.map((rep) => (
                        <div className="xlh-reply-item" key={rep.id}>
                          <div className="xlh-reply-meta">
                            <strong>{rep.author.displayName}</strong>
                            {rep.replyToUser ? <span className="xlh-reply-at">回复 @{rep.replyToUser.displayName}</span> : null}
                            <span className="xlh-comment-date">{formatDate(rep.createdAt)}</span>
                          </div>
                          <p>{rep.content}</p>
                          <div className="row-actions">
                            <button
                              type="button"
                              onClick={() => {
                                if (!user) {
                                  onRequireLogin();
                                  return;
                                }
                                setReplyTarget({ rootId: item.id, replyToCommentId: rep.id, replyToName: rep.author.displayName });
                                setReplyContent('');
                              }}
                            >
                              回复
                            </button>
                          </div>
                        </div>
                      ))}
                      {hasMoreReplies ? (
                        <button type="button" className="xlh-expand-replies-btn" onClick={() => void expandReplies(item.id)}>
                          展开全部 {totalReplies} 条回复
                        </button>
                      ) : null}
                    </div>
                  ) : null}

                  {replyTarget?.rootId === item.id ? (
                    <form className="xlh-inline-reply-form" onSubmit={submitReply}>
                      <input
                        aria-label={`回复 @${replyTarget.replyToName}`}
                        value={replyContent}
                        onChange={(event) => setReplyContent(event.target.value)}
                        placeholder={`回复 @${replyTarget.replyToName}…`}
                        required
                      />
                      <button type="submit" disabled={replySubmitting || !replyContent.trim()}>
                        {replySubmitting ? '发送中…' : '发送回复'}
                      </button>
                      <button type="button" onClick={() => setReplyTarget(null)}>取消</button>
                    </form>
                  ) : null}
                </article>
              );
            })}
            {commentCursor ? <button className="load-more" type="button" onClick={() => void loadMoreComments()}>加载更多评论</button> : null}
          </section>
        </div>
      </section>
    );
  }

  return (
    <section className="page-stage community-stage">
      <div className="xlh-container xlh-hub-grid">
        <div className="xlh-hub-main">
          <header className="xlh-feed-header">
            <div>
              <h1>玩家社区</h1>
              <p>攻略心得、避坑评测与版本讨论</p>
            </div>
            <div className="community-game-select">
              <IconGamepad />
              <label htmlFor="community-game-filter" className="sr-only">筛选游戏</label>
              <select id="community-game-filter" aria-label="筛选游戏" value={gameId} onChange={(event) => handleSelectGameFilter(event.target.value)}>
                <option value="">全部游戏</option>
                {games.map((game) => <option key={game.id} value={game.id}>{game.name}</option>)}
              </select>
            </div>
          </header>

          {onCreatePost ? (
            <button
              type="button"
              className="xlh-compose-trigger"
              aria-label="+ 发布新帖"
              onClick={() => onCreatePost(gameId || undefined)}
            >
              <UserAvatar name={user?.displayName ?? '游'} size="sm" />
              <span className="xlh-compose-placeholder">分享攻略心得、评测避坑，或发起一个游戏讨论…</span>
              <span className="xlh-compose-badge">
                <IconPenLine />
                <span>写帖子</span>
              </span>
            </button>
          ) : null}

          <div className="xlh-sort-search-bar">
            <div className="xlh-sort-tabs" role="tablist" aria-label="排序方式">
              {(
                [
                  ['recommend', '推荐'],
                  ['hot', '最热'],
                  ['latest', '最新'],
                  ['featured', '精华']
                ] as const
              ).map(([mode, label]) => (
                <button
                  key={mode}
                  type="button"
                  role="tab"
                  aria-selected={!bookmarkedOnly && sortMode === mode}
                  className={`xlh-sort-tab ${!bookmarkedOnly && sortMode === mode ? 'active' : ''}`}
                  onClick={() => handleSelectSort(mode, false)}
                >
                  {label}
                </button>
              ))}
              {user ? (
                <button
                  type="button"
                  role="tab"
                  aria-selected={bookmarkedOnly}
                  className={`xlh-sort-tab ${bookmarkedOnly ? 'active' : ''}`}
                  onClick={() => handleSelectSort(sortMode, true)}
                >
                  我的收藏
                </button>
              ) : null}
            </div>
            <form className="xlh-community-search" onSubmit={handleSearchSubmit}>
              <input
                type="search"
                aria-label="搜索社区帖子"
                value={searchInput}
                onChange={(event) => setSearchInput(event.target.value)}
                placeholder="搜索攻略、游戏名或关键词…"
              />
              {searchQuery ? (
                <button type="button" className="xlh-search-clear" onClick={handleClearSearch}>
                  清除
                </button>
              ) : null}
              <button type="submit" className="xlh-search-btn">搜索</button>
            </form>
          </div>

          <div className="xlh-filter-strip" role="tablist" aria-label="话题筛选">
            <button
              type="button"
              className={`xlh-filter-pill ${selectedTopic === '' ? 'active' : ''}`}
              aria-pressed={selectedTopic === ''}
              onClick={() => handleSelectTopic('')}
            >
              全部
            </button>
            {PRESET_TOPICS.map((topic) => (
              <button
                key={topic}
                type="button"
                className={`xlh-filter-pill ${selectedTopic === topic ? 'active' : ''}`}
                aria-pressed={selectedTopic === topic}
                onClick={() => handleSelectTopic(topic)}
              >
                #{topic}
              </button>
            ))}
            {selectedTopic && !PRESET_TOPICS.includes(selectedTopic as typeof PRESET_TOPICS[number]) ? (
              <button type="button" className="xlh-filter-pill active" aria-pressed="true" onClick={() => handleSelectTopic('')}>
                #{selectedTopic} ×
              </button>
            ) : null}
          </div>

          {error ? <div className="error-banner" role="alert">{error}</div> : null}
          {loading && posts.length === 0 ? <p className="empty-state">正在加载社区…</p> : posts.length === 0 ? (
            <div className="empty-state-card">
              <p>{selectedTopic || gameId ? '当前筛选下还没有帖子。' : '还没有帖子，来发布第一篇攻略或讨论吧。'}</p>
              {onCreatePost ? (
                <button type="button" className="primary-cta" onClick={() => onCreatePost(gameId || undefined)}>
                  <IconPenLine />
                  <span>发布第一篇帖子</span>
                </button>
              ) : null}
            </div>
          ) : (
            <div className="xlh-feed-list">{posts.map((post) => (
              <article className="xlh-post-card" key={post.id}>
                <div className="xlh-post-card-top">
                  <div className="xlh-post-author">
                    <UserAvatar name={post.author.displayName} size="sm" />
                    <span className="xlh-author-name">{post.author.displayName}</span>
                    <span className="xlh-meta-dot" aria-hidden="true">·</span>
                    <time className="xlh-post-date">{formatDate(post.createdAt)}</time>
                  </div>
                  <span className="community-game-pill">
                    <IconGamepad />
                    <span>{post.game?.name ?? '综合讨论'}</span>
                  </span>
                </div>

                <button type="button" className="xlh-post-card-main" onClick={() => void openPost(post.id)}>
                  <h2>
                    {post.isPinned ? <span className="xlh-post-badge pinned">置顶</span> : null}
                    {post.isFeatured ? <span className="xlh-post-badge featured">精华</span> : null}
                    {post.title}
                  </h2>
                  <p>{post.content}</p>
                </button>

                <div className="xlh-post-card-bottom">
                  <div className="post-topic-tags">
                    {(post.topics ?? []).map((topic) => (
                      <button key={topic} type="button" className="post-topic-badge" onClick={() => handleSelectTopic(topic)}>
                        #{topic}
                      </button>
                    ))}
                  </div>
                  <div className="xlh-post-metrics">
                    <span><IconMessage />{post.commentCount}</span>
                    <span><IconThumbsUp />{post.reactionCounts.like ?? 0}</span>
                    <span><IconAward />有帮助 {post.reactionCounts.helpful ?? 0}</span>
                  </div>
                </div>
              </article>
            ))}</div>
          )}
          {nextCursor ? <button className="load-more" type="button" onClick={() => void loadPosts(nextCursor, true)}>加载更多帖子</button> : null}
        </div>

        <aside className="xlh-hub-rail" aria-label="社区侧边栏">
          {onAskAssistant ? (
            <section className="xlh-rail-card xlh-rail-copilot">
              <div className="xlh-rail-copilot-badge">
                <IconSparkles />
                <span>AI 游戏助手</span>
              </div>
              <h2>卡关了，或纠结买哪个版本？</h2>
              <p>支持实时联网检索与多源深度对比，附带可溯源网页引用。</p>
              <div className="xlh-rail-prompts">
                <button type="button" onClick={() => onAskAssistant('Apex 和 PUBG 核心玩法与节奏对比')}>
                  <span>Apex 与 PUBG 玩法对比</span>
                  <IconChevronRight />
                </button>
                <button type="button" onClick={() => onAskAssistant('近期高口碑单机动作或肉鸽游戏推荐')}>
                  <span>高口碑动作肉鸽游戏推荐</span>
                  <IconChevronRight />
                </button>
                <button type="button" onClick={() => onAskAssistant('Steam 新手买游戏怎么看标准版和豪华版区别？')}>
                  <span>标准版与豪华版选购指南</span>
                  <IconChevronRight />
                </button>
              </div>
            </section>
          ) : null}

          {games.length > 0 ? (
            <section className="xlh-rail-card">
              <div className="xlh-rail-card-head">
                <h2>热门收录游戏</h2>
                {onBrowseGames ? (
                  <button type="button" className="xlh-rail-more" onClick={onBrowseGames}>
                    全部 →
                  </button>
                ) : null}
              </div>
              <div className="xlh-rail-games">
                {games.slice(0, 5).map((game) => {
                  const editionPrice = game.editions?.find((e) => e.price)?.price;
                  return (
                    <button
                      key={game.id}
                      type="button"
                      className="xlh-rail-game-row"
                      onClick={() => (onOpenGame ? onOpenGame(game.slug) : handleSelectGameFilter(game.id))}
                    >
                      <GameCoverTile name={game.name} coverUrl={game.coverUrl} size="sm" />
                      <div className="xlh-rail-game-info">
                        <strong>{game.name}</strong>
                        <span>{game.summary || game.developer || '查看资料与讨论'}</span>
                      </div>
                      {editionPrice ? (
                        <small className="xlh-tabular-price">
                          ¥{(editionPrice.amountMinor / 100).toFixed(0)}
                        </small>
                      ) : null}
                    </button>
                  );
                })}
              </div>
            </section>
          ) : null}

          <section className="xlh-rail-card">
            <div className="xlh-rail-card-head">
              <h2>话题板块</h2>
            </div>
            <div className="xlh-rail-topics">
              {[
                ['攻略心得', 'Boss 打法、收集路线与机制拆解'],
                ['评测避坑', '通关真实体验与版本选购建议'],
                ['版本讨论', '最新补丁改动、赛季平衡与资讯'],
                ['求助问答', '卡关求助、配装搭配与报错排查'],
                ['组队交友', '联机开黑、固定队招募']
              ].map(([topic, desc]) => (
                <button
                  key={topic}
                  type="button"
                  className={`xlh-rail-topic-item ${selectedTopic === topic ? 'active' : ''}`}
                  onClick={() => handleSelectTopic(topic)}
                >
                  <strong>#{topic}</strong>
                  <span>{desc}</span>
                </button>
              ))}
            </div>
          </section>
        </aside>
      </div>
    </section>
  );
}

function PostFields({ games, gameId, title, content, topicsText, onGameId, onTitle, onContent, onTopicsText }: { games: Game[]; gameId: string; title: string; content: string; topicsText: string; onGameId: (value: string) => void; onTitle: (value: string) => void; onContent: (value: string) => void; onTopicsText: (value: string) => void }) {
  return (
    <>
      <label>关联游戏<select value={gameId} onChange={(event) => onGameId(event.target.value)}><option value="">综合讨论</option>{games.map((game) => <option key={game.id} value={game.id}>{game.name}</option>)}</select></label>
      <label>标题<input value={title} onChange={(event) => onTitle(event.target.value)} maxLength={160} required /></label>
      <label>话题（空格或逗号分隔，最多 5 个）<input value={topicsText} onChange={(event) => onTopicsText(event.target.value)} placeholder="攻略心得 新手开荒" /></label>
      <label>内容<textarea value={content} onChange={(event) => onContent(event.target.value)} maxLength={10000} rows={5} required /></label>
    </>
  );
}

function formatDate(value: string) {
  return new Intl.DateTimeFormat('zh-CN', { dateStyle: 'medium' }).format(new Date(value));
}

function messageOf(error: unknown, fallback: string) {
  return error instanceof Error ? error.message : fallback;
}
