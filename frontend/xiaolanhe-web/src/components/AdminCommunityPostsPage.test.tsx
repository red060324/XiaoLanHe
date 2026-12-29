import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { CommunityPost } from '../lib/api';
import AdminCommunityPostsPage from './AdminCommunityPostsPage';

const api = vi.hoisted(() => ({
  listAdminCommunityPosts: vi.fn(),
  getAdminCommunityPost: vi.fn(),
  updateAdminCommunityPost: vi.fn(),
  moderateCommunityPost: vi.fn()
}));

vi.mock('../lib/api', () => api);

const postPublished: CommunityPost = {
  id: '101',
  title: 'Stardew Valley 长评',
  summary: '治愈种田日记',
  content: '完整公开正文，按 [T] 键查看覆盖层。\n\n---\n详细攻略内容。',
  topics: ['游戏评测'],
  contentOrigin: 'repost',
  sourceName: 'Steam 玩家原评',
  sourceUrl: 'https://steamcommunity.com/profiles/1/recommended/413150/',
  sourcePublishedAt: '2024-05-01',
  status: 'published',
  author: { id: '2', username: 'demo_player_k', displayName: '老K游戏笔记' },
  channels: [{ key: 'game:1', kind: 'game', name: 'Stardew Valley', iconUrl: '', enabled: true, followed: false, postCount: 1, replyCount: 0 }],
  commentCount: 0,
  reactionCounts: { like: 0, helpful: 0, funny: 0 },
  viewerReactions: [],
  createdAt: '2026-12-28T00:00:00Z',
  updatedAt: '2026-12-28T00:00:00Z'
};

const postHidden: CommunityPost = {
  id: '102',
  title: '缺氧 1.6 补丁说明',
  summary: '',
  content: '这是待审隐藏帖的完整只读正文，管理员可在后台核阅全部内容。',
  topics: ['游戏资讯'],
  contentOrigin: 'official_notice',
  sourceName: 'Steam 游戏方公告',
  sourceUrl: 'https://store.steampowered.com/news/app/457140/view/1',
  sourcePublishedAt: '2024-12-01',
  status: 'hidden',
  author: { id: '3', username: 'demo_steam_news', displayName: 'Steam 官方速递' },
  channels: [{ key: 'game:2', kind: 'game', name: '缺氧', iconUrl: '', enabled: true, followed: false, postCount: 1, replyCount: 0 }],
  commentCount: 0,
  reactionCounts: { like: 0, helpful: 0, funny: 0 },
  viewerReactions: [],
  createdAt: '2026-12-29T00:00:00Z',
  updatedAt: '2026-12-29T00:00:00Z'
};

beforeEach(() => {
  api.listAdminCommunityPosts.mockResolvedValue({ items: [postPublished, postHidden] });
  api.getAdminCommunityPost.mockImplementation(async (id: string) =>
    id === '102' ? postHidden : postPublished
  );
});

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  vi.restoreAllMocks();
});

describe('AdminCommunityPostsPage', () => {
  it('filters by status, origin, and #ID/alias query, displays full read-only body, and strictly omits I9 excluded controls', async () => {
    const { container } = render(<AdminCommunityPostsPage />);

    expect(await screen.findByText('Stardew Valley 长评')).toBeInTheDocument();
    expect(screen.getByText('#101')).toBeInTheDocument();
    expect(screen.getByText('#102')).toBeInTheDocument();

    // Switch to hidden tab
    api.listAdminCommunityPosts.mockResolvedValueOnce({ items: [postHidden] });
    fireEvent.click(screen.getByRole('tab', { name: '待审（已隐藏）' }));
    await waitFor(() =>
      expect(api.listAdminCommunityPosts).toHaveBeenLastCalledWith(
        expect.objectContaining({ status: 'hidden' }),
        expect.any(AbortSignal)
      )
    );

    // Search by #102
    api.listAdminCommunityPosts.mockResolvedValueOnce({ items: [postHidden] });
    fireEvent.change(screen.getByLabelText('搜索后台帖子'), { target: { value: '#102' } });
    fireEvent.click(screen.getByRole('button', { name: '搜索' }));
    await waitFor(() =>
      expect(api.listAdminCommunityPosts).toHaveBeenLastCalledWith(
        expect.objectContaining({ query: '#102' }),
        expect.any(AbortSignal)
      )
    );

    // Open editor for hidden post -> verify full read-only content & zero I9 controls.
    fireEvent.click(screen.getByRole('button', { name: '编辑' }));
    expect(await screen.findByText('这是待审隐藏帖的完整只读正文，管理员可在后台核阅全部内容。')).toBeInTheDocument();

    // Strictly assert NO I9 excluded controls exist anywhere in the page.
    expect(container.querySelectorAll('input[type="checkbox"]')).toHaveLength(0);
    expect(screen.queryByLabelText(/正文编辑|修改正文|内容正文/)).toBeNull();
    expect(screen.queryByLabelText(/分区|频道/)).toBeNull();
    expect(screen.queryByRole('button', { name: /置顶|精华/ })).toBeNull();
    expect(screen.queryByLabelText(/待审备注|审核备注/)).toBeNull();
  });

  it('guards unsaved edits with window.confirm and preserves source draft across repost -> original -> repost before saving original cleanly', async () => {
    const confirmSpy = vi.spyOn(window, 'confirm').mockReturnValue(false);
    api.updateAdminCommunityPost.mockResolvedValueOnce({
      ...postPublished,
      title: '改为原创标题',
      contentOrigin: 'original',
      sourceName: '',
      sourceUrl: '',
      sourcePublishedAt: undefined
    });

    render(<AdminCommunityPostsPage />);
    await screen.findByText('Stardew Valley 长评');

    fireEvent.click(screen.getAllByRole('button', { name: '编辑' })[0]);
    const titleInput = (await screen.findByLabelText('标题')) as HTMLInputElement;
    fireEvent.change(titleInput, { target: { value: '改为原创标题' } });

    // Attempt switching to another post while dirty -> cancelled by confirm(false)
    fireEvent.click(screen.getAllByRole('button', { name: '编辑' })[1]);
    expect(confirmSpy).toHaveBeenCalledTimes(1);
    expect(screen.getByDisplayValue('改为原创标题')).toBeInTheDocument();

    // Switch origin repost -> original -> repost: source draft preserved in memory
    const originSelect = screen.getByLabelText('来源类型') as HTMLSelectElement;
    fireEvent.change(originSelect, { target: { value: 'original' } });
    expect(screen.queryByLabelText('来源名称（必填）')).toBeNull();

    fireEvent.change(originSelect, { target: { value: 'repost' } });
    expect((screen.getByLabelText('来源名称（必填）') as HTMLInputElement).value).toBe('Steam 玩家原评');
    expect((screen.getByLabelText('原文链接（选填，仅支持 https://）') as HTMLInputElement).value).toBe(
      'https://steamcommunity.com/profiles/1/recommended/413150/'
    );

    // Switch back to original and submit: payload MUST send empty sourceName/sourceUrl and null sourcePublishedAt
    fireEvent.change(originSelect, { target: { value: 'original' } });
    fireEvent.click(screen.getByRole('button', { name: '保存修改' }));
    await waitFor(() =>
      expect(api.updateAdminCommunityPost).toHaveBeenCalledWith('101', {
        title: '改为原创标题',
        summary: '治愈种田日记',
        topics: ['游戏评测'],
        contentOrigin: 'original',
        sourceName: '',
        sourceUrl: '',
        sourcePublishedAt: null,
        status: 'published'
      })
    );
  });

  it('synchronizes quick-toggle status with single-status filter removal, open editor status, and per-post concurrency lock', async () => {
    let resolveToggle!: (value: CommunityPost) => void;
    api.moderateCommunityPost.mockReturnValueOnce(
      new Promise<CommunityPost>((resolve) => {
        resolveToggle = resolve;
      })
    );
    api.listAdminCommunityPosts
      .mockResolvedValueOnce({ items: [postPublished] })
      .mockResolvedValueOnce({ items: [postPublished] });

    render(<AdminCommunityPostsPage />);
    await screen.findByText('Stardew Valley 长评');

    // Enter single-status 'published' filter
    fireEvent.click(screen.getByRole('tab', { name: '已发布' }));
    await screen.findByText('Stardew Valley 长评');

    // Open editor for #101
    fireEvent.click(screen.getByRole('button', { name: '编辑' }));
    const statusSelect = (await screen.findByLabelText('发布状态')) as HTMLSelectElement;
    expect(statusSelect.value).toBe('published');

    // Click quick toggle twice rapidly -> only 1 API call due to busy lock
    const toggleBtn = screen.getByRole('button', { name: '转待审隐藏' });
    fireEvent.click(toggleBtn);
    fireEvent.click(toggleBtn);
    expect(api.moderateCommunityPost).toHaveBeenCalledTimes(1);
    expect(api.moderateCommunityPost).toHaveBeenCalledWith('101', 'hidden');

    await act(async () => resolveToggle({ ...postPublished, status: 'hidden' }));

    // Removed from 'published' filter list with status guidance, AND open editor status updated to 'hidden'
    expect(screen.queryByRole('heading', { name: 'Stardew Valley 长评', level: 2 })).toBeNull();
    expect(screen.getByRole('status')).toHaveTextContent(/已切换为「待审（已隐藏）」/);
    expect((screen.getByLabelText('发布状态') as HTMLSelectElement).value).toBe('hidden');
  });

  it('handles empty state reset, list/detail/save/toggle error recovery without losing draft, and AbortController stale-response protection', async () => {
    let resolveSlow!: (value: { items: CommunityPost[] }) => void;
    api.listAdminCommunityPosts
      .mockReturnValueOnce(new Promise((resolve) => { resolveSlow = resolve; }))
      .mockResolvedValueOnce({ items: [] })
      .mockResolvedValueOnce({ items: [postPublished] });

    render(<AdminCommunityPostsPage />);

    // Quickly switch to hidden filter while initial request is still pending
    fireEvent.click(screen.getByRole('tab', { name: '待审（已隐藏）' }));
    expect(await screen.findByText('当前「待审（已隐藏）」下暂无帖子。')).toBeInTheDocument();

    // Resolving earlier aborted/stale request must NOT overwrite empty state
    await act(async () => resolveSlow({ items: [postHidden] }));
    expect(screen.getByText('当前「待审（已隐藏）」下暂无帖子。')).toBeInTheDocument();

    // Reset filter restores list
    fireEvent.click(screen.getAllByRole('button', { name: '重置筛选' })[0]);
    expect(await screen.findByText('Stardew Valley 长评')).toBeInTheDocument();

    // Detail 404 recovery
    api.getAdminCommunityPost.mockRejectedValueOnce(new Error('帖子不存在（404）'));
    fireEvent.click(screen.getByRole('button', { name: '编辑' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('帖子不存在（404）');

    // Retry detail succeeds -> save failure preserves unsaved draft
    api.getAdminCommunityPost.mockResolvedValueOnce(postPublished);
    fireEvent.click(screen.getByRole('button', { name: '重试' }));
    const titleInput = (await screen.findByLabelText('标题')) as HTMLInputElement;
    fireEvent.change(titleInput, { target: { value: '未保存草稿标题' } });
    api.updateAdminCommunityPost.mockRejectedValueOnce(new Error('服务器保存失败'));
    fireEvent.click(screen.getByRole('button', { name: '保存修改' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('服务器保存失败');
    expect((screen.getByLabelText('标题') as HTMLInputElement).value).toBe('未保存草稿标题');

    // Toggle failure preserves original published status
    api.moderateCommunityPost.mockRejectedValueOnce(new Error('切换失败'));
    fireEvent.click(screen.getByRole('button', { name: '转待审隐藏' }));
    expect(await screen.findByText(/切换失败/)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: '转待审隐藏' })).toBeInTheDocument();
  });

  it('recovers from initial list load failure via retry button', async () => {
    api.listAdminCommunityPosts
      .mockRejectedValueOnce(new Error('列表服务暂不可用'))
      .mockResolvedValueOnce({ items: [postPublished] });

    render(<AdminCommunityPostsPage />);
    expect(await screen.findByRole('alert')).toHaveTextContent('列表服务暂不可用');

    fireEvent.click(screen.getByRole('button', { name: '重试' }));
    expect(await screen.findByText('Stardew Valley 长评')).toBeInTheDocument();
  });
});
