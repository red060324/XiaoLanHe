import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import KnowledgeAdmin from './KnowledgeAdmin';
import * as api from '../lib/api';

vi.mock('../lib/api', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../lib/api')>();
  return {
    ...actual,
    listKnowledgeDocuments: vi.fn(),
    fetchKnowledgeURL: vi.fn(),
    createKnowledgeDocument: vi.fn(),
    deleteKnowledgeDocument: vi.fn(),
    getKnowledgeTrack: vi.fn(),
  };
});

describe('KnowledgeAdmin', () => {
  afterEach(() => {
    cleanup();
    vi.restoreAllMocks();
  });

  beforeEach(() => {
    vi.clearAllMocks();
    vi.mocked(api.listKnowledgeDocuments).mockResolvedValue({
      items: [
        {
          documentId: 'doc-1',
          sourceKey: 'xlh-g-elden-ring-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa.txt',
          title: '艾尔登法环：玛莲妮亚 Boss 机制指南',
          gameCode: 'elden-ring',
          status: 'PROCESSED',
          contentLength: 4200,
          chunksCount: 4,
        },
        {
          documentId: 'doc-2',
          sourceKey: 'xlh-bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb.txt',
          status: 'PROCESSED',
          contentLength: 1800,
          chunksCount: 2,
        },
      ],
      page: 1,
      pageSize: 20,
      totalCount: 2,
      totalPages: 1,
    });
  });

  it('renders readable title and gameCode badge and falls back to sourceKey for legacy docs', async () => {
    render(<KnowledgeAdmin />);
    expect(await screen.findByText('艾尔登法环：玛莲妮亚 Boss 机制指南')).toBeInTheDocument();
    expect(screen.getByText(/\[elden-ring\]/)).toBeInTheDocument();
    expect(
      screen.getByText('xlh-bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb.txt'),
    ).toBeInTheDocument();
    expect(screen.getByText('知识库管理')).toBeInTheDocument();
    expect(screen.queryByText(/LightRAG/i)).not.toBeInTheDocument();
  });

  it('fetches cleaned URL preview into draft without auto-submitting, confirms overwrite, and preserves draft on error', async () => {
    vi.mocked(api.fetchKnowledgeURL).mockResolvedValueOnce({
      url: 'https://bg3.wiki/wiki/Classes',
      title: 'Classes - Baldur’s Gate 3',
      contentText: '## Playable classes\nBarbarian, Bard, Cleric',
      sourceType: 'wiki_guide',
      extractor: 'mediawiki_api',
      suggestedGameCode: 'baldurs-gate-3',
      truncated: false,
    });

    render(<KnowledgeAdmin />);
    await screen.findByText('艾尔登法环：玛莲妮亚 Boss 机制指南');

    const urlInput = screen.getByLabelText('来源 URL');
    const fetchBtn = screen.getByRole('button', { name: '抓取网页正文' });
    expect(fetchBtn).toBeDisabled();

    fireEvent.change(urlInput, { target: { value: 'https://bg3.wiki/wiki/Classes' } });
    expect(fetchBtn).not.toBeDisabled();
    fireEvent.click(fetchBtn);

    await waitFor(() => {
      expect(screen.getByLabelText('知识标题')).toHaveValue('Classes - Baldur’s Gate 3');
      expect(screen.getByLabelText('知识正文')).toHaveValue('## Playable classes\nBarbarian, Bard, Cleric');
      expect(screen.getByLabelText('游戏标识')).toHaveValue('baldurs-gate-3');
    });
    expect(api.createKnowledgeDocument).not.toHaveBeenCalled();

    // Non-empty draft requires confirm before overwrite; cancelling keeps draft intact.
    const confirmSpy = vi.spyOn(window, 'confirm').mockReturnValueOnce(false);
    fireEvent.click(fetchBtn);
    expect(confirmSpy).toHaveBeenCalledTimes(1);
    expect(api.fetchKnowledgeURL).toHaveBeenCalledTimes(1);

    // Fetch error preserves existing draft content.
    confirmSpy.mockReturnValueOnce(true);
    vi.mocked(api.fetchKnowledgeURL).mockRejectedValueOnce(new Error('目标 URL 被安全策略拦截'));
    fireEvent.click(fetchBtn);
    expect(await screen.findByRole('alert')).toHaveTextContent('目标 URL 被安全策略拦截');
    expect(screen.getByLabelText('知识正文')).toHaveValue('## Playable classes\nBarbarian, Bard, Cleric');
    expect(api.createKnowledgeDocument).not.toHaveBeenCalled();
  });
});
