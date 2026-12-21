import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import AdminGate from './AdminGate';
import AdminOpsPanel from './AdminOpsPanel';
import AdminWorkspace from './AdminWorkspace';
import type { AdminOpsOverview, AdminOpsWindow } from '../lib/api';

function makeOverview(
  window: AdminOpsWindow,
  overrides: Partial<AdminOpsOverview> = {},
): AdminOpsOverview {
  const count = window === 'today' ? 1 : window === '7d' ? 7 : 30;
  const days = Array.from({ length: count }, (_, idx) => {
    const dayNum = String(idx + 1).padStart(2, '0');
    return {
      date: `2026-12-${dayNum}`,
      newUsers: idx,
      postsCreated: idx + 1,
      uniquePostAuthors: 1,
      commentsCreated: idx + 2,
      assistant: {
        totalAnswers: 5,
        trackedAnswers: 5,
        untrackedAnswers: 0,
        degradedAnswers: 1,
        degradedRate: 0.2,
        coverage: 'complete' as const,
      },
    };
  });

  return {
    window,
    timezone: 'Asia/Shanghai',
    rangeStart: days[0].date,
    rangeEnd: days[days.length - 1].date,
    generatedAt: '2026-12-21T19:30:00+08:00',
    summary: {
      newUsers: window === 'today' ? 3 : window === '7d' ? 12 : 48,
      postsCreated: window === 'today' ? 4 : window === '7d' ? 18 : 65,
      uniquePostAuthors: window === 'today' ? 2 : window === '7d' ? 7 : 21,
      commentsCreated: window === 'today' ? 6 : window === '7d' ? 45 : 180,
      assistant: {
        totalAnswers: 30,
        trackedAnswers: 30,
        untrackedAnswers: 0,
        degradedAnswers: 3,
        degradedRate: 0.1,
        coverage: 'complete',
      },
    },
    stock: {
      publishedPosts: 120,
      publishedComments: 540,
    },
    days,
    ...overrides,
  };
}

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

describe('AdminOpsPanel 运营工作台 (V1, V2, V10, V11, V12)', () => {
  it('V10: 默认加载近 7 天，切换今日/近 7 天/近 30 天展示 5 张 KPI 与最新日期在前的明细表', async () => {
    const fetchMock = vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = String(input);
      if (url.includes('window=today')) return jsonResponse(makeOverview('today'));
      if (url.includes('window=30d')) return jsonResponse(makeOverview('30d'));
      return jsonResponse(makeOverview('7d'));
    });

    render(<AdminOpsPanel />);

    expect(screen.getByRole('button', { name: '近 7 天' })).toHaveAttribute('aria-pressed', 'true');
    await screen.findByText('当前公开总数 120');
    expect(screen.getByText('当前公开总数 540')).toBeInTheDocument();
    expect(screen.getByText(/统计口径：北京时间自然日历史创建口径/)).toBeInTheDocument();
    expect(screen.getByText('10.0%')).toBeInTheDocument();
    expect(fetchMock).toHaveBeenCalledWith(
      '/api/admin/ops/overview?window=7d',
      expect.objectContaining({ credentials: 'include' }),
    );

    // Table renders latest date first (7 rows for 7d).
    const rows7d = screen.getAllByRole('row').slice(1);
    expect(rows7d).toHaveLength(7);
    expect(within(rows7d[0]).getByText('2026-12-07')).toBeInTheDocument();
    expect(within(rows7d[6]).getByText('2026-12-01')).toBeInTheDocument();

    // Switch to today -> 1 row.
    fireEvent.click(screen.getByRole('button', { name: '今日' }));
    await waitFor(() => {
      expect(screen.getAllByRole('row').slice(1)).toHaveLength(1);
    });

    // Switch to 30d -> 30 rows.
    fireEvent.click(screen.getByRole('button', { name: '近 30 天' }));
    await waitFor(() => {
      expect(screen.getAllByRole('row').slice(1)).toHaveLength(30);
    });
    expect(within(screen.getAllByRole('row')[1]).getByText('2026-12-30')).toBeInTheDocument();
  });

  it('V11: 严格渲染无样本、未采集(非0%)、部分采集(含分母与未采集单日)与完整四态', async () => {
    const scenarios: { name: string; overview: AdminOpsOverview; assertFn: () => void }[] = [
      {
        name: 'no_samples',
        overview: makeOverview('7d', {
          summary: {
            newUsers: 0,
            postsCreated: 0,
            uniquePostAuthors: 0,
            commentsCreated: 0,
            assistant: {
              totalAnswers: 0,
              trackedAnswers: 0,
              untrackedAnswers: 0,
              degradedAnswers: 0,
              degradedRate: null,
              coverage: 'no_samples',
            },
          },
          days: [
            {
              date: '2026-12-21',
              newUsers: 0,
              postsCreated: 0,
              uniquePostAuthors: 0,
              commentsCreated: 0,
              assistant: {
                totalAnswers: 0,
                trackedAnswers: 0,
                untrackedAnswers: 0,
                degradedAnswers: 0,
                degradedRate: null,
                coverage: 'no_samples',
              },
            },
          ],
        }),
        assertFn: () => {
          expect(screen.getAllByText('无样本').length).toBeGreaterThanOrEqual(2);
          expect(screen.queryByText('0.0%')).toBeNull();
        },
      },
      {
        name: 'uncollected',
        overview: makeOverview('7d', {
          summary: {
            newUsers: 1,
            postsCreated: 1,
            uniquePostAuthors: 1,
            commentsCreated: 1,
            assistant: {
              totalAnswers: 8,
              trackedAnswers: 0,
              untrackedAnswers: 8,
              degradedAnswers: 0,
              degradedRate: null,
              coverage: 'uncollected',
            },
          },
          days: [
            {
              date: '2026-12-21',
              newUsers: 1,
              postsCreated: 1,
              uniquePostAuthors: 1,
              commentsCreated: 1,
              assistant: {
                totalAnswers: 8,
                trackedAnswers: 0,
                untrackedAnswers: 8,
                degradedAnswers: 0,
                degradedRate: null,
                coverage: 'uncollected',
              },
            },
          ],
        }),
        assertFn: () => {
          expect(screen.getAllByText('未采集').length).toBeGreaterThanOrEqual(2);
          expect(screen.getByText('已完成 8 次（历史未采集降级字段）')).toBeInTheDocument();
          expect(screen.queryByText('0.0%')).toBeNull();
        },
      },
      {
        name: 'partial',
        overview: makeOverview('7d', {
          summary: {
            newUsers: 5,
            postsCreated: 6,
            uniquePostAuthors: 3,
            commentsCreated: 9,
            assistant: {
              totalAnswers: 30,
              trackedAnswers: 20,
              untrackedAnswers: 10,
              degradedAnswers: 2,
              degradedRate: 0.1,
              coverage: 'partial',
            },
          },
          days: [
            {
              date: '2026-12-19',
              newUsers: 1,
              postsCreated: 2,
              uniquePostAuthors: 1,
              commentsCreated: 3,
              assistant: {
                totalAnswers: 10,
                trackedAnswers: 0,
                untrackedAnswers: 10,
                degradedAnswers: 0,
                degradedRate: null,
                coverage: 'uncollected',
              },
            },
            {
              date: '2026-12-20',
              newUsers: 4,
              postsCreated: 4,
              uniquePostAuthors: 2,
              commentsCreated: 6,
              assistant: {
                totalAnswers: 20,
                trackedAnswers: 20,
                untrackedAnswers: 0,
                degradedAnswers: 2,
                degradedRate: 0.1,
                coverage: 'complete',
              },
            },
          ],
        }),
        assertFn: () => {
          expect(screen.getByText('已采集 20 条中降级 2 条，另 10 条未采集')).toBeInTheDocument();
          expect(screen.getByText('未采集')).toBeInTheDocument();
        },
      },
    ];

    for (const sc of scenarios) {
      vi.spyOn(globalThis, 'fetch').mockResolvedValueOnce(jsonResponse(sc.overview));
      render(<AdminOpsPanel />);
      await waitFor(() => {
        sc.assertFn();
      });
      cleanup();
      vi.restoreAllMocks();
    }
  });

  it('V1 & V2: 看板 504/503 局部报错重试不阻塞下方 5 个工具卡片，且切窗失败不残留旧窗数字', async () => {
    let callCount = 0;
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      callCount++;
      const url = String(input);
      if (callCount === 1) {
        return jsonResponse({ error: { code: 'deadline_exceeded', message: '查询超时' } }, 504);
      }
      if (url.includes('window=30d')) {
        return jsonResponse({ error: { code: 'dependency_unavailable', message: '服务暂不可用' } }, 503);
      }
      return jsonResponse(makeOverview('7d'));
    });

    const onNavigate = vi.fn();
    render(
      <AdminWorkspace
        page="home"
        name="管理员"
        homeOverview={<AdminOpsPanel />}
        onNavigate={onNavigate}
        onExit={vi.fn()}
        onSignOut={vi.fn()}
      >
        <div />
      </AdminWorkspace>,
    );

    // Initial 504 error shown inline; tool card below remains clickable!
    await screen.findByRole('alert');
    expect(screen.getByText(/查询超时/)).toBeInTheDocument();
    fireEvent.click(within(screen.getByRole('main')).getByRole('button', { name: '分区管理' }));
    expect(onNavigate).toHaveBeenCalledWith('channels');

    // Retry recovers 7d overview.
    fireEvent.click(screen.getByRole('button', { name: '重试' }));
    await screen.findByText('当前公开总数 120');

    // Switch to 30d which fails with 503 -> stale 7d data MUST NOT remain visible!
    fireEvent.click(screen.getByRole('button', { name: '近 30 天' }));
    await screen.findByRole('alert');
    expect(screen.queryByText('当前公开总数 120')).toBeNull();
  });

  it('V1: 进入非首页管理子页不挂载看板、零 /api/admin/ops/overview 请求', () => {
    const fetchMock = vi.spyOn(globalThis, 'fetch');
    render(
      <AdminWorkspace
        page="graph"
        name="管理员"
        onNavigate={vi.fn()}
        onExit={vi.fn()}
        onSignOut={vi.fn()}
      >
        <div>图谱子页</div>
      </AdminWorkspace>,
    );
    expect(screen.getByText('图谱子页')).toBeInTheDocument();
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it('V12: 快速切窗丢弃迟到旧响应，主动 AbortError 静默不报错，401/403 经 AdminGate 隔离复核', async () => {
    let resolveSlow7d!: (resp: Response) => void;
    const slow7d = new Promise<Response>((resolve) => {
      resolveSlow7d = resolve;
    });

    vi.spyOn(globalThis, 'fetch').mockImplementation((input) => {
      const url = String(input);
      if (url.includes('window=7d')) return slow7d;
      if (url.includes('window=today')) return Promise.resolve(jsonResponse(makeOverview('today')));
      return Promise.resolve(jsonResponse(makeOverview('30d')));
    });

    render(<AdminOpsPanel />);
    // Immediately switch to today while 7d is still in flight.
    fireEvent.click(screen.getByRole('button', { name: '今日' }));
    await waitFor(() => {
      expect(screen.getAllByRole('row').slice(1)).toHaveLength(1);
    });

    // Now resolve the stale 7d response -> MUST be discarded!
    resolveSlow7d(jsonResponse(makeOverview('7d')));
    await new Promise((r) => setTimeout(r, 20));
    expect(screen.getAllByRole('row').slice(1)).toHaveLength(1);
    expect(screen.queryByRole('alert')).toBeNull();

    cleanup();
    vi.restoreAllMocks();

    // 403 denial triggers AdminGate isolation + getMe recheck -> demoted user blocked.
    let meCalls = 0;
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = String(input);
      if (url === '/api/me') {
        meCalls++;
        if (meCalls === 1) {
          return jsonResponse({ user: { id: '1', username: 'red', displayName: 'Red', role: 'admin' } });
        }
        return jsonResponse({ user: { id: '1', username: 'red', displayName: 'Red', role: 'user' } });
      }
      if (url.startsWith('/api/admin/ops/overview')) {
        return jsonResponse({ error: { code: 'forbidden', message: 'permission denied' } }, 403);
      }
      return jsonResponse({}, 404);
    });

    render(
      <AdminGate onIdentity={vi.fn()} onExit={vi.fn()} onLogin={vi.fn()}>
        {(identity) => (
          <AdminWorkspace
            page="home"
            name={identity.displayName}
            homeOverview={<AdminOpsPanel />}
            onNavigate={vi.fn()}
            onExit={vi.fn()}
            onSignOut={vi.fn()}
          >
            <div />
          </AdminWorkspace>
        )}
      </AdminGate>,
    );

    await screen.findByText('管理员权限已变更，无权限访问管理后台');
    expect(screen.queryByText('运营概览')).toBeNull();
  });
});
