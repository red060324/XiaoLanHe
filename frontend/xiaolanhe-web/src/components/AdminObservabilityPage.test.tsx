import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { formatNanoCny } from './AIUsagePanel';
import AdminGate from './AdminGate';
import AdminObservabilityPage from './AdminObservabilityPage';
import AdminWorkspace from './AdminWorkspace';
import type {
  AdminObservabilityLogPage,
  AdminObservabilityOverview,
  AdminObservabilityTraceDetail,
  AdminObservabilityTracePage,
} from '../lib/api';

const sampleOverview: AdminObservabilityOverview = {
  generatedAt: '2026-12-22T03:00:00Z',
  dependencies: [
    { name: 'postgres', status: 'ok', latencyMs: 1.4, checkedAt: '2026-12-22T03:00:00Z' },
    { name: 'redis', status: 'ok', latencyMs: 0.8, checkedAt: '2026-12-22T03:00:00Z' },
    {
      name: 'lightrag',
      status: 'unavailable',
      latencyMs: 1500,
      errorClass: 'deadline',
      checkedAt: '2026-12-22T03:00:00Z',
    },
  ],
  http: {
    totalRequests: 42,
    status2xx: 39,
    status3xx: 0,
    status4xx: 2,
    status5xx: 1,
    p95LatencyMs: 85.5,
    routes: [
      {
        method: 'POST',
        route: '/api/chat/stream',
        total: 12,
        status2xx: 11,
        status3xx: 0,
        status4xx: 0,
        status5xx: 1,
        p95LatencyMs: 240,
      },
    ],
  },
  postgres: {
    maxConnections: 25,
    totalConnections: 4,
    acquiredConnections: 1,
    idleConnections: 3,
    emptyAcquireCount: 0,
    emptyAcquireWaitMs: 0,
    canceledAcquireCount: 0,
    appliedMigrations: 5,
  },
  redis: { totalConns: 3, idleConns: 2, staleConns: 0, hits: 88, misses: 4, timeouts: 0 },
  lightrag: {
    totalRequests: 6,
    errorRequests: 1,
    queriesTotal: 5,
    queryP95Ms: 320,
    healthy: true,
    pipelineActive: false,
    recoveryRequired: false,
    documents: { processed: 12 },
  },
  assistant: {
    totalRuns: 10,
    errorRuns: 1,
    ttftP50Ms: 180,
    ttftP95Ms: 420,
    fallbacksTotal: 2,
    fallbackByReason: { partial_source: 2 },
    feedbackUp: 4,
    feedbackDown: 1,
    webSearchOk: 3,
    webSearchFallback: 1,
    webSearchError: 0,
    webFetchOk: 2,
    webFetchError: 0,
    webFetchSsrfBlocked: 0,
  },
  model: { totalRequests: 14, errorRequests: 0, promptTokens: 1200, completionTokens: 600, totalTokens: 1800 },
  runtime: { goroutines: 22, heapAllocBytes: 12 * 1024 * 1024, heapSysBytes: 24 * 1024 * 1024, numGc: 9, uptimeSeconds: 3665 },
  buffers: {
    logsBuffered: 12,
    logsCapacity: 300,
    logsDropped: 4,
    logsEstimatedBytes: 16384,
    tracesBuffered: 8,
    tracesCapacity: 100,
    tracesInflight: 1,
    tracesDropped: 2,
    tracesEstimatedBytes: 32768,
    otelExportEnabled: false,
  },
};

const sampleLogs: AdminObservabilityLogPage = {
  items: [
    {
      seq: 2,
      timestamp: '2026-12-22T03:00:01Z',
      level: 'WARN',
      message: 'assistant retrieval partial',
      event: 'assistant.run',
      requestId: 'req-abc-123',
      traceId: 'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
      spanId: '1111111111111111',
      attrs: { route: 't2_research' },
    },
    {
      seq: 1,
      timestamp: '2026-12-22T02:59:00Z',
      level: 'INFO',
      message: 'older trace already evicted',
      event: 'chat.done',
      requestId: 'req-evicted',
      traceId: 'bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb',
    },
  ],
  totalBuffered: 2,
  capacity: 300,
  droppedTotal: 4,
  estimatedBytes: 4096,
};

const sampleTraces: AdminObservabilityTracePage = {
  items: [
    {
      traceId: 'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
      requestId: 'req-abc-123',
      rootName: 'POST /api/chat/stream',
      method: 'POST',
      route: '/api/chat/stream',
      httpStatus: 200,
      status: 'ok',
      startTime: '2026-12-22T03:00:00.000Z',
      endTime: '2026-12-22T03:00:00.250Z',
      durationMs: 250,
      spanCount: 48,
      truncatedSpans: 12,
    },
  ],
  totalBuffered: 1,
  capacity: 100,
  inflightCount: 0,
  droppedTotal: 2,
  estimatedBytes: 8192,
};

const sampleTraceDetail: AdminObservabilityTraceDetail = {
  ...sampleTraces.items[0],
  spans: [
    {
      spanId: 'root-span',
      name: 'POST /api/chat/stream',
      startTime: '2026-12-22T03:00:00.000Z',
      endTime: '2026-12-22T03:00:00.250Z',
      durationMs: 250,
      status: 'ok',
      attrs: { 'http.route': '/api/chat/stream', 'http.status_code': '200' },
    },
    {
      spanId: 'child-span',
      parentSpanId: 'root-span',
      name: 'assistant.triage',
      startTime: '2026-12-22T03:00:00.020Z',
      endTime: '2026-12-22T03:00:00.120Z',
      durationMs: 100,
      status: 'ok',
      attrs: { 'assistant.tier': 'T2_RESEARCH' },
    },
  ],
};

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

describe('AdminObservabilityPage 系统观测三件套', () => {
  const fetchMock = vi.fn<typeof fetch>();

  beforeEach(() => {
    fetchMock.mockReset();
    vi.stubGlobal('fetch', fetchMock);
  });

  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
  });

  function pricedOverview(cached: string, nano: string): AdminObservabilityOverview {
    const pricedTokens = { input: '1000', cached, output: '100', reasoning: '40', total: '1100' };
    const total = {
      attempts: 3, finished: 2, failed: 1, inFlight: 1, validUsage: 2, estimatedCalls: 1, missingPrice: 0, missingUsage: 0,
      tokens: { ...pricedTokens, input: '2000', cached: '500', output: '200', reasoning: '80', total: '2200' },
      pricedTokens, costNanoCny: nano, overflow: false
    };
    const empty = {
      attempts: 0, finished: 0, failed: 0, inFlight: 0, validUsage: 0, estimatedCalls: 0, missingPrice: 0, missingUsage: 0,
      tokens: null, pricedTokens: null, costNanoCny: null, overflow: false
    };
    const group = { allowed: 0, minute: 0, day: 0, concurrency: 0, capacity: 0, unavailable: 0 };
    return {
      ...sampleOverview,
      assistant: { ...sampleOverview.assistant, replyCacheHit: 2, replyCacheMiss: 3, replyCacheBypass: 7, replyCacheError: 4 },
      lightrag: { ...sampleOverview.lightrag, searchCacheHit: 3, searchCacheMiss: 1, searchCacheBypass: 0, searchCacheError: 0 },
      aiUsage: {
        since: '2026-12-29T00:00:00Z', total,
        priceBasis: { version: 'v1', asOf: '2026-12-29', model: 'qwen3.8-flash', region: '北京',
          inputNanoCny: 800, cachedNanoCny: 100, outputNanoCny: 2700, answerSupported: true, structuredSupported: false },
        sources: { chat: total, title: empty, other: empty, live_eval: empty },
        replySavings: { hits: 2, estimatedHits: 1, unknownHits: 1, savedNanoCny: '930000',
          pricedTokens: { ...pricedTokens, cached: '200' }, overflow: false },
        admission: { enabled: true, chat: { ...group, allowed: 3, minute: 7 }, title: group, search: group }
      }
    };
  }

  it('按整数格式化人民币金额，区分小额、零和未知', () => {
    expect(formatNanoCny(null)).toBe('—');
    expect(formatNanoCny('NaN')).toBe('—');
    expect(formatNanoCny('0')).toBe('¥0.000000');
    expect(formatNanoCny('100')).toBe('< ¥0.000001');
    expect(formatNanoCny('1500')).toBe('¥0.000002');
    expect(formatNanoCny('18446744073709551615')).toBe('¥18446744073.709552');
  });

  it('分开已估与全部用量、两层命中和节省，刷新后可复算未舍入金额', async () => {
    fetchMock.mockResolvedValueOnce(jsonResponse(pricedOverview('0', '1070000')))
      .mockResolvedValueOnce(jsonResponse(pricedOverview('500', '720000')));
    render(<AdminObservabilityPage />);
    const block = await screen.findByRole('region', { name: 'AI 用量与预估费用' });
    expect(block).toHaveTextContent('本次启动以来');
    expect(block).toHaveTextContent('¥0.001070');
    expect(block).toHaveTextContent('¥0.000930');
    expect(block).toHaveTextContent('40%');
    expect(block).toHaveTextContent('75%');
    expect(block).toHaveTextContent('2 / 5');
    expect(block).toHaveTextContent('3 / 4');
    expect(block).toHaveTextContent('1 / 2');
    expect(block).toHaveTextContent('2026-12-29');
    expect(block).toHaveTextContent('未定价');
    const toggle = within(block).getByText('计价明细');
    fireEvent.click(toggle);
    const details = toggle.closest('details')!;
    expect(details).toHaveAttribute('open');
    expect(details).toHaveTextContent('1070000');
    expect(details).toHaveTextContent('930000');
    expect(details).toHaveTextContent('2700');
    fireEvent.click(screen.getByRole('button', { name: '刷新' }));
    await waitFor(() => expect(block).toHaveTextContent('¥0.000720'));
    expect(details).toHaveTextContent('720000');
    expect(details).toHaveTextContent('500');
    expect(details).not.toHaveTextContent('1070000');
  });

  it('旧版保留计数，零分母、无价格和溢出均不虚报，失败清空并支持重试', async () => {
    const unavailable = pricedOverview('0', '1070000');
    const usage = unavailable.aiUsage!;
    usage.total.overflow = true;
    usage.admission.enabled = false;
    usage.replySavings = { estimatedHits: 0, hits: 0, unknownHits: 0, pricedTokens: null, savedNanoCny: null, overflow: false };
    unavailable.assistant.replyCacheHit = unavailable.assistant.replyCacheMiss = 0;
    fetchMock.mockResolvedValueOnce(jsonResponse(sampleOverview))
      .mockResolvedValueOnce(jsonResponse(unavailable))
      .mockResolvedValueOnce(jsonResponse({ error: { message: 'unavailable' } }, 503))
      .mockResolvedValueOnce(jsonResponse(pricedOverview('0', '1070000')));
    render(<AdminObservabilityPage />);
    const block = await screen.findByRole('region', { name: 'AI 用量与预估费用' });
    expect(block).toHaveTextContent('暂不可用');
    expect(block).toHaveTextContent('14');
    expect(block).toHaveTextContent('1800');
    fireEvent.click(screen.getByRole('button', { name: '刷新' }));
    await waitFor(() => expect(block).toHaveTextContent('未启用'));
    expect(block).toHaveTextContent('—');
    expect(block).not.toHaveTextContent('¥0.000000');
    expect(block).not.toHaveTextContent('NaN');
    fireEvent.click(screen.getByRole('button', { name: '刷新' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('unavailable');
    expect(block).not.toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: '重试' }));
    await waitFor(() => expect(screen.getByRole('region', { name: 'AI 用量与预估费用' })).toHaveTextContent('¥0.001070'));
  });

  it('切换身份后旧请求晚到不会重建旧费用', async () => {
    let late!: (response: Response) => void;
    fetchMock.mockReturnValueOnce(new Promise<Response>((resolve) => { late = resolve; }))
      .mockResolvedValueOnce(jsonResponse(sampleOverview));
    const { rerender } = render(<AdminObservabilityPage key="first" />);
    rerender(<AdminObservabilityPage key="second" />);
    const block = await screen.findByRole('region', { name: 'AI 用量与预估费用' });
    await act(async () => late(jsonResponse(pricedOverview('0', '1070000'))));
    expect(block).toHaveTextContent('暂不可用');
    expect(block).not.toHaveTextContent('¥0.001070');
  });

  it('非观测子页不触发任何 /api/admin/observability/* 请求', () => {
    render(
      <AdminWorkspace
        page="channels"
        name="red"
        onNavigate={vi.fn()}
        onExit={vi.fn()}
        onSignOut={vi.fn()}
      >
        <div>分区管理内容</div>
      </AdminWorkspace>,
    );
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it('渲染免责声明、六大核心观测域、依赖健康与手动刷新（无后台轮询）', async () => {
    fetchMock.mockImplementation(async (input) => {
      const url = String(input);
      if (url === '/api/admin/observability/overview') return jsonResponse(sampleOverview);
      return jsonResponse({}, 404);
    });

    render(<AdminObservabilityPage />);

    expect(await screen.findByText('外部 OTLP：未开启')).toBeTruthy();
    expect(screen.getByText('进程内实时缓冲 · 重启清空 · 已集中脱敏')).toBeTruthy();
    expect(screen.getByText('PostgreSQL')).toBeTruthy();
    expect(screen.getByText('错误分类：deadline')).toBeTruthy();
    expect(screen.getByText('HTTP 请求')).toBeTruthy();
    expect(screen.getByText('PostgreSQL 连接池')).toBeTruthy();
    expect(screen.getByText('Redis 连接池')).toBeTruthy();
    expect(screen.getAllByText('知识库 (Graphiti)').length).toBeGreaterThanOrEqual(2);
    expect(screen.queryByText(/LightRAG/i)).not.toBeInTheDocument();
    expect(screen.getByText('助手与模型')).toBeTruthy();
    expect(screen.getByText('Go 运行态与缓冲')).toBeTruthy();
    expect(screen.getByText(/日志 12\/300（淘汰 4）/)).toBeTruthy();

    // Only overview fetched on initial mount and stays idle (no background polling)
    expect(fetchMock).toHaveBeenCalledTimes(1);
    const setIntervalSpy = vi.spyOn(window, 'setInterval');
    await new Promise((r) => setTimeout(r, 120));
    expect(setIntervalSpy).not.toHaveBeenCalled();
    expect(fetchMock).toHaveBeenCalledTimes(1);
    setIntervalSpy.mockRestore();

    fireEvent.click(screen.getByRole('button', { name: '刷新' }));
    await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(2));
  });

  it('支持 trace_id 与 request_id 双向联动，并清晰区分 404 已淘汰链路与 503 重试', async () => {
    let failOverviewOnce = true;
    fetchMock.mockImplementation(async (input) => {
      const url = String(input);
      if (url === '/api/admin/observability/overview') {
        if (failOverviewOnce) {
          failOverviewOnce = false;
          return jsonResponse({ error: { message: 'service unavailable' } }, 503);
        }
        return jsonResponse(sampleOverview);
      }
      if (url.startsWith('/api/admin/observability/logs')) {
        return jsonResponse(sampleLogs);
      }
      if (url === '/api/admin/observability/traces/bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb') {
        return jsonResponse({ error: { code: 'not_found', message: 'trace not found' } }, 404);
      }
      if (url === '/api/admin/observability/traces/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa') {
        return jsonResponse(sampleTraceDetail);
      }
      if (url.startsWith('/api/admin/observability/traces')) {
        return jsonResponse(sampleTraces);
      }
      return jsonResponse({}, 404);
    });

    render(<AdminObservabilityPage />);

    // 503 local error + in-place retry recovery
    expect(await screen.findByText(/技术指标加载失败/)).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: '重试' }));
    expect(await screen.findByText('PostgreSQL')).toBeTruthy();

    // Switch to Logs tab
    fireEvent.click(screen.getByRole('tab', { name: '脱敏日志' }));
    expect(await screen.findByText('assistant retrieval partial')).toBeTruthy();

    // Click evicted trace_id -> jumps to Traces tab and shows dedicated 404 evicted notice (no retry loop)
    fireEvent.click(screen.getByRole('button', { name: /trace: bbbbbbbbbbbb/ }));
    expect(await screen.findByText(/已从最近 100 条进程内缓冲淘汰或未纳入采样/)).toBeTruthy();
    expect(screen.queryByRole('button', { name: '重试' })).toBeNull();

    // Click 返回最新链路 clears filter and restores trace list
    fireEvent.click(screen.getByRole('button', { name: '返回最新链路' }));
    expect(await screen.findByRole('button', { name: 'POST /api/chat/stream' })).toBeTruthy();

    // Click Logs tab -> click request_id chip -> jumps to Traces filtered by requestId & auto-opens waterfall
    fireEvent.click(screen.getByRole('tab', { name: '脱敏日志' }));
    expect(await screen.findByText('assistant retrieval partial')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: /req: req-abc-123/ }));

    expect(await screen.findByText('assistant.triage')).toBeTruthy();
    expect(screen.getByText('已截断 12 个子 Span')).toBeTruthy();

    // From waterfall, click 查看关联日志 -> jumps back to Logs filtered by traceId
    fireEvent.click(screen.getByRole('button', { name: '查看关联日志' }));
    await waitFor(() => {
      const calledUrls = fetchMock.mock.calls.map(([u]) => String(u));
      expect(calledUrls.some((u) => u.includes('/api/admin/observability/logs?traceId=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa'))).toBe(true);
    });
  });

  it('区分冷启动空态与筛选 0 匹配空态（带清除筛选），丢弃迟到响应并忽略主动取消', async () => {
    const slowHolder: { resolve: ((r: Response) => void) | null } = { resolve: null };
    let mode: 'cold' | 'filtered_empty' | 'slow_then_fast' = 'cold';

    fetchMock.mockImplementation((input, init) => {
      const url = String(input);
      if (url === '/api/admin/observability/overview') {
        return Promise.resolve(jsonResponse(sampleOverview));
      }
      if (url.startsWith('/api/admin/observability/logs')) {
        if (mode === 'cold') {
          return Promise.resolve(jsonResponse({ items: [], totalBuffered: 0, capacity: 300, droppedTotal: 0, estimatedBytes: 0 }));
        }
        if (mode === 'filtered_empty') {
          if (url.includes('event=missing')) {
            return Promise.resolve(jsonResponse({ items: [], totalBuffered: 5, capacity: 300, droppedTotal: 0, estimatedBytes: 512 }));
          }
          return Promise.resolve(jsonResponse(sampleLogs));
        }
        if (mode === 'slow_then_fast' && url.includes('level=error')) {
          return new Promise<Response>((resolve, reject) => {
            slowHolder.resolve = resolve;
            init?.signal?.addEventListener('abort', () => reject(new DOMException('aborted', 'AbortError')));
          });
        }
        return Promise.resolve(jsonResponse(sampleLogs));
      }
      return Promise.resolve(jsonResponse(sampleTraces));
    });

    const { unmount } = render(<AdminObservabilityPage />);
    await screen.findByText('PostgreSQL');

    // Cold empty state
    fireEvent.click(screen.getByRole('tab', { name: '脱敏日志' }));
    expect(await screen.findByText(/进程内缓冲暂无日志/)).toBeTruthy();

    // Filtered empty state + 清除筛选
    mode = 'filtered_empty';
    fireEvent.change(screen.getByLabelText('按事件名筛选日志'), { target: { value: 'missing' } });
    fireEvent.click(screen.getByRole('button', { name: '筛选' }));
    expect(await screen.findByText('当前筛选条件下无匹配日志记录。')).toBeTruthy();
    fireEvent.click(screen.getAllByRole('button', { name: '清除筛选' })[0]);
    expect(await screen.findByText('assistant retrieval partial')).toBeTruthy();

    // Slow request aborted on tab switch / unmount does not trigger error banner
    mode = 'slow_then_fast';
    fireEvent.change(screen.getByLabelText('日志级别'), { target: { value: 'error' } });
    fireEvent.click(screen.getByRole('button', { name: '筛选' }));
    fireEvent.click(screen.getByRole('tab', { name: '指标与健康' }));
    slowHolder.resolve?.(jsonResponse(sampleLogs));
    expect(screen.queryByRole('alert')).toBeNull();
    unmount();
  });

  it('观测接口返回 403 时触发 AdminGate 隔离并复核 /api/me', async () => {
    let meCalls = 0;
    fetchMock.mockImplementation(async (input) => {
      const url = String(input);
      if (url === '/api/me') {
        meCalls++;
        if (meCalls === 1) {
          return jsonResponse({ user: { id: '1', username: 'red', displayName: 'Red', role: 'admin' } });
        }
        return jsonResponse({ user: { id: '1', username: 'red', displayName: 'Red', role: 'user' } });
      }
      if (url === '/api/admin/observability/overview') {
        return jsonResponse({ error: { code: 'forbidden', message: 'forbidden' } }, 403);
      }
      return jsonResponse({}, 404);
    });

    render(
      <AdminGate onIdentity={vi.fn()} onExit={vi.fn()} onLogin={vi.fn()}>
        {() => <AdminObservabilityPage />}
      </AdminGate>,
    );

    expect(await screen.findByText('管理员权限已变更，无权限访问管理后台')).toBeTruthy();
    expect(meCalls).toBe(2);
  });
});
