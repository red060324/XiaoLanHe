import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import AdminCommunityPostsPage from './AdminCommunityPostsPage';
import AdminGate from './AdminGate';

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' }
  });
}

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

describe('AdminGate + AdminCommunityPostsPage denial and demotion cleanup', () => {
  it('immediately blocks and clears loaded hidden posts when session expires (401) or role is demoted (403)', async () => {
    let stage: 'admin' | 'expired' | 'demoted' = 'admin';
    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = typeof input === 'string' ? input : input instanceof URL ? input.toString() : input.url;
      if (url === '/api/me') {
        if (stage === 'admin') {
          return jsonResponse({ user: { id: '1', username: 'root', displayName: '管理员', role: 'admin' } });
        }
        if (stage === 'demoted') {
          return jsonResponse({ user: { id: '1', username: 'root', displayName: '管理员', role: 'user' } });
        }
        return jsonResponse({ error: { code: 'unauthenticated', message: '请先登录' } }, 401);
      }
      if (url.startsWith('/api/admin/community/posts')) {
        if (stage === 'admin') {
          return jsonResponse({
            items: [
              {
                id: '205',
                title: '仅管理员可见的待审隐藏帖',
                content: '机密待审正文内容',
                status: 'hidden',
                contentOrigin: 'repost',
                sourceName: 'Steam 玩家原评',
                author: { id: '2', username: 'demo', displayName: '整理账号' },
                commentCount: 0,
                reactionCounts: { like: 0, helpful: 0, funny: 0 },
                viewerReactions: [],
                createdAt: '2026-12-29T00:00:00Z',
                updatedAt: '2026-12-29T00:00:00Z'
              }
            ]
          });
        }
        if (stage === 'demoted') {
          return jsonResponse({ error: { code: 'forbidden', message: '无权限' } }, 403);
        }
        return jsonResponse({ error: { code: 'unauthenticated', message: '会话失效' } }, 401);
      }
      return jsonResponse({}, 404);
    });

    // 1. Session expires (401) -> unmounts page, clears hidden post from DOM, shows expired login prompt.
    const { unmount } = render(
      <AdminGate onIdentity={vi.fn()} onExit={vi.fn()} onLogin={vi.fn()}>
        {() => <AdminCommunityPostsPage />}
      </AdminGate>
    );
    expect(await screen.findByText('仅管理员可见的待审隐藏帖')).toBeInTheDocument();

    stage = 'expired';
    fireEvent.click(screen.getByRole('button', { name: '刷新' }));
    expect(await screen.findByText('会话已失效，请重新登录')).toBeInTheDocument();
    expect(screen.queryByText('仅管理员可见的待审隐藏帖')).toBeNull();
    unmount();

    // 2. Role demoted to regular user (403) -> unmounts page, clears hidden post, shows forbidden prompt.
    stage = 'admin';
    render(
      <AdminGate onIdentity={vi.fn()} onExit={vi.fn()} onLogin={vi.fn()}>
        {() => <AdminCommunityPostsPage />}
      </AdminGate>
    );
    expect(await screen.findByText('仅管理员可见的待审隐藏帖')).toBeInTheDocument();

    stage = 'demoted';
    fireEvent.click(screen.getByRole('button', { name: '刷新' }));
    expect(await screen.findByText('管理员权限已变更，无权限访问管理后台')).toBeInTheDocument();
    expect(screen.queryByText('仅管理员可见的待审隐藏帖')).toBeNull();
    expect(fetchSpy).toHaveBeenCalled();
  });
});
