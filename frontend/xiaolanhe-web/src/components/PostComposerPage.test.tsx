import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import PostComposerPage from './PostComposerPage';

const api = vi.hoisted(() => ({
  listChannels: vi.fn().mockResolvedValue({ items: [] }),
  listTopics: vi.fn().mockResolvedValue({ items: [{ name: '攻略心得', official: true, count: 1 }] }),
  createCommunityPost: vi.fn()
}));

vi.mock('../lib/api', () => api);

const user = { id: '7', username: 'player', displayName: 'Player', role: 'user' as const };

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe('PostComposerPage', () => {
  it('submits selected preset and custom topics with the post', async () => {
    const created = {
      id: '20',
      title: 'Apex 新赛季攻略',
      content: '核心改动与上分技巧。',
      topics: ['攻略心得', '新手开荒'],
      status: 'published' as const,
      author: user,
      commentCount: 0,
      reactionCounts: { like: 0, helpful: 0, funny: 0 },
      viewerReactions: [],
      createdAt: '2026-12-14T00:00:00Z',
      updatedAt: '2026-12-14T00:00:00Z'
    };
    api.createCommunityPost.mockResolvedValue(created);
    const onPublished = vi.fn();

    render(
      <PostComposerPage
        user={user}
        games={[{ id: '3', slug: 'apex', name: 'Apex Legends', summary: '', owned: false }]}
        initialGameId="3"
        onRequireLogin={vi.fn()}
        onCancel={vi.fn()}
        onPublished={onPublished}
      />
    );

    fireEvent.change(screen.getByLabelText('帖子标题'), { target: { value: created.title } });
    fireEvent.click(screen.getByRole('button', { name: '添加话题' }));
    fireEvent.click(await screen.findByRole('button', { name: '#攻略心得' }));
    const customInput = screen.getByRole('textbox', { name: '自定义话题' });
    fireEvent.change(customInput, { target: { value: '#新手开荒' } });
    fireEvent.click(screen.getByRole('button', { name: '添加' }));
    fireEvent.change(screen.getByLabelText(/正文内容/), { target: { value: created.content } });
    fireEvent.click(screen.getByRole('button', { name: '发布帖子' }));

    await waitFor(() =>
      expect(api.createCommunityPost).toHaveBeenCalledWith({
        channelKeys: ['game:3'],
        title: created.title,
        content: created.content,
        topics: ['攻略心得', '新手开荒']
      })
    );
    expect(onPublished).toHaveBeenCalledWith(created);
  });

  it('prompts guest users to log in before publishing', () => {
    const onRequireLogin = vi.fn();
    render(
      <PostComposerPage
        user={null}
        games={[]}
        onRequireLogin={onRequireLogin}
        onCancel={vi.fn()}
        onPublished={vi.fn()}
      />
    );

    fireEvent.click(screen.getByRole('button', { name: '登录后发布' }));
    expect(onRequireLogin).toHaveBeenCalledOnce();
  });

  it('previews Markdown and persists draft to localStorage', () => {
    window.localStorage.clear();
    const { unmount } = render(
      <PostComposerPage
        user={{ id: '7', username: 'player', displayName: 'Player', role: 'user' }}
        games={[]}
        onRequireLogin={vi.fn()}
        onCancel={vi.fn()}
        onPublished={vi.fn()}
      />
    );

    fireEvent.change(screen.getByLabelText(/帖子标题/), { target: { value: '草稿标题' } });
    fireEvent.change(screen.getByLabelText(/正文内容/), { target: { value: '## 阶段一\n**关键技巧**' } });

    fireEvent.click(screen.getByRole('tab', { name: '预览效果' }));
    const preview = screen.getByTestId('composer-markdown-preview');
    expect(preview).toHaveTextContent('阶段一');
    expect(preview).toHaveTextContent('关键技巧');

    unmount();

    render(
      <PostComposerPage
        user={{ id: '7', username: 'player', displayName: 'Player', role: 'user' }}
        games={[]}
        onRequireLogin={vi.fn()}
        onCancel={vi.fn()}
        onPublished={vi.fn()}
      />
    );
    expect((screen.getByLabelText(/帖子标题/) as HTMLInputElement).value).toBe('草稿标题');
    window.localStorage.clear();
  });
});

it('keeps body hashtags as text and edits only explicit topics, even during IME input', async () => {
  localStorage.clear();
  api.createCommunityPost.mockRejectedValueOnce(new Error('网络异常'));
  render(
    <PostComposerPage user={user} games={[]} onRequireLogin={vi.fn()} onCancel={vi.fn()} onPublished={vi.fn()} />
  );
  fireEvent.change(screen.getByLabelText('帖子标题'), { target: { value: 'test' } });
  fireEvent.change(screen.getByLabelText('正文内容'), { target: { value: 'test #test' } });
  fireEvent.click(screen.getByRole('button', { name: '添加话题' }));
  const input = screen.getByPlaceholderText('输入话题名');
  fireEvent.change(input, { target: { value: '排位' } });
  fireEvent.keyDown(input, { key: 'Enter', isComposing: true });
  expect(screen.queryByText('#排位')).toBeNull();
  fireEvent.keyDown(input, { key: 'Enter' });
  fireEvent.click(screen.getByLabelText('编辑话题排位'));
  fireEvent.change(input, { target: { value: '排位心得' } });
  fireEvent.click(screen.getByText('确认修改'));
  fireEvent.click(screen.getByText('发布帖子'));
  expect(await screen.findByRole('alert')).toHaveTextContent('网络异常');
  expect(api.createCommunityPost).toHaveBeenCalledWith({
    channelKeys: [],
    title: 'test',
    content: 'test #test',
    topics: ['排位心得']
  });
  expect(screen.getByLabelText('正文内容')).toHaveValue('test #test');
  expect(localStorage.getItem('xlh_post_draft_v3:7')).toContain('排位心得');
  fireEvent.click(screen.getByLabelText('移除话题排位心得'));
  expect(screen.getByLabelText('正文内容')).toHaveValue('test #test');
});

it('migrates the legacy game without applying a new entry game or sharing across accounts', () => {
  localStorage.clear();
  localStorage.setItem(
    'xlh_post_draft_v1',
    JSON.stringify({ gameId: '29', title: '旧草稿', content: '游戏心得' })
  );
  const props = {
    games: [],
    initialGameId: '1',
    onRequireLogin: vi.fn(),
    onCancel: vi.fn(),
    onPublished: vi.fn()
  };
  const { rerender } = render(<PostComposerPage user={user} {...props} />);
  expect(screen.getByLabelText('移除分区游戏 29')).toBeInTheDocument();
  expect(screen.getByLabelText('帖子标题')).toHaveValue('旧草稿');
  rerender(<PostComposerPage user={{ ...user, id: '8' }} {...props} />);
  expect(screen.getByLabelText('帖子标题')).toHaveValue('');
  expect(screen.queryByLabelText('移除分区游戏 29')).toBeNull();
  localStorage.clear();
});

it.each(['channel_unavailable', 'game_not_found', 'not_found'])('recovers from a %s without losing input', async (code) => {
  localStorage.clear();
  api.createCommunityPost.mockRejectedValueOnce(Object.assign(new Error('server message'), { status: 404, code }));
  render(<PostComposerPage user={user} games={[{ id: '3', slug: 'apex', name: 'Apex', summary: '', owned: false }]}
    initialGameId="3" onRequireLogin={vi.fn()} onCancel={vi.fn()} onPublished={vi.fn()} />);
  fireEvent.change(screen.getByLabelText('帖子标题'), { target: { value: '游戏' } });
  fireEvent.change(screen.getByLabelText('正文内容'), { target: { value: '正文 #test' } });
  fireEvent.click(screen.getByText('发布帖子'));
  expect(await screen.findByRole('alert')).toHaveTextContent(
    code === 'not_found' ? 'server message' : '所选分区已不可用，请移除或更换后重试'
  );
  expect(screen.getByLabelText('正文内容')).toHaveValue('正文 #test');
  fireEvent.click(screen.getByLabelText('移除分区Apex'));
  expect(screen.queryByRole('alert')).toBeNull();
});
