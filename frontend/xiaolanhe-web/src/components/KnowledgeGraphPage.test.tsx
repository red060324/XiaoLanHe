import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import KnowledgeGraphPage from './KnowledgeGraphPage';
import * as api from '../lib/api';

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

vi.mock('../lib/api', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../lib/api')>();
  return {
    ...actual,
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
});
