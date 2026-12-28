import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import KnowledgeGraphPage, {
  buildGraphologyGraph,
  HISTORICAL_EDGE_COLOR,
  HISTORICAL_EDGE_SELECTED_COLOR,
  resolveEdgeReducerAttrs
} from './KnowledgeGraphPage';
import * as api from '../lib/api';

beforeEach(() => {
  vi.mocked(api.listAllGames).mockResolvedValue([]);
});

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

vi.mock('../lib/api', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../lib/api')>();
  return {
    ...actual,
    listAllGames: vi.fn(),
    fetchKnowledgeGraphLabels: vi.fn(),
    fetchKnowledgeGraph: vi.fn()
  };
});

describe('KnowledgeGraphPage', () => {
  it('renders graph nodes, inspects node descriptions, and triggers assistant', async () => {
    vi.mocked(api.fetchKnowledgeGraphLabels).mockResolvedValue({
      items: ['黑神话：悟空', 'Game Science'],
      totalCount: 2
    });
    vi.mocked(api.fetchKnowledgeGraph).mockResolvedValue({
      label: '黑神话：悟空',
      isTruncated: false,
      nodes: [
        {
          id: 'n1',
          label: '黑神话：悟空',
          entityType: 'content',
          descriptions: ['由 Game Science 开发的国产动作 RPG。']
        },
        {
          id: 'n2',
          label: 'Game Science',
          entityType: 'organization',
          descriptions: ['游戏科学开发团队。']
        }
      ],
      edges: [
        {
          id: 'e1',
          source: 'n2',
          target: 'n1',
          keywords: '开发商',
          description: 'Game Science 开发并发行《黑神话：悟空》。',
          weight: 2
        }
      ]
    });

    const onAskAssistant = vi.fn();
    render(<KnowledgeGraphPage initialLabel="黑神话：悟空" onAskAssistant={onAskAssistant} />);

    await waitFor(() => {
      expect(screen.getByText('由 Game Science 开发的国产动作 RPG。')).toBeInTheDocument();
    });
    expect(screen.getByText('Game Science 开发并发行《黑神话：悟空》。')).toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: '问小蓝盒' }));
    expect(onAskAssistant).toHaveBeenCalledWith(expect.stringContaining('黑神话：悟空'));
  });


  function mockGraph() {
    vi.mocked(api.fetchKnowledgeGraph).mockImplementation(async (label = '*') => ({
      label,
      isTruncated: false,
      nodes: [{ id: 'n1', label: label === '*' ? '艾尔登法环' : label, entityType: 'content', descriptions: [] }],
      edges: []
    }));
  }

  it('defaults to global graph with empty search input and skips suggestions for empty or wildcard', async () => {
    mockGraph();

    render(<KnowledgeGraphPage onAskAssistant={vi.fn()} />);

    await waitFor(() => {
      expect(api.fetchKnowledgeGraph).toHaveBeenCalledWith('*', 2, 150, expect.any(AbortSignal));
    });

    const input = screen.getByRole('combobox', { name: '实体搜索' });
    expect(input).toHaveValue('');
    expect(api.fetchKnowledgeGraphLabels).not.toHaveBeenCalled();

    fireEvent.change(input, { target: { value: '*' } });
    fireEvent.change(input, { target: { value: '   ' } });
    await new Promise((resolve) => setTimeout(resolve, 220));

    expect(api.fetchKnowledgeGraphLabels).not.toHaveBeenCalled();
    expect(screen.queryByRole('listbox')).not.toBeInTheDocument();
  });

  it('loads debounced suggestions in original order, selects via click, and resets via global view button', async () => {
    mockGraph();
    vi.mocked(api.fetchKnowledgeGraphLabels).mockResolvedValue({
      items: ['赛博朋克2077', '黑神话：悟空', '艾尔登法环'],
      totalCount: 3
    });

    render(<KnowledgeGraphPage onAskAssistant={vi.fn()} />);

    await waitFor(() => {
      expect(api.fetchKnowledgeGraph).toHaveBeenCalledWith('*', 2, 150, expect.any(AbortSignal));
    });

    const input = screen.getByRole('combobox', { name: '实体搜索' });
    fireEvent.change(input, { target: { value: '赛博' } });

    await screen.findByRole('listbox');
    expect(vi.mocked(api.fetchKnowledgeGraphLabels).mock.calls[0]?.[0]).toBe('赛博');

    const options = within(screen.getByRole('listbox')).getAllByRole('option');
    expect(options.map((item) => item.textContent)).toEqual([
      '赛博朋克2077',
      '黑神话：悟空',
      '艾尔登法环'
    ]);

    fireEvent.click(options[0]);

    await waitFor(() => {
      expect(api.fetchKnowledgeGraph).toHaveBeenLastCalledWith(
        '赛博朋克2077',
        2,
        150,
        expect.any(AbortSignal)
      );
    });
    expect(input).toHaveValue('赛博朋克2077');
    expect(screen.queryByRole('listbox')).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: '全局视图' }));

    await waitFor(() => {
      expect(api.fetchKnowledgeGraph).toHaveBeenLastCalledWith('*', 2, 150, expect.any(AbortSignal));
    });
    expect(input).toHaveValue('');
  });

  it('supports keyboard navigation, single Enter selection, Escape close, and ignores IME Enter', async () => {
    mockGraph();
    vi.mocked(api.fetchKnowledgeGraphLabels).mockResolvedValue({
      items: ['黑神话：悟空', '黑神话：钟馗'],
      totalCount: 2
    });

    render(<KnowledgeGraphPage onAskAssistant={vi.fn()} />);

    await waitFor(() => {
      expect(api.fetchKnowledgeGraph).toHaveBeenCalledTimes(1);
    });

    const input = screen.getByRole('combobox', { name: '实体搜索' });
    fireEvent.change(input, { target: { value: '黑神话' } });
    await screen.findByRole('listbox');

    fireEvent.keyDown(input, { key: 'Escape' });
    expect(screen.queryByRole('listbox')).not.toBeInTheDocument();
    expect(input).toHaveValue('黑神话');

    fireEvent.keyDown(input, { key: 'ArrowDown' });
    await screen.findByRole('listbox');

    fireEvent.keyDown(input, { key: 'ArrowDown' });
    fireEvent.keyDown(input, { key: 'ArrowDown' });
    fireEvent.keyDown(input, { key: 'ArrowUp' });

    fireEvent.keyDown(input, { key: 'Enter', isComposing: true, keyCode: 229 });
    expect(api.fetchKnowledgeGraph).toHaveBeenCalledTimes(1);
    expect(screen.getByRole('listbox')).toBeInTheDocument();

    fireEvent.keyDown(input, { key: 'Enter' });

    await waitFor(() => {
      expect(api.fetchKnowledgeGraph).toHaveBeenLastCalledWith(
        '黑神话：悟空',
        2,
        150,
        expect.any(AbortSignal)
      );
    });
    expect(api.fetchKnowledgeGraph).toHaveBeenCalledTimes(2);
    expect(screen.queryByRole('listbox')).not.toBeInTheDocument();
    expect(input).toHaveValue('黑神话：悟空');
  });

  it('discards stale or closed suggestion responses and allows form submit when suggestions fail', async () => {
    type LabelsResult = Awaited<ReturnType<typeof api.fetchKnowledgeGraphLabels>>;
    const createDeferred = <T,>() => {
      let resolve!: (value: T) => void;
      const promise = new Promise<T>((res) => {
        resolve = res;
      });
      return { promise, resolve };
    };

    const slowReq = createDeferred<LabelsResult>();
    const fastReq = createDeferred<LabelsResult>();
    const closedReq = createDeferred<LabelsResult>();

    mockGraph();
    vi.mocked(api.fetchKnowledgeGraphLabels)
      .mockReturnValueOnce(slowReq.promise)
      .mockReturnValueOnce(fastReq.promise)
      .mockReturnValueOnce(closedReq.promise)
      .mockRejectedValueOnce(new Error('network error'));

    render(<KnowledgeGraphPage onAskAssistant={vi.fn()} />);

    await waitFor(() => {
      expect(api.fetchKnowledgeGraph).toHaveBeenCalledWith('*', 2, 150, expect.any(AbortSignal));
    });

    const input = screen.getByRole('combobox', { name: '实体搜索' });

    fireEvent.change(input, { target: { value: '慢' } });
    await waitFor(() => {
      expect(api.fetchKnowledgeGraphLabels).toHaveBeenCalledTimes(1);
    });

    fireEvent.change(input, { target: { value: '快' } });
    await waitFor(() => {
      expect(api.fetchKnowledgeGraphLabels).toHaveBeenCalledTimes(2);
    });

    fastReq.resolve({ items: ['快响应实体'], totalCount: 1 });
    await screen.findByRole('option', { name: '快响应实体' });

    slowReq.resolve({ items: ['过时实体'], totalCount: 1 });
    await Promise.resolve();
    expect(screen.getByRole('option', { name: '快响应实体' })).toBeInTheDocument();
    expect(screen.queryByRole('option', { name: '过时实体' })).not.toBeInTheDocument();

    fireEvent.change(input, { target: { value: '待关闭' } });
    await waitFor(() => {
      expect(api.fetchKnowledgeGraphLabels).toHaveBeenCalledTimes(3);
    });
    fireEvent.keyDown(input, { key: 'Escape' });

    closedReq.resolve({ items: ['关闭后返回'], totalCount: 1 });
    await Promise.resolve();
    expect(screen.queryByRole('listbox')).not.toBeInTheDocument();
    expect(screen.queryByText('关闭后返回')).not.toBeInTheDocument();

    fireEvent.change(input, { target: { value: '手输实体' } });
    await waitFor(() => {
      expect(api.fetchKnowledgeGraphLabels).toHaveBeenCalledTimes(4);
    });
    expect(screen.queryByRole('listbox')).not.toBeInTheDocument();

    const form = input.closest('form');
    expect(form).not.toBeNull();
    fireEvent.submit(form!);

    await waitFor(() => {
      expect(api.fetchKnowledgeGraph).toHaveBeenLastCalledWith(
        '手输实体',
        2,
        150,
        expect.any(AbortSignal)
      );
    });
  });

  it('loads >20 catalog games, scopes graph + suggestions by gameCode, resets via 全局视图, and avoids literal * on empty games', async () => {
    const twentyFiveGames: api.Game[] = Array.from({ length: 25 }, (_, i) => ({
      id: String(i + 1),
      slug: `game-${i + 1}`,
      name: `测试游戏 ${i + 1}`,
      summary: '',
      owned: false
    }));
    vi.mocked(api.listAllGames).mockResolvedValue(twentyFiveGames);
    vi.mocked(api.fetchKnowledgeGraphLabels).mockResolvedValue({
      items: ['测试实体25'],
      totalCount: 1
    });
    vi.mocked(api.fetchKnowledgeGraph).mockImplementation(async (label = '*', _d, _n, _s, opts) => {
      if (opts?.gameCode === 'game-24') {
        return { label, isTruncated: false, nodes: [], edges: [] };
      }
      return {
        label,
        isTruncated: false,
        nodes: [{ id: 'n25', label: '测试实体25', entityType: 'Skill', descriptions: [] }],
        edges: []
      };
    });

    render(<KnowledgeGraphPage onAskAssistant={vi.fn()} />);

    const gameSelect = (await screen.findByRole('combobox', { name: '游戏分图' })) as HTMLSelectElement;
    await waitFor(() => {
      expect(within(gameSelect).getByRole('option', { name: '测试游戏 25' })).toBeInTheDocument();
    });
    expect(screen.queryByText(/LightRAG/i)).not.toBeInTheDocument();

    // Select game #25 (>20) -> propagates gameCode to snapshot and autocomplete suggestions.
    fireEvent.change(gameSelect, { target: { value: 'game-25' } });
    await waitFor(() => {
      expect(api.fetchKnowledgeGraph).toHaveBeenLastCalledWith(
        '*',
        2,
        150,
        expect.any(AbortSignal),
        { gameCode: 'game-25', includeHistorical: false }
      );
    });

    const searchInput = screen.getByRole('combobox', { name: '实体搜索' });
    fireEvent.change(searchInput, { target: { value: '测试' } });
    await screen.findByRole('listbox');
    expect(api.fetchKnowledgeGraphLabels).toHaveBeenLastCalledWith('测试', 24, expect.any(AbortSignal), 'game-25');

    // Switch to empty game #24 -> clears searchInput, renders distinct empty copy without literal 「*」.
    fireEvent.change(gameSelect, { target: { value: 'game-24' } });
    expect(searchInput).toHaveValue('');
    expect(await screen.findByText(/游戏「测试游戏 24」暂无已索引的知识图谱/)).toBeInTheDocument();
    expect(screen.queryByText(/「\*」/)).not.toBeInTheDocument();

    // Click 全局视图 -> resets both gameCode and label back to all-games global graph.
    fireEvent.click(screen.getByRole('button', { name: '全局视图' }));
    await waitFor(() => {
      expect(gameSelect.value).toBe('');
      expect(api.fetchKnowledgeGraph).toHaveBeenLastCalledWith('*', 2, 150, expect.any(AbortSignal));
    });
  });

  it('prioritizes active edges over parallel historical edges, preserves historical reducer colors, shows badges/timestamps in Inspector, and renders all 7+1 Graphiti entity types', async () => {
    const graphitiNodes: api.KnowledgeGraphNode[] = [
      { id: 'n-game', label: '杀戮尖塔', entityType: 'Game', descriptions: ['肉鸽卡牌'] },
      { id: 'n-char', label: '静默猎手', entityType: 'Character', descriptions: [] },
      { id: 'n-skill', label: '催化剂', entityType: 'Skill', descriptions: [] },
      { id: 'n-item', label: '异蛇头骨', entityType: 'Item', descriptions: [] },
      { id: 'n-mech', label: '中毒', entityType: 'Mechanic', descriptions: [] },
      { id: 'n-quest', label: '高塔第四层', entityType: 'Quest', descriptions: [] },
      { id: 'n-patch', label: 'v2.3补丁', entityType: 'Patch', descriptions: [] },
      { id: 'n-ent', label: '未分类实体', entityType: 'Entity', descriptions: [] }
    ];
    // Put historical edge FIRST to prove active-edge prioritization prevents dropping active edge.
    const parallelEdges: api.KnowledgeGraphEdge[] = [
      {
        id: 'e-old',
        source: 'n-skill',
        target: 'n-mech',
        keywords: 'OLD_EFFECT',
        description: '改版前仅使中毒增加2层',
        weight: 1,
        validAt: '2025-01-01T00:00:00Z',
        invalidAt: '2026-12-26T00:00:00Z'
      },
      {
        id: 'e-active',
        source: 'n-skill',
        target: 'n-mech',
        keywords: 'AMPLIFIES',
        description: '当前版本使中毒层数翻倍',
        weight: 2,
        validAt: '2026-12-26T00:00:00Z'
      },
      {
        id: 'e-hist-only',
        source: 'n-patch',
        target: 'n-item',
        keywords: 'NERFED',
        description: '旧补丁削弱道具',
        weight: 1,
        validAt: '2025-06-01T00:00:00Z',
        invalidAt: '2025-12-01T00:00:00Z'
      }
    ];

    // Direct unit assertions on buildGraphologyGraph + resolveEdgeReducerAttrs (jsdom lacks WebGL2).
    const g = buildGraphologyGraph(graphitiNodes, parallelEdges, '*');
    const pairEdgeKey = g.edge('n-skill', 'n-mech');
    expect(pairEdgeKey).toBe('e-active');
    expect(g.getEdgeAttribute(pairEdgeKey!, 'isHistorical')).toBe(false);
    expect(g.getEdgeAttribute(pairEdgeKey!, 'historicalParallelCount')).toBe(1);

    const histKey = g.edge('n-patch', 'n-item');
    expect(histKey).toBe('e-hist-only');
    const histAttrs = g.getEdgeAttributes(histKey!);
    expect(histAttrs.isHistorical).toBe(true);
    expect(histAttrs.color).toBe(HISTORICAL_EDGE_COLOR);
    expect(
      resolveEdgeReducerAttrs(histAttrs, { color: histAttrs.color }, { hidden: false, isSelected: false, hasFocus: true, incidentToFocus: true }).color
    ).toBe(HISTORICAL_EDGE_COLOR);
    expect(
      resolveEdgeReducerAttrs(histAttrs, { color: histAttrs.color }, { hidden: false, isSelected: true, hasFocus: false, incidentToFocus: false }).color
    ).toBe(HISTORICAL_EDGE_SELECTED_COLOR);

    vi.mocked(api.fetchKnowledgeGraph).mockResolvedValue({
      label: '*',
      isTruncated: false,
      nodes: graphitiNodes,
      edges: parallelEdges
    });

    render(<KnowledgeGraphPage onAskAssistant={vi.fn()} />);

    const histCheckbox = screen.getByRole('checkbox', { name: '包含历史关系' });
    fireEvent.click(histCheckbox);
    await waitFor(() => {
      expect(api.fetchKnowledgeGraph).toHaveBeenLastCalledWith(
        '*',
        2,
        150,
        expect.any(AbortSignal),
        { gameCode: '', includeHistorical: true }
      );
    });

    // Open legend popover -> verify all 7+1 Graphiti Chinese type labels appear.
    fireEvent.click(screen.getByRole('button', { name: '图例' }));
    const legend = screen.getByLabelText('实体类型筛选');
    for (const label of ['游戏作品', '角色/Boss', '技能/卡牌', '道具/装备', '机制/系统', '任务/区域', '补丁/版本', '通用实体']) {
      expect(within(legend).getByText(label)).toBeInTheDocument();
    }

    // Click fallback node "催化剂" -> Inspector lists BOTH parallel edges, badges ONLY the invalidated edge.
    fireEvent.click(screen.getByRole('button', { name: '催化剂' }));
    const inspector = screen.getByLabelText('实体与关系详情');
    expect(within(inspector).getByText('当前版本使中毒层数翻倍')).toBeInTheDocument();
    expect(within(inspector).getByText('改版前仅使中毒增加2层')).toBeInTheDocument();
    expect(within(inspector).getAllByText('历史关系（已失效）')).toHaveLength(1);
    expect(within(inspector).getByText(/失效：/)).toBeInTheDocument();
  });

  it('recovers from listAllGames and fetchKnowledgeGraph failures while preserving user filter state', async () => {
    vi.mocked(api.listAllGames)
      .mockRejectedValueOnce(new Error('catalog down'))
      .mockResolvedValueOnce([{ id: '1', slug: 'elden-ring', name: '艾尔登法环', summary: '', owned: false }]);
    vi.mocked(api.fetchKnowledgeGraph)
      .mockRejectedValueOnce(new Error('图谱服务繁忙'))
      .mockResolvedValue({
        label: '*',
        isTruncated: false,
        nodes: [{ id: 'n1', label: '玛莲妮亚', entityType: 'Character', descriptions: [] }],
        edges: []
      });

    render(<KnowledgeGraphPage initialGameCode="elden-ring" initialGameName="艾尔登法环" onAskAssistant={vi.fn()} />);

    // Fallback option displays game name even when listAllGames failed.
    const gameSelect = screen.getByRole('combobox', { name: '游戏分图' }) as HTMLSelectElement;
    expect(gameSelect.value).toBe('elden-ring');
    expect(await screen.findByRole('button', { name: '游戏列表加载失败，点击重试' })).toBeInTheDocument();

    // Error overlay offers Retry while retaining gameCode state.
    expect(await screen.findByRole('alert')).toHaveTextContent('图谱服务繁忙');
    fireEvent.click(screen.getByRole('button', { name: '重试' }));
    expect(await screen.findByRole('button', { name: '玛莲妮亚' })).toBeInTheDocument();
    expect(gameSelect.value).toBe('elden-ring');

    // Retrying game list clears non-blocking banner.
    fireEvent.click(screen.getByRole('button', { name: '游戏列表加载失败，点击重试' }));
    await waitFor(() => {
      expect(screen.queryByRole('button', { name: '游戏列表加载失败，点击重试' })).not.toBeInTheDocument();
    });
  });
});
