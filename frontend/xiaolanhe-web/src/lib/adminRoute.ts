export const adminTools = [
  {
    key: 'channels',
    title: '分区管理',
    description: '维护官方分区的名称、图标和启用状态',
  },
  {
    key: 'topics',
    title: '推荐话题',
    description: '配置发帖时展示的官方推荐话题',
  },
  {
    key: 'flash-sales',
    title: '秒杀管理',
    description: '管理限时秒杀活动场次、库存与上下架',
  },
  {
    key: 'knowledge',
    title: '知识文档',
    description: '维护游戏攻略、资料条目与检索文档',
  },
  {
    key: 'graph',
    title: '知识图谱',
    description: '搜索实体，探索游戏之间的关联',
  },
  {
    key: 'observability',
    title: '系统观测',
    description: '查看服务技术指标、依赖健康、脱敏日志与链路追踪',
  },
] as const;

type AdminToolKey = (typeof adminTools)[number]['key'];

export type AdminPage = AdminToolKey | 'home' | 'unknown';

export type AdminRoute = {
  page: AdminPage;
  game: string;
};

function isAdminToolKey(value: string): value is AdminToolKey {
  return adminTools.some((tool) => tool.key === value);
}

export function readAdminRoute(url: URL): AdminRoute | null {
  const rawPath = url.pathname;
  const normalizedPath = rawPath.length > 1 && rawPath.endsWith('/') ? rawPath.slice(0, -1) : rawPath;

  if (normalizedPath === '/admin') {
    return { page: 'home', game: '' };
  }

  if (!normalizedPath.startsWith('/admin/')) {
    return null;
  }

  const subPath = normalizedPath.slice('/admin/'.length);
  if (!isAdminToolKey(subPath)) {
    return { page: 'unknown', game: '' };
  }

  const game = subPath === 'graph' ? (url.searchParams.get('game') ?? '').trim() : '';

  return { page: subPath, game };
}

export function adminPath(page: AdminPage, game?: string): string {
  if (page === 'home' || page === 'unknown') {
    return '/admin';
  }

  if (page === 'graph') {
    const slug = game?.trim() ?? '';
    return slug ? `/admin/graph?game=${encodeURIComponent(slug)}` : '/admin/graph';
  }

  return `/admin/${page}`;
}
