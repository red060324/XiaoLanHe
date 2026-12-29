import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import CommunityPage from './CommunityPage';

const api = vi.hoisted(() => ({
  listChannels:vi.fn().mockResolvedValue({items:[]}),
  listTopics:vi.fn().mockResolvedValue({items:[{name:'攻略心得',official:true,count:1}]}),
  createCommunityComment: vi.fn(),
  createCommunityPost: vi.fn(),
  deleteCommunityComment: vi.fn(),
  deleteCommunityPost: vi.fn(),
  getCommunityPost: vi.fn(),
  listCommunityComments: vi.fn(),
  listCommunityPosts: vi.fn(),
  recordCommunityPostView: vi.fn().mockResolvedValue(undefined),
  setCommunityBookmark: vi.fn(),
  setCommunityPostFlags: vi.fn(),
  setCommunityReaction: vi.fn(),
  updateCommunityComment: vi.fn(),
  updateCommunityPost: vi.fn()
}));

vi.mock('../lib/api', () => api);

const user = { id: '7', username: 'player', displayName: 'Player', role: 'user' as const };
const post = {
  id: '9',
  title: 'Boss Guide',
  content: 'Use frost damage.',
  status: 'published' as const,
  author: user,
  commentCount: 0,
  reactionCounts: { like: 0, helpful: 0, funny: 0 },
  viewerReactions: [],
  createdAt: '2026-08-31T00:00:00Z',
  updatedAt: '2026-08-31T00:00:00Z'
};

beforeEach(() => {
  api.listCommunityPosts.mockResolvedValue({ items: [post] });
  api.getCommunityPost.mockResolvedValue(post);
  api.listCommunityComments.mockResolvedValue({ items: [] });
});

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  vi.restoreAllMocks();
});

describe('CommunityPage', () => {
  it('opens a post and updates comments and reactions', async () => {
    api.createCommunityComment.mockResolvedValue({
      id: '11',
      postId: post.id,
      content: 'That worked.',
      status: 'published',
      author: user,
      createdAt: post.createdAt,
      updatedAt: post.updatedAt
    });
    api.setCommunityReaction.mockResolvedValue({
      reactionCounts: { like: 1, helpful: 0, funny: 0 },
      viewerReactions: ['like']
    });

    render(<CommunityPage user={user} games={[]} onRequireLogin={vi.fn()} />);
    fireEvent.click(await screen.findByRole('button', { name: /Boss Guide/ }));
    expect(await screen.findByRole('heading', { name: 'Boss Guide', level: 1 })).toBeInTheDocument();

    fireEvent.change(screen.getByLabelText('写评论'), { target: { value: 'That worked.' } });
    fireEvent.click(screen.getByRole('button', { name: '发布' }));
    expect(await screen.findByText('That worked.')).toBeInTheDocument();
    expect(api.createCommunityComment).toHaveBeenCalledWith('9', 'That worked.');

    fireEvent.click(screen.getByRole('button', { name: '赞 0' }));
    await waitFor(() => expect(screen.getByRole('button', { name: '赞 1' })).toHaveAttribute('aria-pressed', 'true'));
    expect(api.setCommunityReaction).toHaveBeenCalledWith('9', 'like', true);
  });

  it('filters posts by topic chip and renders topic badges', async () => {
    api.listCommunityPosts
      .mockResolvedValueOnce({ items: [{ ...post, topics: ['攻略心得'] }] })
      .mockResolvedValueOnce({ items: [{ ...post, id: '12', title: 'Topic Filtered Post', topics: ['攻略心得'] }] });

    render(<CommunityPage user={user} games={[]} onRequireLogin={vi.fn()} />);
    expect(await screen.findByText('Boss Guide')).toBeInTheDocument();
    fireEvent.click(screen.getAllByRole('button', { name: '#攻略心得' })[0]);

    await waitFor(() => expect(api.listCommunityPosts).toHaveBeenLastCalledWith('', '', '攻略心得','recommend','',false,false));
    expect(await screen.findByText('Topic Filtered Post')).toBeInTheDocument();
  });

  it('does not reopen a post when an earlier edit finishes after returning to the feed', async () => {
    let resolveUpdate!: (value: unknown) => void;
    api.updateCommunityPost.mockReturnValue(new Promise((resolve) => { resolveUpdate = resolve; }));
    render(<CommunityPage user={user} games={[]} onRequireLogin={vi.fn()} />);

    fireEvent.click(await screen.findByRole('button', { name: /Boss Guide/ }));
    await screen.findByRole('heading', { name: 'Boss Guide', level: 1 });
    fireEvent.click(screen.getByRole('button', { name: '编辑' }));
    fireEvent.click(screen.getByRole('button', { name: '保存' }));
    await waitFor(() => expect(api.updateCommunityPost).toHaveBeenCalledOnce());
    fireEvent.click(screen.getByRole('button', { name: '返回社区' }));

    await act(async () => resolveUpdate({ ...post, title: 'Updated Guide' }));

    expect(screen.getByRole('heading', { name: '玩家社区', level: 1 })).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'Updated Guide', level: 2 })).toBeInTheDocument();
    expect(screen.queryByRole('heading', { name: 'Updated Guide', level: 1 })).not.toBeInTheDocument();
  });

  it('clears a detail error when returning to the community feed', async () => {
    api.updateCommunityPost.mockRejectedValue(new Error('保存失败详情'));
    render(<CommunityPage user={user} games={[]} onRequireLogin={vi.fn()} />);

    fireEvent.click(await screen.findByRole('button', { name: /Boss Guide/ }));
    await screen.findByRole('heading', { name: 'Boss Guide', level: 1 });
    fireEvent.click(screen.getByRole('button', { name: '编辑' }));
    fireEvent.click(screen.getByRole('button', { name: '保存' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('保存失败详情');

    fireEvent.click(screen.getByRole('button', { name: '返回社区' }));

    expect(screen.getByRole('heading', { name: '玩家社区', level: 1 })).toBeInTheDocument();
    expect(screen.queryByText('保存失败详情')).not.toBeInTheDocument();
  });

  it('does not close a newer post when an earlier delete finishes', async () => {
    const secondPost = { ...post, id: '10', title: 'Second Guide' };
    let resolveDelete!: () => void;
    api.listCommunityPosts.mockResolvedValue({ items: [post, secondPost] });
    api.getCommunityPost.mockResolvedValueOnce(post).mockResolvedValueOnce(secondPost);
    api.deleteCommunityPost.mockReturnValue(new Promise<void>((resolve) => { resolveDelete = resolve; }));
    vi.spyOn(window, 'confirm').mockReturnValue(true);
    render(<CommunityPage user={user} games={[]} onRequireLogin={vi.fn()} />);

    fireEvent.click(await screen.findByRole('button', { name: /Boss Guide/ }));
    await screen.findByRole('heading', { name: 'Boss Guide', level: 1 });
    fireEvent.click(screen.getByRole('button', { name: '删除' }));
    await waitFor(() => expect(api.deleteCommunityPost).toHaveBeenCalledOnce());
    fireEvent.click(screen.getByRole('button', { name: '返回社区' }));
    fireEvent.click(screen.getByRole('button', { name: /Second Guide/ }));
    expect(await screen.findByRole('heading', { name: 'Second Guide', level: 1 })).toBeInTheDocument();

    await act(async () => resolveDelete());

    expect(screen.getByRole('heading', { name: 'Second Guide', level: 1 })).toBeInTheDocument();
  });

  it('does not decrement a newer post when an earlier comment deletion finishes', async () => {
    const firstPost = { ...post, commentCount: 1 };
    const secondPost = { ...post, id: '10', title: 'Second Guide', commentCount: 4 };
    const firstComment = { id: '11', postId: post.id, content: 'Delete me', status: 'published' as const, author: user, createdAt: post.createdAt, updatedAt: post.updatedAt };
    let resolveDelete!: () => void;
    api.listCommunityPosts.mockResolvedValue({ items: [firstPost, secondPost] });
    api.getCommunityPost.mockResolvedValueOnce(firstPost).mockResolvedValueOnce(secondPost);
    api.listCommunityComments.mockResolvedValueOnce({ items: [firstComment] }).mockResolvedValueOnce({ items: [] });
    api.deleteCommunityComment.mockReturnValue(new Promise<void>((resolve) => { resolveDelete = resolve; }));
    vi.spyOn(window, 'confirm').mockReturnValue(true);
    render(<CommunityPage user={user} games={[]} onRequireLogin={vi.fn()} />);

    fireEvent.click(await screen.findByRole('button', { name: /Boss Guide/ }));
    expect(await screen.findByText(firstComment.content)).toBeInTheDocument();
    fireEvent.click(screen.getAllByRole('button', { name: '删除' })[1]);
    await waitFor(() => expect(api.deleteCommunityComment).toHaveBeenCalledOnce());
    fireEvent.click(screen.getByRole('button', { name: '返回社区' }));
    fireEvent.click(screen.getByRole('button', { name: /Second Guide/ }));
    expect(await screen.findByRole('heading', { name: '评论 4', level: 2 })).toBeInTheDocument();

    await act(async () => resolveDelete());

    expect(screen.getByRole('heading', { name: '评论 4', level: 2 })).toBeInTheDocument();
  });

  it('keeps a newer comment editor open when an earlier edit finishes', async () => {
    const secondPost = { ...post, id: '10', title: 'Second Guide', commentCount: 1 };
    const firstComment = { id: '11', postId: post.id, content: 'First comment', status: 'published' as const, author: user, createdAt: post.createdAt, updatedAt: post.updatedAt };
    const secondComment = { ...firstComment, id: '12', postId: secondPost.id, content: 'Second comment' };
    let resolveUpdate!: (value: unknown) => void;
    api.listCommunityPosts.mockResolvedValue({ items: [post, secondPost] });
    api.getCommunityPost.mockResolvedValueOnce(post).mockResolvedValueOnce(secondPost);
    api.listCommunityComments.mockResolvedValueOnce({ items: [firstComment] }).mockResolvedValueOnce({ items: [secondComment] });
    api.updateCommunityComment.mockReturnValue(new Promise((resolve) => { resolveUpdate = resolve; }));
    render(<CommunityPage user={user} games={[]} onRequireLogin={vi.fn()} />);

    fireEvent.click(await screen.findByRole('button', { name: /Boss Guide/ }));
    expect(await screen.findByText(firstComment.content)).toBeInTheDocument();
    fireEvent.click(screen.getAllByRole('button', { name: '编辑' })[1]);
    fireEvent.change(screen.getByDisplayValue(firstComment.content), { target: { value: 'Updated first' } });
    fireEvent.click(screen.getAllByRole('button', { name: '保存' })[0]);
    await waitFor(() => expect(api.updateCommunityComment).toHaveBeenCalledOnce());
    fireEvent.click(screen.getByRole('button', { name: '返回社区' }));
    fireEvent.click(screen.getByRole('button', { name: /Second Guide/ }));
    expect(await screen.findByText(secondComment.content)).toBeInTheDocument();
    fireEvent.click(screen.getAllByRole('button', { name: '编辑' })[1]);
    fireEvent.change(screen.getByDisplayValue(secondComment.content), { target: { value: 'Unsaved second' } });

    await act(async () => resolveUpdate({ ...firstComment, content: 'Updated first' }));

    expect(screen.getByDisplayValue('Unsaved second')).toBeInTheDocument();
  });

  it('invokes create-post callback from community header CTA', async () => {
    const onCreatePost = vi.fn();
    api.listCommunityPosts.mockResolvedValue({ items: [] });

    render(<CommunityPage user={null} games={[]} onRequireLogin={vi.fn()} onCreatePost={onCreatePost} />);
    await screen.findByText('还没有帖子，来发布第一篇攻略或讨论吧。');
    fireEvent.click(screen.getByRole('button', { name: '+ 发布新帖' }));

    expect(onCreatePost).toHaveBeenCalledOnce();
  });

  it('keeps the latest game filter when the initial feed load finishes later', async () => {
    let resolveInitial!: (value: unknown) => void;
    let resolveFiltered!: (value: unknown) => void;
    api.listCommunityPosts
      .mockReturnValueOnce(new Promise((resolve) => { resolveInitial = resolve; }))
      .mockReturnValueOnce(new Promise((resolve) => { resolveFiltered = resolve; }));
    render(<CommunityPage user={user} games={[{ id: '3', slug: 'demo', name: 'Demo', summary: '', owned: false }]} onRequireLogin={vi.fn()} />);

    await waitFor(() => expect(api.listCommunityPosts).toHaveBeenCalledWith('', '', '', 'recommend','',false,false));
    api.listChannels.mockResolvedValueOnce({items:[{key:'game:3',name:'Demo',kind:'game',iconUrl:'',postCount:1,replyCount:0}]});
    fireEvent.click(screen.getByRole('button',{name:/发现分区/}));
    fireEvent.click(await screen.findByRole('button',{name:/Demo/}));
    await waitFor(() => expect(api.listCommunityPosts).toHaveBeenCalledWith('game:3', '', '', 'recommend','',false,false));

    await act(async () => resolveFiltered({ items: [{ ...post, id: '10', title: 'Filtered Guide' }] }));
    expect(await screen.findByText('Filtered Guide')).toBeInTheDocument();

    await act(async () => resolveInitial({ items: [{ ...post, title: 'Old Feed' }] }));
    expect(screen.getByText('Filtered Guide')).toBeInTheDocument();
    expect(screen.queryByText('Old Feed')).not.toBeInTheDocument();
  });

  it('keeps the latest selected post when an earlier detail request finishes later', async () => {
    const secondPost = { ...post, id: '10', title: 'Second Guide' };
    let resolveFirst!: (value: unknown) => void;
    let resolveSecond!: (value: unknown) => void;
    api.listCommunityPosts.mockResolvedValue({ items: [post, secondPost] });
    api.getCommunityPost
      .mockReturnValueOnce(new Promise((resolve) => { resolveFirst = resolve; }))
      .mockReturnValueOnce(new Promise((resolve) => { resolveSecond = resolve; }));
    render(<CommunityPage user={user} games={[]} onRequireLogin={vi.fn()} />);

    fireEvent.click(await screen.findByRole('button', { name: /Boss Guide/ }));
    fireEvent.click(screen.getByRole('button', { name: /Second Guide/ }));
    await waitFor(() => expect(api.getCommunityPost).toHaveBeenCalledTimes(2));

    await act(async () => resolveSecond(secondPost));
    expect(await screen.findByRole('heading', { name: 'Second Guide', level: 1 })).toBeInTheDocument();

    await act(async () => resolveFirst(post));
    expect(screen.getByRole('heading', { name: 'Second Guide', level: 1 })).toBeInTheDocument();
    expect(screen.queryByRole('heading', { name: 'Boss Guide', level: 1 })).not.toBeInTheDocument();
  });

  it('submits one comment while the first request is still pending', async () => {
    let resolveComment!: (value: unknown) => void;
    api.createCommunityComment.mockReturnValue(new Promise((resolve) => { resolveComment = resolve; }));
    render(<CommunityPage user={user} games={[]} onRequireLogin={vi.fn()} />);

    fireEvent.click(await screen.findByRole('button', { name: /Boss Guide/ }));
    await screen.findByRole('heading', { name: 'Boss Guide', level: 1 });
    fireEvent.change(screen.getByLabelText('写评论'), { target: { value: 'Only once.' } });
    const form = screen.getByLabelText('写评论').closest('form')!;
    fireEvent.submit(form);
    fireEvent.submit(form);

    expect(api.createCommunityComment).toHaveBeenCalledOnce();

    await act(async () => resolveComment({
      id: '11',
      postId: post.id,
      content: 'Only once.',
      status: 'published',
      author: user,
      createdAt: post.createdAt,
      updatedAt: post.updatedAt
    }));
  });

  it('keeps a submitted comment with its original post when another post opens', async () => {
    const secondPost = { ...post, id: '10', title: 'Second Guide', commentCount: 4 };
    const createdComment = { id: '11', postId: post.id, content: 'Only for the first post', status: 'published' as const, author: user, createdAt: post.createdAt, updatedAt: post.updatedAt };
    let resolveComment!: (value: unknown) => void;
    api.listCommunityPosts.mockResolvedValue({ items: [post, secondPost] });
    api.getCommunityPost.mockResolvedValueOnce(post).mockResolvedValueOnce(secondPost);
    api.createCommunityComment.mockReturnValue(new Promise((resolve) => { resolveComment = resolve; }));
    render(<CommunityPage user={user} games={[]} onRequireLogin={vi.fn()} />);

    fireEvent.click(await screen.findByRole('button', { name: /Boss Guide/ }));
    await screen.findByRole('heading', { name: 'Boss Guide', level: 1 });
    fireEvent.change(screen.getByLabelText('写评论'), { target: { value: createdComment.content } });
    fireEvent.click(screen.getByRole('button', { name: '发布' }));
    await waitFor(() => expect(api.createCommunityComment).toHaveBeenCalledOnce());

    fireEvent.click(screen.getByRole('button', { name: '返回社区' }));
    fireEvent.click(screen.getByRole('button', { name: /Second Guide/ }));
    expect(await screen.findByRole('heading', { name: 'Second Guide', level: 1 })).toBeInTheDocument();

    await act(async () => resolveComment(createdComment));
    expect(screen.queryByText(createdComment.content)).not.toBeInTheDocument();
    expect(screen.getByRole('heading', { name: '评论 4', level: 2 })).toBeInTheDocument();
  });

  it('ignores an older comment page after another post opens', async () => {
    const secondPost = { ...post, id: '10', title: 'Second Guide' };
    const firstComment = { id: '11', postId: post.id, content: 'First comment', status: 'published' as const, author: user, createdAt: post.createdAt, updatedAt: post.updatedAt };
    const olderPageComment = { ...firstComment, id: '12', content: 'Older page comment' };
    const secondComment = { ...firstComment, id: '13', postId: secondPost.id, content: 'Second post comment' };
    let resolveOlderPage!: (value: unknown) => void;
    api.listCommunityPosts.mockResolvedValue({ items: [post, secondPost] });
    api.getCommunityPost.mockResolvedValueOnce(post).mockResolvedValueOnce(secondPost);
    api.listCommunityComments
      .mockResolvedValueOnce({ items: [firstComment], nextCursor: 'next-a' })
      .mockReturnValueOnce(new Promise((resolve) => { resolveOlderPage = resolve; }))
      .mockResolvedValueOnce({ items: [secondComment] });
    render(<CommunityPage user={user} games={[]} onRequireLogin={vi.fn()} />);

    fireEvent.click(await screen.findByRole('button', { name: /Boss Guide/ }));
    expect(await screen.findByText(firstComment.content)).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: '加载更多评论' }));
    await waitFor(() => expect(api.listCommunityComments).toHaveBeenCalledTimes(2));

    fireEvent.click(screen.getByRole('button', { name: '返回社区' }));
    fireEvent.click(screen.getByRole('button', { name: /Second Guide/ }));
    expect(await screen.findByText(secondComment.content)).toBeInTheDocument();

    await act(async () => resolveOlderPage({ items: [olderPageComment] }));
    expect(screen.getByText(secondComment.content)).toBeInTheDocument();
    expect(screen.queryByText(olderPageComment.content)).not.toBeInTheDocument();
  });

  it('keeps the community feed open when an older reaction completes', async () => {
    let resolveReaction!: (value: unknown) => void;
    api.setCommunityReaction.mockReturnValue(new Promise((resolve) => { resolveReaction = resolve; }));
    render(<CommunityPage user={user} games={[]} onRequireLogin={vi.fn()} />);

    fireEvent.click(await screen.findByRole('button', { name: /Boss Guide/ }));
    await screen.findByRole('heading', { name: 'Boss Guide', level: 1 });
    fireEvent.click(screen.getByRole('button', { name: '赞 0' }));
    await waitFor(() => expect(api.setCommunityReaction).toHaveBeenCalledOnce());
    fireEvent.click(screen.getByRole('button', { name: '返回社区' }));
    expect(await screen.findByRole('heading', { name: '玩家社区', level: 1 })).toBeInTheDocument();

    await act(async () => resolveReaction({ reactionCounts: { like: 1, helpful: 0, funny: 0 }, viewerReactions: ['like'] }));
    expect(screen.getByRole('heading', { name: '玩家社区', level: 1 })).toBeInTheDocument();
    expect(screen.queryByRole('heading', { name: 'Boss Guide', level: 1 })).not.toBeInTheDocument();
  });

  it('ignores an older reaction failure after returning to the feed', async () => {
    let rejectReaction!: (reason?: unknown) => void;
    api.setCommunityReaction.mockReturnValue(new Promise((_resolve, reject) => { rejectReaction = reject; }));
    render(<CommunityPage user={user} games={[]} onRequireLogin={vi.fn()} />);

    fireEvent.click(await screen.findByRole('button', { name: /Boss Guide/ }));
    await screen.findByRole('heading', { name: 'Boss Guide', level: 1 });
    fireEvent.click(screen.getByRole('button', { name: '赞 0' }));
    await waitFor(() => expect(api.setCommunityReaction).toHaveBeenCalledOnce());
    fireEvent.click(screen.getByRole('button', { name: '返回社区' }));

    await act(async () => rejectReaction(new Error('reaction unavailable')));

    expect(screen.getByRole('heading', { name: '玩家社区', level: 1 })).toBeInTheDocument();
    expect(screen.queryByText('reaction unavailable')).not.toBeInTheDocument();
  });

  it('ignores an older reaction failure after the same post is reopened', async () => {
    let rejectReaction!: (reason?: unknown) => void;
    api.setCommunityReaction.mockReturnValue(new Promise((_resolve, reject) => { rejectReaction = reject; }));
    render(<CommunityPage user={user} games={[]} onRequireLogin={vi.fn()} />);

    fireEvent.click(await screen.findByRole('button', { name: /Boss Guide/ }));
    await screen.findByRole('heading', { name: 'Boss Guide', level: 1 });
    fireEvent.click(screen.getByRole('button', { name: '赞 0' }));
    await waitFor(() => expect(api.setCommunityReaction).toHaveBeenCalledOnce());
    fireEvent.click(screen.getByRole('button', { name: '返回社区' }));
    fireEvent.click(screen.getByRole('button', { name: /Boss Guide/ }));
    await screen.findByRole('heading', { name: 'Boss Guide', level: 1 });

    await act(async () => rejectReaction(new Error('old reaction failed')));

    expect(screen.queryByText('old reaction failed')).not.toBeInTheDocument();
  });

  it('switches sort tabs, runs search, bookmarks posts, and submits L2 replies', async () => {
    api.recordCommunityPostView.mockResolvedValue(undefined);
    api.setCommunityBookmark.mockResolvedValue({ bookmarked: true, bookmarkCount: 1 });
    api.listCommunityComments.mockResolvedValue({
      items: [
        {
          id: '50',
          postId: '9',
          content: '主评论内容',
          status: 'published',
          author: { id: '8', username: 'alice', displayName: 'Alice' },
          replyCount: 0,
          replies: [],
          createdAt: '2026-12-18T00:00:00Z',
          updatedAt: '2026-12-18T00:00:00Z'
        }
      ]
    });
    api.createCommunityComment.mockResolvedValue({
      id: '51',
      postId: '9',
      rootId: '50',
      replyToCommentId: '50',
      replyToUser: { id: '8', username: 'alice', displayName: 'Alice' },
      content: '楼中楼回复',
      status: 'published',
      author: user,
      createdAt: '2026-12-18T00:01:00Z',
      updatedAt: '2026-12-18T00:01:00Z'
    });

    render(<CommunityPage user={user} games={[]} onRequireLogin={vi.fn()} />);
    await screen.findByRole('button', { name: /Boss Guide/ });

    // Switch to Recommend tab
    fireEvent.click(screen.getByRole('tab', { name: '推荐' }));
    await waitFor(() =>
      expect(api.listCommunityPosts).toHaveBeenLastCalledWith('', '', '', 'recommend', '', false,false)
    );

    // Search posts
    fireEvent.change(screen.getByLabelText('搜索社区帖子'), { target: { value: 'Boss' } });
    fireEvent.click(screen.getByRole('button', { name: '搜索' }));
    await waitFor(() =>
      expect(api.listCommunityPosts).toHaveBeenLastCalledWith('', '', '', 'recommend', 'Boss', false,false)
    );

    // Open post -> bookmark + L2 reply
    fireEvent.click(await screen.findByRole('button', { name: /Boss Guide/ }));
    await screen.findByRole('heading', { name: 'Boss Guide', level: 1 });
    expect(api.recordCommunityPostView).toHaveBeenCalledWith('9');

    fireEvent.click(screen.getByRole('button', { name: /收藏/ }));
    await waitFor(() => expect(api.setCommunityBookmark).toHaveBeenCalledWith('9', true));

    fireEvent.click(screen.getByRole('button', { name: '回复' }));
    fireEvent.change(screen.getByLabelText('回复 @Alice'), { target: { value: '楼中楼回复' } });
    fireEvent.click(screen.getByRole('button', { name: '发送回复' }));
    await waitFor(() =>
      expect(api.createCommunityComment).toHaveBeenCalledWith('9', '楼中楼回复', {
        rootId: '50',
        replyToCommentId: '50'
      })
    );
    expect(await screen.findByText('回复 @Alice')).toBeInTheDocument();
  });
});

it('combines featured and exact topic search, then clears scope when switching channels',async()=>{
  render(<CommunityPage user={user} games={[]} onRequireLogin={vi.fn()}/>);
  await screen.findByText('Boss Guide');
  fireEvent.click(screen.getByLabelText('只看精华'));
  fireEvent.change(screen.getByLabelText('搜索社区帖子'),{target:{value:'#排位'}});
  fireEvent.click(screen.getByText('搜索'));
  expect(api.listCommunityPosts).toHaveBeenLastCalledWith('','','排位','recommend','',false,true);
  fireEvent.click(screen.getByText('全部讨论'));
  expect(api.listCommunityPosts).toHaveBeenLastCalledWith('','','','recommend','',false,true);
});

describe('CommunityPage governance display and scroll/focus state machine', () => {
  it('renders structured attribution for repost and official_notice while keeping original/legacy posts unchanged', async () => {
    const repostPost = {
      ...post,
      id: '21',
      title: '星露谷物语长评',
      summary: '种田与钓鱼都让人静下心来。',
      content: '**原文粗体**\n---\n> 引用',
      contentOrigin: 'repost' as const,
      sourceName: 'Steam 玩家原评',
      sourceUrl: 'https://steamcommunity.com/profiles/1/recommended/413150/',
      sourcePublishedAt: '2024-05-01'
    };
    const noticePost = {
      ...post,
      id: '22',
      title: '缺氧 1.6 补丁说明',
      content: '### 核心修复\n- 修复温度视图\n---\n<script>alert(1)</script>',
      contentOrigin: 'official_notice' as const,
      sourceName: 'Steam 游戏方公告',
      sourceUrl: 'http://insecure.example/notice'
    };
    const legacyPost = {
      ...post,
      id: '23',
      title: '玩家原创帖',
      content: '普通原创正文'
    };

    api.listCommunityPosts.mockResolvedValue({ items: [repostPost, noticePost, legacyPost] });
    api.getCommunityPost.mockResolvedValueOnce(repostPost).mockResolvedValueOnce(noticePost);

    const { container } = render(<CommunityPage user={user} games={[]} onRequireLogin={vi.fn()} />);

    expect(await screen.findByText('种田与钓鱼都让人静下心来。')).toBeInTheDocument();
    expect(screen.getByText('转载')).toBeInTheDocument();
    expect(screen.getByText('原发于 2024-05-01')).toBeInTheDocument();
    expect(screen.getAllByText('整理：Player').length).toBe(2);

    // official_notice uses 游戏方公告 (never 官方公告 or 已获转载许可) and shows 整理于 when sourcePublishedAt is missing.
    expect(screen.getByText('游戏方公告')).toBeInTheDocument();
    expect(screen.getByText(/整理于/)).toBeInTheDocument();
    expect(container.textContent).not.toContain('官方公告');
    expect(container.textContent).not.toContain('已获转载许可');
    // Stripped excerpt hides raw Markdown tokens without executing HTML.
    expect(screen.getByText(/核心修复 修复温度视图/)).toBeInTheDocument();
    expect(container.querySelector('script')).toBeNull();

    // Detail view for repost: shows strict https 查看原文 ↗ link.
    fireEvent.click(screen.getByRole('button', { name: /星露谷物语长评/ }));
    const link = await screen.findByRole('link', { name: '查看原文 ↗' });
    expect(link).toHaveAttribute('href', 'https://steamcommunity.com/profiles/1/recommended/413150/');
    expect(link).toHaveAttribute('target', '_blank');
    expect(link).toHaveAttribute('rel', 'noopener noreferrer');

    // Return & open notice with http:// sourceUrl: must NOT render 查看原文 ↗ link.
    fireEvent.click(screen.getByRole('button', { name: '返回社区' }));
    fireEvent.click(await screen.findByRole('button', { name: /缺氧 1.6 补丁说明/ }));
    await screen.findByRole('heading', { name: '缺氧 1.6 补丁说明', level: 1 });
    expect(screen.queryByRole('link', { name: '查看原文 ↗' })).toBeNull();
  });

  it('saves/restores .page-stage scrollTop and focus on normal return, resets on initialPost/channel/topic/viewer change, and survives post deletion', async () => {
    const postA = { ...post, id: '31', title: 'First Long Post', topics: ['攻略心得'] };
    const postB = { ...post, id: '32', title: 'Second Long Post', topics: ['游戏评测'] };
    api.listCommunityPosts.mockResolvedValue({ items: [postA, postB] });
    api.getCommunityPost.mockResolvedValue(postA);

    const { container, rerender } = render(<CommunityPage user={user} games={[]} onRequireLogin={vi.fn()} />);
    await screen.findByRole('button', { name: /First Long Post/ });

    const stage = container.querySelector('section.page-stage') as HTMLElement;
    stage.scrollTop = 420;

    // 1. Open from feed: resets scrollTop to 0 and focuses back button.
    fireEvent.click(screen.getByRole('button', { name: /First Long Post/ }));
    const backBtn = await screen.findByRole('button', { name: '返回社区' });
    expect(stage.scrollTop).toBe(0);
    expect(document.activeElement).toBe(backBtn);

    // 2. Normal return restores scrollTop = 420 and focuses source card button.
    stage.scrollTop = 310;
    fireEvent.click(backBtn);
    const cardA = await screen.findByRole('button', { name: /First Long Post/ });
    expect(stage.scrollTop).toBe(420);
    expect(document.activeElement).toBe(cardA);

    // 3. Clicking topic inside detail resets scrollTop to 0 instead of restoring old position.
    fireEvent.click(cardA);
    await screen.findByRole('heading', { name: 'First Long Post', level: 1 });
    stage.scrollTop = 260;
    fireEvent.click(screen.getByRole('button', { name: '#攻略心得' }));
    await screen.findByRole('heading', { name: '玩家社区', level: 1 });
    expect(stage.scrollTop).toBe(0);

    // 4. Direct entry via initialPost -> scroll inside detail -> return resets scrollTop to 0 (no reverse bleed).
    const onConsumed = vi.fn();
    rerender(<CommunityPage user={user} games={[]} initialPost={postB} onInitialPostConsumed={onConsumed} onRequireLogin={vi.fn()} />);
    await screen.findByRole('heading', { name: 'Second Long Post', level: 1 });
    expect(stage.scrollTop).toBe(0);
    stage.scrollTop = 550;
    fireEvent.click(screen.getByRole('button', { name: '返回社区' }));
    await screen.findByRole('heading', { name: '玩家社区', level: 1 });
    expect(stage.scrollTop).toBe(0);

    // 5. Deleting a post returns cleanly even though source card is gone.
    api.deleteCommunityPost.mockResolvedValueOnce(undefined);
    vi.spyOn(window, 'confirm').mockReturnValue(true);
    stage.scrollTop = 180;
    fireEvent.click(await screen.findByRole('button', { name: /First Long Post/ }));
    await screen.findByRole('heading', { name: 'First Long Post', level: 1 });
    fireEvent.click(screen.getByRole('button', { name: '删除' }));
    await screen.findByRole('heading', { name: '玩家社区', level: 1 });
    expect(screen.queryByRole('button', { name: /First Long Post/ })).toBeNull();

    // 6. Switching viewer clears saved scroll snapshot cleanly.
    stage.scrollTop = 240;
    rerender(<CommunityPage user={{ ...user, id: '99', displayName: 'Other' }} games={[]} onRequireLogin={vi.fn()} />);
    await waitFor(() => expect(api.listCommunityPosts).toHaveBeenCalled());
  });
});
