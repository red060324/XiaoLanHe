import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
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

  it('defaults to global graph with 150 max nodes and loads dynamic popular labels', async () => {
    vi.mocked(api.fetchKnowledgeGraphLabels).mockResolvedValue({
      items: ['黑神话：悟空', '赛博朋克2077'],
      totalCount: 2
    });
    vi.mocked(api.fetchKnowledgeGraph).mockResolvedValue({
      label: '*',
      isTruncated: false,
      nodes: [
        {
          id: 'n1',
          label: '艾尔登法环',
          entityType: 'content',
          descriptions: ['FromSoftware 开放世界动作 RPG。']
        }
      ],
      edges: []
    });

    render(<KnowledgeGraphPage onAskAssistant={vi.fn()} />);

    await waitFor(() => {
      expect(api.fetchKnowledgeGraph).toHaveBeenCalledWith('*', 2, 150, expect.any(AbortSignal));
    });

    const presetBtn = await screen.findByRole('button', { name: '赛博朋克2077' });
    fireEvent.click(presetBtn);

    await waitFor(() => {
      expect(api.fetchKnowledgeGraph).toHaveBeenLastCalledWith(
        '赛博朋克2077',
        2,
        150,
        expect.any(AbortSignal)
      );
    });
  });
});
