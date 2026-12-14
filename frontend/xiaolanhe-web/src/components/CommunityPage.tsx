import { FormEvent, useEffect, useRef, useState } from 'react';
import {
  CommunityComment,
  CommunityPost,
  Game,
  User,
  createCommunityComment,
  deleteCommunityComment,
  deleteCommunityPost,
  getCommunityPost,
  listCommunityComments,
  listCommunityPosts,
  setCommunityReaction,
  updateCommunityComment,
  updateCommunityPost
} from '../lib/api';
import { PRESET_TOPICS } from './PostComposerPage';

type Props = {
  user: User | null;
  games: Game[];
  initialPost?: CommunityPost | null;
  onInitialPostConsumed?: () => void;
  onRequireLogin: () => void;
  onCreatePost?: (gameId?: string) => void;
  onActivePostChange?: (post: CommunityPost | null) => void;
  onAskAssistant?: (prompt: string) => void;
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
  onAskAssistant
}: Props) {
  const viewerId = user?.id ?? null;
  const [posts, setPosts] = useState<CommunityPost[]>([]);
  const [nextCursor, setNextCursor] = useState('');
  const [gameId, setGameId] = useState('');
  const [selectedTopic, setSelectedTopic] = useState('');
  const [selectedPost, setSelectedPost] = useState<CommunityPost | null>(null);
  const [selectedPostViewerId, setSelectedPostViewerId] = useState<string | null | undefined>(viewerId);
  const [comments, setComments] = useState<CommunityComment[]>([]);
  const [commentCursor, setCommentCursor] = useState('');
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

  async function loadPosts(cursor: string, append: boolean, manageStatus = true, nextGameId = gameId, nextTopic = selectedTopic) {
    const request = ++postRequest.current;
    const revision = feedRevision.current;
    const requestViewer = viewerGeneration.current;
    if (manageStatus) {
      setLoading(true);
      setError(null);
    }
    try {
      const page = await listCommunityPosts(nextGameId, cursor, nextTopic);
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
    setLoading(true);
    setError(null);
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
    void loadPosts('', false, true, gameId, nextTopic);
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
        <button className="text-button" type="button" onClick={closePost}>← 返回社区</button>
        {error ? <div className="error-banner" role="alert">{error}</div> : null}
        <article className="community-detail">
          {editingPost ? (
            <form className="community-form" onSubmit={savePost}>
              <PostFields games={games} gameId={postGameId} title={title} content={content} topicsText={postTopicsText} onGameId={setPostGameId} onTitle={setTitle} onContent={setContent} onTopicsText={setPostTopicsText} />
              <div className="row-actions"><button type="submit" disabled={loading}>保存</button><button type="button" onClick={() => setEditingPost(false)}>取消</button></div>
            </form>
          ) : (
            <>
              <div className="community-meta">{selectedPost.game?.name ?? '综合讨论'} · {selectedPost.author.displayName} · {formatDate(selectedPost.createdAt)}</div>
              <h1>{selectedPost.title}</h1>
              {selectedPost.topics && selectedPost.topics.length > 0 ? (
                <div className="post-topic-tags">
                  {selectedPost.topics.map((topic) => (
                    <button key={topic} type="button" className="post-topic-badge" onClick={() => { closePost(); handleSelectTopic(topic); }}>
                      #{topic}
                    </button>
                  ))}
                </div>
              ) : null}
              <p className="community-content">{selectedPost.content}</p>
              <div className="row-actions">
                {onAskAssistant ? (
                  <button
                    type="button"
                    className="copilot-inline-btn"
                    onClick={() => onAskAssistant(`帮我总结并核实这篇社区帖子的核心要点：「${selectedPost.title}」\n${selectedPost.content.slice(0, 400)}`)}
                  >
                    ✦ 问小蓝盒这篇帖子
                  </button>
                ) : null}
                {ownsPost ? <><button type="button" onClick={beginPostEdit}>编辑</button><button type="button" onClick={() => void removePost()}>删除</button></> : null}
              </div>
            </>
          )}
          <div className="reaction-row" aria-label="帖子反应">
            {reactions.map(({ type, label }) => <button className={viewerReactions.includes(type) ? 'active' : ''} type="button" key={type} disabled={!reactionsReady || reactionBusy} aria-busy={reactionBusy} aria-pressed={viewerReactions.includes(type)} onClick={() => void toggleReaction(type)}>{label} {selectedPost.reactionCounts[type] ?? 0}</button>)}
          </div>
        </article>

        <section className="comment-section">
          <h2>评论 {selectedPost.commentCount}</h2>
          <form className="comment-form" onSubmit={submitComment}>
            <label htmlFor="community-comment">写评论</label>
            <div><input id="community-comment" value={comment} onChange={(event) => setComment(event.target.value)} placeholder={user ? '分享你的看法' : '登录后参与讨论'} required />{user ? <button type="submit" disabled={loading}>{loading ? '发布中…' : '发布'}</button> : <button type="button" onClick={onRequireLogin}>登录后发布</button>}</div>
          </form>
          {comments.length === 0 ? <p className="empty-state compact">还没有评论。</p> : comments.map((item) => (
            <article className="comment-card" key={item.id}>
              <div className="community-meta">{item.author.displayName} · {formatDate(item.createdAt)}</div>
              {editingComment === item.id ? <div className="comment-edit"><input value={editingCommentContent} onChange={(event) => setEditingCommentContent(event.target.value)} /><button type="button" onClick={() => void saveComment(item.id)}>保存</button><button type="button" onClick={() => setEditingComment(null)}>取消</button></div> : <p>{item.content}</p>}
              {user?.id === item.author.id && editingComment !== item.id ? <div className="row-actions"><button type="button" onClick={() => { setEditingComment(item.id); setEditingCommentContent(item.content); }}>编辑</button><button type="button" onClick={() => void removeComment(item.id)}>删除</button></div> : null}
            </article>
          ))}
          {commentCursor ? <button className="load-more" type="button" onClick={() => void loadMoreComments()}>加载更多评论</button> : null}
        </section>
      </section>
    );
  }

  return (
    <section className="page-stage community-stage">
      <div className="community-heading">
        <div>
          <h1>玩家社区</h1>
          <p>攻略心得、避坑评测与版本讨论，发现同好正在聊什么。</p>
        </div>
        {onCreatePost ? (
          <button type="button" className="primary-cta" onClick={() => onCreatePost(gameId || undefined)}>
            + 发布新帖
          </button>
        ) : null}
      </div>

      <div className="community-toolbar">
        <div className="topic-filter-bar" role="tablist" aria-label="话题筛选">
          <button
            type="button"
            className={`topic-chip ${selectedTopic === '' ? 'active' : ''}`}
            aria-pressed={selectedTopic === ''}
            onClick={() => handleSelectTopic('')}
          >
            全部话题
          </button>
          {PRESET_TOPICS.map((topic) => (
            <button
              key={topic}
              type="button"
              className={`topic-chip ${selectedTopic === topic ? 'active' : ''}`}
              aria-pressed={selectedTopic === topic}
              onClick={() => handleSelectTopic(topic)}
            >
              #{topic}
            </button>
          ))}
          {selectedTopic && !PRESET_TOPICS.includes(selectedTopic as typeof PRESET_TOPICS[number]) ? (
            <button type="button" className="topic-chip active" aria-pressed="true" onClick={() => handleSelectTopic('')}>
              #{selectedTopic} ×
            </button>
          ) : null}
        </div>
        <div className="community-game-select">
          <label htmlFor="community-game-filter" className="sr-only">筛选游戏</label>
          <select id="community-game-filter" aria-label="筛选游戏" value={gameId} onChange={(event) => handleSelectGameFilter(event.target.value)}>
            <option value="">全部游戏</option>
            {games.map((game) => <option key={game.id} value={game.id}>{game.name}</option>)}
          </select>
        </div>
      </div>

      {error ? <div className="error-banner" role="alert">{error}</div> : null}
      {loading && posts.length === 0 ? <p className="empty-state">正在加载社区…</p> : posts.length === 0 ? (
        <div className="empty-state-card">
          <p>{selectedTopic || gameId ? '当前筛选下还没有帖子。' : '还没有帖子，来发布第一篇攻略或讨论吧。'}</p>
          {onCreatePost ? (
            <button type="button" className="primary-cta" onClick={() => onCreatePost(gameId || undefined)}>
              + 去发第一篇
            </button>
          ) : null}
        </div>
      ) : (
        <div className="community-feed">{posts.map((post) => (
          <article className="community-card" key={post.id}>
            <button type="button" className="community-card-body" onClick={() => void openPost(post.id)}>
              <div className="community-meta">
                <span className="community-game-pill">{post.game?.name ?? '综合讨论'}</span>
                <span>{post.author.displayName}</span>
                <span>·</span>
                <span>{formatDate(post.createdAt)}</span>
              </div>
              <h2>{post.title}</h2>
              <p>{post.content}</p>
            </button>
            <div className="community-card-footer">
              <div className="post-topic-tags">
                {(post.topics ?? []).map((topic) => (
                  <button key={topic} type="button" className="post-topic-badge" onClick={() => handleSelectTopic(topic)}>
                    #{topic}
                  </button>
                ))}
              </div>
              <div className="community-stats"><span>评论 {post.commentCount}</span><span>赞 {post.reactionCounts.like ?? 0}</span><span>有帮助 {post.reactionCounts.helpful ?? 0}</span></div>
            </div>
          </article>
        ))}</div>
      )}
      {nextCursor ? <button className="load-more" type="button" onClick={() => void loadPosts(nextCursor, true)}>加载更多帖子</button> : null}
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
