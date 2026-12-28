import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import * as api from '../lib/api';
import AdminEvalPage from './AdminEvalPage';

vi.mock('../lib/api', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../lib/api')>();
  return {
    ...actual,
    listAdminEvalRuns: vi.fn(),
    runAdminEvalOffline: vi.fn(),
    listAdminEvalBadcases: vi.fn(),
    promoteAdminEvalBadcase: vi.fn(),
    listAdminEvalCases: vi.fn(),
    createAdminEvalCase: vi.fn(),
    deleteAdminEvalCase: vi.fn(),
    runAdminEvalLive: vi.fn(),
    getAdminEvalRun: vi.fn(),
    compareAdminEvalRuns: vi.fn(),
  };
});

beforeEach(() => {
  vi.resetAllMocks();
  vi.mocked(api.listAdminEvalRuns).mockResolvedValue({
    items: [
      {
        id: 10,
        runType: 'offline_suite',
        status: 'completed',
        label: '基线 A',
        enableJudge: false,
        totalCases: 70,
        passedCases: 69,
        passRate: 69 / 70,
        summary: {},
        startedAt: '2026-12-23T08:00:00Z',
      },
      {
        id: 11,
        runType: 'offline_suite',
        status: 'completed',
        label: '目标 B',
        enableJudge: false,
        totalCases: 70,
        passedCases: 70,
        passRate: 1,
        summary: {},
        startedAt: '2026-12-23T09:00:00Z',
      },
    ],
    liveRunActive: false,
  });
  vi.mocked(api.listAdminEvalCases).mockResolvedValue({ items: [] });
});

afterEach(() => {
  cleanup();
});

describe('AdminEvalPage 效果评测工作台', () => {
  it('supports offline replay baseline execution and renders summary KPIs', async () => {
    vi.mocked(api.runAdminEvalOffline).mockResolvedValue({
      run: {
        id: 12,
        runType: 'offline_suite',
        status: 'completed',
        label: '离线回归',
        enableJudge: false,
        totalCases: 70,
        passedCases: 70,
        passRate: 1,
        summary: { byCategory: { inline_citations: 10 } },
        startedAt: '2026-12-23T09:30:00Z',
      },
    });

    render(<AdminEvalPage />);
    fireEvent.click(screen.getByRole('button', { name: '一键运行离线回放' }));

    expect(await screen.findByText(/离线基线评测完成：70\/70 通过/)).toBeInTheDocument();
    expect(screen.getByText('inline_citations: 10')).toBeInTheDocument();
  });

  it('renders Badcase pool, disables promote when userPrompt is missing, and promotes valid badcases', async () => {
    vi.mocked(api.listAdminEvalBadcases).mockResolvedValue({
      summary: {
        window: '7d',
        rangeStart: '2026-12-17',
        rangeEnd: '2026-12-23',
        feedbackUp: 12,
        feedbackDown: 2,
        reasonCounts: { inaccurate: 2 },
        totalAnswers: 100,
        trackedAnswers: 90,
        degradedAnswers: 3,
        degradedRate: 3 / 90,
      },
      items: [
        {
          sourceRef: 'feedback:1',
          kind: 'thumbs_down',
          feedbackId: 1,
          reason: 'inaccurate',
          degraded: false,
          deepSearch: false,
          citationCount: 1,
          userPrompt: 'Apex 最新赛季什么时候更新',
          answerPreview: '旧赛季回答',
          createdAt: '2026-12-23T08:00:00Z',
        },
        {
          sourceRef: 'feedback:2',
          kind: 'thumbs_down',
          feedbackId: 2,
          reason: 'missing_source',
          degraded: false,
          deepSearch: false,
          citationCount: 0,
          userPrompt: '',
          answerPreview: '',
          createdAt: '2026-12-23T07:00:00Z',
        },
      ],
    });
    vi.mocked(api.promoteAdminEvalBadcase).mockResolvedValue({
      alreadyExists: false,
      item: {
        id: 5,
        caseKey: 'badcase-feedback-1',
        title: 'Badcase: Apex 最新赛季什么时候更新',
        caseType: 'assistant_e2e',
        source: 'badcase',
        sourceRef: 'feedback:1',
        input: { prompt: 'Apex 最新赛季什么时候更新' },
        expected: {},
        tags: ['badcase'],
        createdAt: '2026-12-23T09:00:00Z',
        updatedAt: '2026-12-23T09:00:00Z',
      },
    });

    render(<AdminEvalPage />);
    fireEvent.click(screen.getByRole('tab', { name: '线上 Badcase 池' }));

    expect(await screen.findByText('Apex 最新赛季什么时候更新')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: '缺少关联提问' })).toBeDisabled();

    fireEvent.click(screen.getByRole('button', { name: '沉淀为评测用例' }));
    expect(await screen.findByText(/已沉淀为评测用例/)).toBeInTheDocument();
    expect(vi.mocked(api.promoteAdminEvalBadcase)).toHaveBeenCalledWith({
      sourceRef: 'feedback:1',
      prompt: 'Apex 最新赛季什么时候更新',
      deepSearch: false,
    });
  });

  it('defaults enableJudge to false, surfaces SSRF/empty_shell badges and 409 busy notice', async () => {
    vi.mocked(api.runAdminEvalLive)
      .mockResolvedValueOnce({
        run: {
          id: 20,
          runType: 'live_single',
          status: 'completed',
          label: '单次诊断',
          enableJudge: false,
          totalCases: 1,
          passedCases: 0,
          passRate: 0,
          summary: {},
          startedAt: '2026-12-23T09:00:00Z',
          items: [
            {
              id: 101,
              runId: 20,
              caseKey: 'adhoc-web_extract',
              caseType: 'web_extract',
              title: 'http://169.254.169.254/latest',
              passed: false,
              latencyMs: 5,
              metrics: { ssrfBlocked: true },
              errorClass: 'forbidden',
              createdAt: '2026-12-23T09:00:00Z',
            },
          ],
        },
      })
      .mockRejectedValueOnce(new Error('live_eval_busy: another live evaluation is currently running'));

    render(<AdminEvalPage />);
    fireEvent.click(screen.getByRole('tab', { name: '按需实测与用例集' }));

    const judgeCheckbox = screen.getByLabelText(/开启 LLM-as-a-Judge/) as HTMLInputElement;
    expect(judgeCheckbox.checked).toBe(false);

    fireEvent.change(screen.getByLabelText('评测维度'), { target: { value: 'web_extract' } });
    fireEvent.change(screen.getByLabelText('目标网页 URL'), { target: { value: 'http://169.254.169.254/latest' } });
    fireEvent.click(screen.getByRole('button', { name: '立即单次实测' }));

    expect(await screen.findByText('SSRF 阻断 (forbidden)')).toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: '立即单次实测' }));
    expect(await screen.findByText(/已有正在执行的真模型实测任务/)).toBeInTheDocument();
  });

  it('compares two historical runs in history tab', async () => {
    vi.mocked(api.compareAdminEvalRuns).mockResolvedValue({
      comparison: {
        baseRun: {
          id: 10,
          runType: 'offline_suite',
          status: 'completed',
          label: '基线 A',
          enableJudge: false,
          totalCases: 70,
          passedCases: 69,
          passRate: 69 / 70,
          summary: {},
          startedAt: '2026-12-23T08:00:00Z',
        },
        targetRun: {
          id: 11,
          runType: 'offline_suite',
          status: 'completed',
          label: '目标 B',
          enableJudge: false,
          totalCases: 70,
          passedCases: 70,
          passRate: 1,
          summary: {},
          startedAt: '2026-12-23T09:00:00Z',
        },
        passRateDelta: 0.0143,
        avgLatencyMsDelta: -5,
        judgeAvgDelta: null,
        regressedCount: 0,
        improvedCount: 1,
        unchangedCount: 69,
        addedCount: 0,
        removedCount: 0,
        items: [
          {
            matchKey: 'key:c1',
            caseKey: 'c1',
            title: 'c1',
            caseType: 'inline_citations',
            status: 'improved',
            basePassed: false,
            targetPassed: true,
          },
        ],
      },
    });

    render(<AdminEvalPage />);
    fireEvent.click(screen.getByRole('tab', { name: '历史与版本对比' }));

    await waitFor(() => expect(screen.getByLabelText('基准批次')).toBeInTheDocument());
    fireEvent.change(screen.getByLabelText('基准批次'), { target: { value: '10' } });
    fireEvent.change(screen.getByLabelText('目标批次'), { target: { value: '11' } });
    fireEvent.click(screen.getByRole('button', { name: '对比两批次' }));

    expect(await screen.findByLabelText('批次对比结果')).toBeInTheDocument();
    expect(screen.getByText('improved')).toBeInTheDocument();
  });

  it('uses Graphiti-aligned 知识检索模式 copy without LightRAG labels when kb_recall probe is mounted', async () => {
    render(<AdminEvalPage />);
    fireEvent.click(screen.getByRole('tab', { name: '按需实测与用例集' }));
    const typeSelect = await screen.findByLabelText('评测维度');
    fireEvent.change(typeSelect, { target: { value: 'kb_recall' } });

    expect(await screen.findByLabelText('知识检索模式')).toBeInTheDocument();
    expect(screen.queryByText(/LightRAG/i)).not.toBeInTheDocument();
  });
});
