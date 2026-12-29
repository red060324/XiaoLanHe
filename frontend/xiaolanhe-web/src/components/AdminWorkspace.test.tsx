import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import * as api from '../lib/api';
import AdminTools from './AdminTools';
import AdminWorkspace from './AdminWorkspace';
import {
  adminPath,
  adminTools,
  readAdminRoute,
  type AdminPage,
  type AdminRoute,
} from '../lib/adminRoute';

const ORIGIN = 'https://xiaolanhe.test';

function parseRoute(pathWithQuery: string): AdminRoute | null {
  return readAdminRoute(new URL(pathWithQuery, ORIGIN));
}

function getInteractiveElementsByText(text: string | RegExp): HTMLElement[] {
  const matches = (value: string): boolean =>
    typeof text === 'string' ? value.includes(text) : text.test(value);

  return Array.from(
    document.querySelectorAll<HTMLElement>('button, a, [role="button"], [role="link"]'),
  ).filter((el) => {
    const dialog = el.closest('dialog');
    if (dialog && !dialog.hasAttribute('open')) {
      return false;
    }
    const label = `${el.textContent ?? ''} ${el.getAttribute('aria-label') ?? ''}`.trim();
    return matches(label);
  });
}

function clickInteractiveByText(text: string | RegExp): void {
  const controls = getInteractiveElementsByText(text);
  expect(controls.length).toBeGreaterThan(0);
  const target = controls[0];
  if (!target) {
    throw new Error(`未找到匹配“${String(text)}”的可交互控件`);
  }
  fireEvent.click(target);
}

interface WorkspaceOverrides {
  page?: AdminPage;
  name?: string;
  children?: React.ReactNode;
  onNavigate?: (page: AdminPage) => void;
  onExit?: () => void;
  onSignOut?: () => void;
}

function renderWorkspace(overrides: WorkspaceOverrides = {}) {
  const onNavigate = overrides.onNavigate ?? vi.fn<(page: AdminPage) => void>();
  const onExit = overrides.onExit ?? vi.fn<() => void>();
  const onSignOut = overrides.onSignOut ?? vi.fn<() => void>();

  render(
    <AdminWorkspace
      page={overrides.page ?? 'home'}
      name={overrides.name ?? '管理员小蓝'}
      onNavigate={onNavigate}
      onExit={onExit}
      onSignOut={onSignOut}
    >
      {overrides.children ?? <section>默认子页面内容</section>}
    </AdminWorkspace>,
  );

  return { onNavigate, onExit, onSignOut };
}

afterEach(() => {
  cleanup();
});

describe('adminRoute 管理后台路由解析与生成', () => {
  it('导出 7 个固定管理工具且包含中文标题与用途说明（不含已下线的秒杀入口）', () => {
    expect(adminTools.map((tool) => tool.key)).toEqual([
      'channels',
      'topics',
      'posts',
      'knowledge',
      'graph',
      'observability',
      'eval',
    ]);
    expect(adminTools.map((tool) => tool.title)).toEqual([
      '分区管理',
      '推荐话题',
      '内容管理',
      '知识文档',
      '知识图谱',
      '系统观测',
      '效果评测',
    ]);
    for (const tool of adminTools) {
      expect(tool.description.trim().length).toBeGreaterThan(0);
    }
  });

  it('精确解析管理后台首页及带尾斜线的路径', () => {
    const expected: AdminRoute = { page: 'home', game: '' };
    expect(parseRoute('/admin')).toEqual(expected);
    expect(parseRoute('/admin/')).toEqual(expected);
  });

  it('精确解析全部 7 个子页面并兼容尾斜线', () => {
    for (const tool of adminTools) {
      const expected: AdminRoute = { page: tool.key, game: '' };
      expect(parseRoute(`/admin/${tool.key}`)).toEqual(expected);
      expect(parseRoute(`/admin/${tool.key}/`)).toEqual(expected);
    }
  });

  it('将其他 /admin/* 路径（含已下线的 /admin/flash-sales）识别为 unknown', () => {
    expect(parseRoute('/admin/flash-sales')).toEqual({ page: 'unknown', game: '' });
    expect(parseRoute('/admin/flash-sales/')).toEqual({ page: 'unknown', game: '' });
    expect(parseRoute('/admin/settings')).toEqual({ page: 'unknown', game: '' });
    expect(parseRoute('/admin/channels/123')).toEqual({ page: 'unknown', game: '' });
    expect(parseRoute('/admin/graph/detail')).toEqual({ page: 'unknown', game: '' });
    expect(parseRoute('/admin/unknown/')).toEqual({ page: 'unknown', game: '' });
  });

  it('对非管理后台路径返回 null', () => {
    expect(parseRoute('/')).toBeNull();
    expect(parseRoute('/games')).toBeNull();
    expect(parseRoute('/administrator')).toBeNull();
    expect(parseRoute('/admin-panel')).toBeNull();
    expect(parseRoute('/community/admin')).toBeNull();
  });

  it('仅在知识图谱读取 game 参数并忽略恶意外链 returnUrl', () => {
    expect(parseRoute('/admin?returnUrl=https://evil.example/phish')).toEqual({
      page: 'home',
      game: '',
    });
    expect(parseRoute('/admin/channels?game=elden-ring&returnUrl=//evil.example/jump')).toEqual({
      page: 'channels',
      game: '',
    });
    expect(
      parseRoute('/admin/graph?game=black-myth-wukong&returnUrl=javascript:alert(1)'),
    ).toEqual({
      page: 'graph',
      game: 'black-myth-wukong',
    });
    expect(parseRoute('/admin/settings?game=elden-ring&returnUrl=https://evil.example')).toEqual({
      page: 'unknown',
      game: '',
    });
  });

  it('支持知识图谱 game slug 往返，并在非图谱路径丢弃 game', () => {
    const slugs = ['elden-ring', 'monster-hunter_wilds', 'zelda/totk', 'baldurs gate 3', '黑神话-悟空'];

    for (const slug of slugs) {
      const generated = adminPath('graph', slug);
      expect(generated.startsWith('/admin/graph')).toBe(true);
      expect(generated).not.toContain('returnUrl');
      expect(parseRoute(generated)).toEqual({ page: 'graph', game: slug });
    }

    expect(adminPath('home')).toBe('/admin');
    expect(adminPath('home', 'elden-ring')).toBe('/admin');
    expect(adminPath('channels', 'elden-ring')).toBe('/admin/channels');
    expect(adminPath('topics')).toBe('/admin/topics');
    expect(adminPath('posts')).toBe('/admin/posts');
    expect(adminPath('posts', 'elden-ring')).toBe('/admin/posts');
    expect(parseRoute('/admin/posts?game=elden-ring')).toEqual({ page: 'posts', game: '' });
    expect(adminPath('knowledge')).toBe('/admin/knowledge');
    expect(adminPath('graph')).toBe('/admin/graph');
    expect(adminPath('observability')).toBe('/admin/observability');
    expect(adminPath('observability', 'elden-ring')).toBe('/admin/observability');
    expect(adminPath('eval')).toBe('/admin/eval');
    expect(adminPath('eval', 'elden-ring')).toBe('/admin/eval');
    expect(parseRoute('/admin/eval?game=elden-ring')).toEqual({ page: 'eval', game: '' });
    expect(parseRoute(adminPath('graph', ''))).toEqual({ page: 'graph', game: '' });
  });
});

describe('AdminWorkspace 管理后台工作区布局与导航交互', () => {
  it('首页展示标题、操作人名称以及 7 个管理入口和用途说明', () => {
    renderWorkspace({ page: 'home', name: '运营小蓝' });

    expect(screen.getAllByText('管理后台').length).toBeGreaterThan(0);
    expect(screen.getByText(/运营小蓝/)).toBeTruthy();

    for (const tool of adminTools) {
      expect(screen.getAllByText(tool.title).length).toBeGreaterThan(0);
      expect(screen.getByText(tool.description)).toBeTruthy();
    }
    expect(screen.queryByText(/秒杀/)).toBeNull();
  });

  it('点击各个管理工具入口会触发对应页面的 onNavigate 回调', () => {
    const { onNavigate } = renderWorkspace({ page: 'home' });

    for (const tool of adminTools) {
      clickInteractiveByText(tool.title);
      expect(onNavigate).toHaveBeenLastCalledWith(tool.key);
    }

    expect(onNavigate).toHaveBeenCalledTimes(adminTools.length);
  });

  it('子页面展示当前页面标题与 children，并支持通过菜单切换到其他页或首页', () => {
    const { onNavigate } = renderWorkspace({
      page: 'graph',
      children: <div>知识图谱工作区内容</div>,
    });

    expect(screen.getAllByText('知识图谱').length).toBeGreaterThan(0);
    expect(screen.getByText('知识图谱工作区内容')).toBeTruthy();

    clickInteractiveByText('分区管理');
    expect(onNavigate).toHaveBeenCalledWith('channels');

    clickInteractiveByText('推荐话题');
    expect(onNavigate).toHaveBeenCalledWith('topics');

    clickInteractiveByText(/首页/);
    expect(onNavigate).toHaveBeenCalledWith('home');
  });

  it('未知路径页面提供返回管理后台操作并回到 home', () => {
    const { onNavigate } = renderWorkspace({
      page: 'unknown',
      children: <div>不应作为正常子页展示</div>,
    });

    clickInteractiveByText(/返回管理后台/);
    expect(onNavigate).toHaveBeenCalledWith('home');
  });

  it('点击返回小蓝盒与退出登录分别触发 onExit 和 onSignOut', () => {
    const { onExit, onSignOut } = renderWorkspace({ page: 'channels' });

    clickInteractiveByText('返回小蓝盒');
    expect(onExit).toHaveBeenCalledTimes(1);

    clickInteractiveByText('退出登录');
    expect(onSignOut).toHaveBeenCalledTimes(1);
  });

  it('通过 AdminTools /admin/graph?game=<slug> 深链直达对应游戏分图，非法 slug 安全降级至全局图谱', async () => {
    const getGameSpy = vi.spyOn(api, 'getGame');
    const listAllSpy = vi.spyOn(api, 'listAllGames').mockResolvedValue([]);
    const fetchGraphSpy = vi.spyOn(api, 'fetchKnowledgeGraph').mockResolvedValue({
      label: '*',
      isTruncated: false,
      nodes: [{ id: 'n1', label: '博德之门3(BG3)', entityType: 'Game', descriptions: [] }],
      edges: [],
    });

    try {
      getGameSpy.mockResolvedValueOnce({
        id: 'bg3',
        slug: 'baldurs-gate-3',
        name: '博德之门3',
        summary: '',
        owned: false,
      });

      const { unmount } = render(
        <AdminTools page="graph" game="baldurs-gate-3" onAskAssistant={vi.fn()} />,
      );

      const gameSelect = (await screen.findByRole('combobox', { name: '游戏分图' })) as HTMLSelectElement;
      expect(gameSelect.value).toBe('baldurs-gate-3');
      await waitFor(() => {
        expect(fetchGraphSpy).toHaveBeenCalledWith(
          '*',
          2,
          150,
          expect.any(AbortSignal),
          { gameCode: 'baldurs-gate-3', includeHistorical: false },
        );
      });
      unmount();

      fetchGraphSpy.mockClear();
      getGameSpy.mockRejectedValueOnce(new Error('not found'));
      render(<AdminTools page="graph" game="zelda/totk" onAskAssistant={vi.fn()} />);

      expect(await screen.findByText('未能定位游戏，已显示全局图谱。')).toBeInTheDocument();
      await waitFor(() => {
        expect(fetchGraphSpy).toHaveBeenCalledWith('*', 2, 150, expect.any(AbortSignal));
      });
    } finally {
      getGameSpy.mockRestore();
      listAllSpy.mockRestore();
      fetchGraphSpy.mockRestore();
    }
  });
});
