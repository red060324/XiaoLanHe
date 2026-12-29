import { FormEvent, useEffect, useLayoutEffect, useRef, useState } from 'react';
import {
  CommunityComment,
  CommunityPost,
  CommunitySort,
  ContentOrigin,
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
import { SafeMarkdown, formatPostExcerpt, toSafeHttpsUrl } from '../lib/markdown';
import { PostEditor, PostInput } from './PostComposerPage';
import { ChannelSidebar, useTopics, ChannelIcon } from './ChannelPicker';
import type { Channel } from '../lib/api';
import {
  IconArrowLeft,
  IconAward,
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
  onCreatePost?: (channel?: Channel) => void;
  onChannelChange?: (channel?: Channel) => void;
  onEditingChange?: (editing: boolean) => void;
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
  onEditingChange,
  onAskAssistant,
  onChannelChange
}: Props) {
  const viewerId = user?.id ?? null;
  const [posts, setPosts] = useState<CommunityPost[]>([]);
  const [nextCursor, setNextCursor] = useState('');
  const [active,setActive]=useState<Channel>();
  const channelKey=active?.key||'';
  const [featured,setFeatured]=useState(false);
  const [selectedTopic, setSelectedTopic] = useState('');
  const [sortMode, setSortMode] = useState<CommunitySort>('recommend');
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
  const isTopicSearch=/^[#＃]/.test(searchInput.trim());
  const hints=useTopics(searchInput.trim().slice(1),channelKey,isTopicSearch);
  const [comment, setComment] = useState('');
  const [editingPost, setLocalEditingPost] = useState(false);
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
  const stageRef = useRef<HTMLElement | null>(null);
  const backLinkRef = useRef<HTMLButtonElement | null>(null);
  const feedScrollRef = useRef<{ scrollTop: number; postId: string } | null>(null);
  const pendingReturnRef = useRef<{ type: 'restore'; scrollTop: number; postId: string } | { type: 'reset' } | null>(null);
  const prevDetailIdRef = useRef<string | null>(null);

  function readStageScrollTop() {
    if (stageRef.current) return stageRef.current.scrollTop;
    return typeof window !== 'undefined' ? window.scrollY : 0;
  }

  function writeStageScrollTop(top: number) {
    if (stageRef.current) {
      stageRef.current.scrollTop = top;
    }
    if (typeof window !== 'undefined' && typeof window.scrollTo === 'function') {
      const needsWindowFallback = !stageRef.current || (stageRef.current.scrollTop !== top && window.scrollY !== top) || (top === 0 && window.scrollY > 0);
      if (needsWindowFallback) {
        window.scrollTo(0, top);
      }
    }
  }

  useLayoutEffect(() => {
    const currentId = selectedPost?.id ?? null;
    const prevId = prevDetailIdRef.current;
    prevDetailIdRef.current = currentId;

    if (currentId !== null && currentId !== prevId) {
      writeStageScrollTop(0);
      backLinkRef.current?.focus({ preventScroll: true });
      return;
    }

    if (currentId === null && prevId !== null) {
      const action = pendingReturnRef.current;
      pendingReturnRef.current = null;
      if (action?.type === 'restore') {
        writeStageScrollTop(action.scrollTop);
        const escaped = typeof CSS !== 'undefined' && typeof CSS.escape === 'function'
          ? CSS.escape(action.postId)
          : action.postId.replace(/"/g, '\\"');
        const sourceCard = stageRef.current?.querySelector<HTMLButtonElement>(`button[data-post-card-id="${escaped}"]`);
        sourceCard?.focus({ preventScroll: true });
      } else {
        writeStageScrollTop(0);
      }
    }
  }, [selectedPost?.id]);

  useEffect(() => {
    const postId = selectedPostId.current;
    const changedViewer = activeViewerId.current !== viewerId;
    if (changedViewer) {
      activeViewerId.current = viewerId;
      viewerGeneration.current++;
      postRequest.current++;
      detailRequest.current++;
      detailGeneration.current++;
      commentSubmitting.current = null;
      feedScrollRef.current = null;
      pendingReturnRef.current = { type: 'reset' };
      setBookmarkedOnly(false);
      setPosts([]);
      setNextCursor('');
      setSelectedPost(null);
      setSelectedPostViewerId(undefined);
      setEditingPost(false);
      setEditingComment(null);
      setEditingCommentContent('');
      setComment('');
    }
    setError(null);
    void loadPosts('', false, !postId, channelKey, selectedTopic, sortMode, searchQuery, changedViewer?false:bookmarkedOnly);
    if (postId) void openPost(postId, { saveFeedScroll: false });
  }, [viewerId]);

  useEffect(() => {
    onActivePostChange?.(selectedPost);
  }, [selectedPost, onActivePostChange]);

  useEffect(() => {
    if (!initialPost) return;
    feedScrollRef.current = null;
    pendingReturnRef.current = null;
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
    nextChannelKey = channelKey,
    nextTopic = selectedTopic,
    nextSort: CommunitySort = sortMode,
    nextQuery = searchQuery,
    nextBookmarked = bookmarkedOnly,
    nextFeatured = featured
  ) {
    const request = ++postRequest.current;
    const revision = feedRevision.current;
    const requestViewer = viewerGeneration.current;
    if (manageStatus) {
      if(!append){setPosts([]);setNextCursor('');}
      setLoading(true);
      setError(null);
    }
    try {
      const page = await listCommunityPosts(nextChannelKey,cursor,nextTopic,nextSort,nextQuery,nextBookmarked,nextFeatured);
      if (request !== postRequest.current || revision !== feedRevision.current || viewerGeneration.current !== requestViewer) return;
      setPosts(current => append ? [...new Map([...current,...page.items].map(p=>[p.id,p])).values()] : page.items);
      setNextCursor(page.nextCursor ?? '');
    } catch (requestError) {
      if (manageStatus && request === postRequest.current && revision === feedRevision.current && viewerGeneration.current === requestViewer && selectedPostId.current === null) setError(messageOf(requestError, '社区加载失败'));
    } finally {
      if (manageStatus && request === postRequest.current && viewerGeneration.current === requestViewer && selectedPostId.current === null) setLoading(false);
    }
  }

  async function openPost(id: string, options?: { saveFeedScroll?: boolean }) {
    if (options?.saveFeedScroll !== false && !selectedPost) {
      feedScrollRef.current = {
        scrollTop: feedScrollRef.current ? feedScrollRef.current.scrollTop : readStageScrollTop(),
        postId: id
      };
    }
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

  async function savePost(data:PostInput) {
    if (!selectedPost) return;
    const postId = selectedPost.id;
    const generation = detailGeneration.current;
    const requestViewer = viewerGeneration.current;
    const requestViewerId = activeViewerId.current;
    setLoading(true);
    setError(null);
    try {
      const updated = await updateCommunityPost(postId,data);
      if (viewerGeneration.current === requestViewer) {
        feedRevision.current++;
        setPosts(current => current.map(item=>item.id===updated.id?updated:item).filter(item=>
          item.id!==updated.id || ((!channelKey || item.channels?.some(c=>c.key===channelKey)) &&
          (!selectedTopic || item.topics?.some(t=>t.toLowerCase()===selectedTopic.toLowerCase())))));
      }
      if (!isCurrentDetail(postId, generation, requestViewer)) return;
      setSelectedPostViewerId(requestViewerId);
      setSelectedPost(updated);
      setEditingPost(false);
    } catch (requestError) {
      if (isCurrentDetail(postId, generation, requestViewer)) throw requestError;
    } finally {
      if (isCurrentDetail(postId, generation, requestViewer)) setLoading(false);
    }
  }

  function setEditingPost(editing: boolean) {
    setLocalEditingPost(editing);
    onEditingChange?.(editing);
  }

  function beginPostEdit() {
    if (!selectedPost) return;
    setEditingPost(true);
  }

  function handleSelectTopic(topic: string) {
    const nextTopic = selectedTopic === topic ? '' : topic;
    setSelectedTopic(nextTopic);
    void loadPosts('', false, true, channelKey, nextTopic, sortMode, searchQuery, bookmarkedOnly);
  }

  function handleSelectSort(nextSort: CommunitySort, nextBookmarked = false) {
    if (nextBookmarked && !user) {
      onRequireLogin();
      return;
    }
    setSortMode(nextSort);
    setBookmarkedOnly(nextBookmarked);
    void loadPosts('', false, true, channelKey, selectedTopic, nextSort, searchQuery, nextBookmarked);
  }

  function handleSearchSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const trimmed = searchInput.trim();
    if(isTopicSearch){chooseHint(trimmed.replace(/^[#＃]+|[#＃]+$/gu,'').trim());return;}
    setSearchQuery(trimmed);
    void loadPosts('', false, true, channelKey, selectedTopic, sortMode, trimmed, bookmarkedOnly);
  }

  function handleClearSearch() {
    setSearchInput('');
    setSearchQuery('');
    void loadPosts('', false, true, channelKey, selectedTopic, sortMode, '', bookmarkedOnly);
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

  function selectChannel(item?:Channel) {
    if(selectedPost)closePost({ restoreScroll: false });
    setActive(item);onChannelChange?.(item);
    setSelectedTopic('');setSearchInput('');setSearchQuery('');
    setPosts([]);setNextCursor('');
    void loadPosts('',false,true,item?.key||'','',sortMode,'',bookmarkedOnly);
  }

  function chooseHint(name:string){
    setSearchInput('');setSearchQuery('');setSelectedTopic(name);
    void loadPosts('',false,true,channelKey,name,sortMode,'',bookmarkedOnly);
  }

  function hasChannelPills(p: CommunityPost) {
    return Boolean((p.channels && p.channels.length > 0) || p.game);
  }

  function labels(p:CommunityPost){
    return p.channels?.map(c=><button key={c.key} type="button" className="community-game-pill v3-pill" disabled={!c.enabled}
      onClick={()=>selectChannel(c)}><ChannelIcon item={c}/><span>{c.name}</span></button>) ??
      (p.game && <span className="community-game-pill">{p.game.name}</span>);
  }

  function closePost(options?: { restoreScroll?: boolean }) {
    const saved = feedScrollRef.current;
    feedScrollRef.current = null;
    if (options?.restoreScroll === false || !saved) {
      pendingReturnRef.current = { type: 'reset' };
    } else {
      pendingReturnRef.current = { type: 'restore', scrollTop: saved.scrollTop, postId: saved.postId };
    }
    detailRequest.current++;
    detailGeneration.current++;
    selectedPostId.current = null;
    commentSubmitting.current = null;
    setSelectedPost(null);
    setSelectedPostViewerId(undefined);
    setEditingPost(false);
    setEditingComment(null);
    setEditingCommentContent('');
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
    const sourced = isSourcedPost(selectedPost);
    const safeSourceUrl = sourced ? toSafeHttpsUrl(selectedPost.sourceUrl) : null;
    return (
      <section ref={stageRef} className="page-stage community-stage">
        <div className="xlh-container xlh-detail-container">
          <button ref={backLinkRef} className="xlh-back-link" type="button" onClick={() => closePost()}>
            <IconArrowLeft />
            <span>返回社区</span>
          </button>
          {error ? <div className="error-banner" role="alert">{error}</div> : null}
          <article className="community-detail">
            {editingPost ? (
              <PostEditor post={selectedPost} viewer={viewerId} games={games} cancel={()=>setEditingPost(false)} login={onRequireLogin} submit={savePost}/>
            ) : (
              <>
                <div className="xlh-post-author-bar">
                  <div className="xlh-post-author-identity">
                    {sourced ? (
                      <span className={`xlh-origin-badge is-${selectedPost.contentOrigin}`}>
                        {formatOriginLabel(selectedPost.contentOrigin)}
                      </span>
                    ) : (
                      <UserAvatar name={selectedPost.author.displayName} size="md" />
                    )}
                    <div className="xlh-post-author-meta">
                      <strong>{sourced ? formatSourceName(selectedPost) : selectedPost.author.displayName}</strong>
                      <span>
                        {sourced ? formatSourceDateLabel(selectedPost) : formatDate(selectedPost.createdAt)}
                        {sourced ? ` · 整理：${selectedPost.author.displayName}` : ''}
                      </span>
                    </div>
                  </div>
                  {hasChannelPills(selectedPost) ? (
                    <div className="xlh-post-channel-pills">{labels(selectedPost)}</div>
                  ) : null}
                </div>
                <h1>
                  {selectedPost.isPinned ? <span className="xlh-post-badge pinned">置顶</span> : null}
                  {selectedPost.isFeatured ? <span className="xlh-post-badge featured">精华</span> : null}
                  {selectedPost.title}
                </h1>
                {sourced ? (
                  <div className="xlh-post-source-banner" aria-label="内容来源信息">
                    <span className={`xlh-origin-badge is-${selectedPost.contentOrigin}`}>
                      {formatOriginLabel(selectedPost.contentOrigin)}
                    </span>
                    <span className="xlh-post-source-text">
                      来源：{formatSourceName(selectedPost)} · {formatSourceDateLabel(selectedPost)} · 站内整理：{selectedPost.author.displayName}
                    </span>
                    {safeSourceUrl ? (
                      <a
                        className="xlh-post-source-link"
                        href={safeSourceUrl}
                        target="_blank"
                        rel="noopener noreferrer"
                      >
                        查看原文 ↗
                      </a>
                    ) : null}
                  </div>
                ) : null}
                {selectedPost.topics && selectedPost.topics.length > 0 ? (
                  <div className="post-topic-tags">
                    {selectedPost.topics.map((topic) => (
                      <button key={topic} type="button" className="post-topic-badge" onClick={() => { closePost({ restoreScroll: false }); handleSelectTopic(topic); }}>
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
    <section ref={stageRef} className="page-stage community-stage">
      <div className="xlh-container v3-grid">
        <ChannelSidebar key={viewerId} viewer={viewerId} active={active} select={selectChannel} login={onRequireLogin}/>
        <div className="xlh-hub-main">
          <header className="xlh-feed-header"><h1>{active?.name || '玩家社区'}</h1></header>

          {onCreatePost ? (
            <button
              type="button"
              className="xlh-compose-trigger"
              aria-label="+ 发布新帖"
              onClick={() => onCreatePost(active)}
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
                  ['latest', '最新']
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
                placeholder="搜索帖子或 #话题"
              />
              {searchQuery ? (
                <button type="button" className="xlh-search-clear" onClick={handleClearSearch}>
                  清除
                </button>
              ) : null}
              <button type="submit" className="xlh-search-btn">搜索</button>
            </form>
          </div>

          {isTopicSearch && <div className="v3-hints">
            {hints.items.map(t=><button type="button" key={t.name} onClick={()=>chooseHint(t.name)}>#{t.name} · {t.count}</button>)}
            {hints.error && <button onClick={hints.retry}>重试</button>}
          </div>}
          <div className="v3-filter">
            <label><input type="checkbox" checked={featured} onChange={e=>{setFeatured(e.target.checked);void loadPosts('',false,true,channelKey,selectedTopic,sortMode,searchQuery,bookmarkedOnly,e.target.checked);}}/> 只看精华</label>
            {selectedTopic && <button type="button" className="post-topic-badge" onClick={()=>handleSelectTopic('')}>#{selectedTopic} ×</button>}
          </div>
          {error ? <div className="error-banner" role="alert">{error}</div> : null}
          {loading && posts.length === 0 ? <p className="empty-state">正在加载社区…</p> : posts.length === 0 ? (
            <div className="empty-state-card">
              <p>{selectedTopic || channelKey ? '当前筛选下还没有帖子。' : '还没有帖子，来发布第一篇攻略或讨论吧。'}</p>
              {onCreatePost ? (
                <button type="button" className="primary-cta" onClick={() => onCreatePost(active)}>
                  <IconPenLine />
                  <span>发布第一篇帖子</span>
                </button>
              ) : null}
            </div>
          ) : (
            <div className="xlh-feed-list">{posts.map((post) => {
              const sourced = isSourcedPost(post);
              const excerpt = formatPostExcerpt(post);
              return (
              <article className="xlh-post-card" key={post.id}>
                <div className="xlh-post-card-top">
                  {sourced ? (
                    <div className="xlh-post-author xlh-post-author--sourced">
                      <span className={`xlh-origin-badge is-${post.contentOrigin}`}>{formatOriginLabel(post.contentOrigin)}</span>
                      <span className="xlh-author-name">{formatSourceName(post)}</span>
                      <span className="xlh-meta-dot" aria-hidden="true">·</span>
                      <time className="xlh-post-date">{formatSourceDateLabel(post)}</time>
                      <span className="xlh-post-curator">整理：{post.author.displayName}</span>
                    </div>
                  ) : (
                    <div className="xlh-post-author">
                      <UserAvatar name={post.author.displayName} size="sm" />
                      <span className="xlh-author-name">{post.author.displayName}</span>
                      <span className="xlh-meta-dot" aria-hidden="true">·</span>
                      <time className="xlh-post-date">{formatDate(post.createdAt)}</time>
                    </div>
                  )}
                  {hasChannelPills(post) ? <div className="xlh-post-channel-pills">{labels(post)}</div> : null}
                </div>

                <button
                  type="button"
                  className="xlh-post-card-main"
                  data-post-card-id={post.id}
                  onClick={() => void openPost(post.id)}
                >
                  <h2>
                    {post.isPinned ? <span className="xlh-post-badge pinned">置顶</span> : null}
                    {post.isFeatured ? <span className="xlh-post-badge featured">精华</span> : null}
                    {post.title}
                  </h2>
                  <p>{excerpt}</p>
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
              );
            })}</div>
          )}
          {nextCursor ? <button className="load-more" type="button" onClick={() => void loadPosts(nextCursor, true)}>加载更多帖子</button> : null}
        </div>

      </div>
    </section>
  );
}

function isSourcedPost(post: CommunityPost): boolean {
  return post.contentOrigin === 'repost' || post.contentOrigin === 'official_notice';
}

function formatOriginLabel(origin?: ContentOrigin): string {
  if (origin === 'official_notice') return '游戏方公告';
  if (origin === 'repost') return '转载';
  return '';
}

function formatSourceName(post: CommunityPost): string {
  const name = post.sourceName?.trim();
  if (name) return name;
  return post.contentOrigin === 'official_notice' ? '游戏方公告' : '转载内容';
}

function formatSourceDateLabel(post: CommunityPost): string {
  const pub = post.sourcePublishedAt?.trim();
  if (pub) return `原发于 ${pub}`;
  return `整理于 ${formatDate(post.createdAt)}`;
}

function formatDate(value: string) {
  return new Intl.DateTimeFormat('zh-CN', { dateStyle: 'medium' }).format(new Date(value));
}

function messageOf(error: unknown, fallback: string) {
  return error instanceof Error ? error.message : fallback;
}
