import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import PostComposerPage from './PostComposerPage';

const api = vi.hoisted(() => ({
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
    fireEvent.click(screen.getByRole('button', { name: '#攻略心得' }));
    const customInput = screen.getByRole('textbox', { name: '自定义话题' });
    fireEvent.change(customInput, { target: { value: '#新手开荒' } });
    fireEvent.click(screen.getByRole('button', { name: '添加话题' }));
    fireEvent.change(screen.getByLabelText(/正文内容/), { target: { value: created.content } });
    fireEvent.click(screen.getByRole('button', { name: '发布帖子' }));

    await waitFor(() =>
      expect(api.createCommunityPost).toHaveBeenCalledWith({
        gameId: '3',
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
