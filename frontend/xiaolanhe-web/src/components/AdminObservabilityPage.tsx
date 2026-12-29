import { FormEvent, useCallback, useEffect, useMemo, useRef, useState } from 'react';
import {
  APIError,
  getAdminObservabilityOverview,
  getAdminObservabilityTrace,
  listAdminObservabilityLogs,
  listAdminObservabilityTraces,
  type AdminObservabilityLogFilter,
  type AdminObservabilityLogLevel,
  type AdminObservabilityLogPage,
  type AdminObservabilityOverview,
  type AdminObservabilityTraceDetail,
  type AdminObservabilityTraceFilter,
  type AdminObservabilityTracePage,
  type AdminObservabilityTraceSpan,
  type AdminObservabilityTraceStatus,
} from '../lib/api';
import './AdminObservabilityPage.css';
import AIUsagePanel from './AIUsagePanel';

type ObsTab = 'overview' | 'logs' | 'traces';

const DEP_LABELS: Record<string, string> = {
  postgres: 'PostgreSQL',
  redis: 'Redis',
  lightrag: '知识库 (Graphiti)',
  rocketmq: 'RocketMQ',
};

function isAbortError(err: unknown): boolean {
  return (
    (err instanceof DOMException && err.name === 'AbortError') ||
    (err instanceof Error && err.name === 'AbortError')
  );
}

function formatBeijingTime(iso: string): string {
  if (!iso) return '—';
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return iso;
  try {
    return new Intl.DateTimeFormat('zh-CN', {
      timeZone: 'Asia/Shanghai',
      month: '2-digit',
      day: '2-digit',
      hour: '2-digit',
      minute: '2-digit',
      second: '2-digit',
      hour12: false,
    }).format(date);
  } catch {
    return iso;
  }
}

function formatMiB(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) return '0.0 MiB';
  return `${(bytes / (1024 * 1024)).toFixed(1)} MiB`;
}

function formatKiB(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) return '0 KB';
  return `${Math.max(1, Math.round(bytes / 1024))} KB`;
}

function formatDurationSeconds(sec: number): string {
  if (!Number.isFinite(sec) || sec < 0) return '0s';
  const total = Math.floor(sec);
  const h = Math.floor(total / 3600);
  const m = Math.floor((total % 3600) / 60);
  const s = total % 60;
  if (h > 0) return `${h}h ${m}m`;
  if (m > 0) return `${m}m ${s}s`;
  return `${s}s`;
}

function formatMs(ms: number): string {
  if (!Number.isFinite(ms) || ms < 0) return '0 ms';
  return ms >= 1000 ? `${(ms / 1000).toFixed(2)} s` : `${ms.toFixed(1)} ms`;
}

function shortId(id: string): string {
  if (!id) return '';
  return id.length > 12 ? `${id.slice(0, 12)}…` : id;
}

function computeSpanDepths(spans: AdminObservabilityTraceSpan[]): Map<string, number> {
  const byId = new Map<string, AdminObservabilityTraceSpan>();
  for (const sp of spans) byId.set(sp.spanId, sp);
  const depths = new Map<string, number>();
  const resolve = (id: string, guard = 0): number => {
    if (depths.has(id)) return depths.get(id)!;
    if (guard > 10) return 0;
    const sp = byId.get(id);
    if (!sp || !sp.parentSpanId || !byId.has(sp.parentSpanId)) {
      depths.set(id, 0);
      return 0;
    }
    const d = Math.min(6, resolve(sp.parentSpanId, guard + 1) + 1);
    depths.set(id, d);
    return d;
  };
  for (const sp of spans) resolve(sp.spanId);
  return depths;
}

export default function AdminObservabilityPage() {
  const [activeTab, setActiveTab] = useState<ObsTab>('overview');
  const [refreshTick, setRefreshTick] = useState(0);

  // Overview state
  const [overview, setOverview] = useState<AdminObservabilityOverview | null>(null);
  const [overviewLoading, setOverviewLoading] = useState(false);
  const [overviewError, setOverviewError] = useState<string | null>(null);
  const overviewSeqRef = useRef(0);

  // Logs state (draft vs applied filters)
  const [logLevel, setLogLevel] = useState<AdminObservabilityLogLevel>('all');
  const [logReqId, setLogReqId] = useState('');
  const [logTraceId, setLogTraceId] = useState('');
  const [logEvent, setLogEvent] = useState('');
  const [appliedLogFilter, setAppliedLogFilter] = useState<AdminObservabilityLogFilter>({ level: 'all' });
  const [logPage, setLogPage] = useState<AdminObservabilityLogPage | null>(null);
  const [logsLoading, setLogsLoading] = useState(false);
  const [logsError, setLogsError] = useState<string | null>(null);
  const logsSeqRef = useRef(0);

  // Traces state (draft vs applied filters)
  const [traceStatus, setTraceStatus] = useState<AdminObservabilityTraceStatus>('all');
  const [traceRoute, setTraceRoute] = useState('');
  const [traceReqId, setTraceReqId] = useState('');
  const [traceIdInput, setTraceIdInput] = useState('');
  const [appliedTraceFilter, setAppliedTraceFilter] = useState<AdminObservabilityTraceFilter>({ status: 'all' });
  const [tracePage, setTracePage] = useState<AdminObservabilityTracePage | null>(null);
  const [tracesLoading, setTracesLoading] = useState(false);
  const [tracesError, setTracesError] = useState<string | null>(null);
  const tracesSeqRef = useRef(0);

  // Selected trace detail state (including 404 evicted notice)
  const [selectedTraceId, setSelectedTraceId] = useState<string | null>(null);
  const [traceDetail, setTraceDetail] = useState<AdminObservabilityTraceDetail | null>(null);
  const [traceDetailLoading, setTraceDetailLoading] = useState(false);
  const [traceDetailEvicted, setTraceDetailEvicted] = useState(false);
  const [traceDetailError, setTraceDetailError] = useState<string | null>(null);
  const autoSelectFirstTraceRef = useRef(false);
  const detailSeqRef = useRef(0);

  // Fetch active tab: overview
  useEffect(() => {
    if (activeTab !== 'overview') return;
    const seq = ++overviewSeqRef.current;
    const controller = new AbortController();
    setOverviewLoading(true);
    setOverviewError(null);

    getAdminObservabilityOverview(controller.signal)
      .then((res) => {
        if (seq !== overviewSeqRef.current || controller.signal.aborted) return;
        setOverview(res);
        setOverviewLoading(false);
      })
      .catch((err: unknown) => {
        if (seq !== overviewSeqRef.current || controller.signal.aborted || isAbortError(err)) return;
        setOverview(null);
        setOverviewError(err instanceof Error && err.message ? err.message : '技术指标加载失败，请重试');
        setOverviewLoading(false);
      });

    return () => controller.abort();
  }, [activeTab, refreshTick]);

  // Fetch active tab: logs
  useEffect(() => {
    if (activeTab !== 'logs') return;
    const seq = ++logsSeqRef.current;
    const controller = new AbortController();
    setLogsLoading(true);
    setLogsError(null);

    listAdminObservabilityLogs(appliedLogFilter, controller.signal)
      .then((res) => {
        if (seq !== logsSeqRef.current || controller.signal.aborted) return;
        setLogPage(res);
        setLogsLoading(false);
      })
      .catch((err: unknown) => {
        if (seq !== logsSeqRef.current || controller.signal.aborted || isAbortError(err)) return;
        setLogsError(err instanceof Error && err.message ? err.message : '脱敏日志加载失败，请重试');
        setLogsLoading(false);
      });

    return () => controller.abort();
  }, [activeTab, appliedLogFilter, refreshTick]);

  // Fetch active tab: traces
  useEffect(() => {
    if (activeTab !== 'traces') return;
    const seq = ++tracesSeqRef.current;
    const controller = new AbortController();
    setTracesLoading(true);
    setTracesError(null);

    listAdminObservabilityTraces(appliedTraceFilter, controller.signal)
      .then((res) => {
        if (seq !== tracesSeqRef.current || controller.signal.aborted) return;
        setTracePage(res);
        setTracesLoading(false);
        if (autoSelectFirstTraceRef.current) {
          autoSelectFirstTraceRef.current = false;
          if (res.items.length > 0) {
            setSelectedTraceId(res.items[0].traceId);
          } else if (appliedTraceFilter.requestId || appliedTraceFilter.traceId) {
            setSelectedTraceId(null);
            setTraceDetail(null);
            setTraceDetailEvicted(true);
            setTraceDetailError(null);
          }
        }
      })
      .catch((err: unknown) => {
        if (seq !== tracesSeqRef.current || controller.signal.aborted || isAbortError(err)) return;
        setTracesError(err instanceof Error && err.message ? err.message : '链路列表加载失败，请重试');
        setTracesLoading(false);
      });

    return () => controller.abort();
  }, [activeTab, appliedTraceFilter, refreshTick]);

  // Fetch selected trace detail
  useEffect(() => {
    if (activeTab !== 'traces' || !selectedTraceId) return;
    const seq = ++detailSeqRef.current;
    const controller = new AbortController();
    setTraceDetailLoading(true);
    setTraceDetailEvicted(false);
    setTraceDetailError(null);

    getAdminObservabilityTrace(selectedTraceId, controller.signal)
      .then((res) => {
        if (seq !== detailSeqRef.current || controller.signal.aborted) return;
        setTraceDetail(res);
        setTraceDetailLoading(false);
      })
      .catch((err: unknown) => {
        if (seq !== detailSeqRef.current || controller.signal.aborted || isAbortError(err)) return;
        setTraceDetail(null);
        setTraceDetailLoading(false);
        if (err instanceof APIError && err.status === 404) {
          setTraceDetailEvicted(true);
        } else {
          setTraceDetailError(err instanceof Error && err.message ? err.message : '链路详情加载失败，请重试');
        }
      });

    return () => controller.abort();
  }, [activeTab, selectedTraceId, refreshTick]);

  const hasActiveLogFilter = Boolean(
    (appliedLogFilter.level && appliedLogFilter.level !== 'all') ||
      appliedLogFilter.requestId ||
      appliedLogFilter.traceId ||
      appliedLogFilter.event,
  );

  const hasActiveTraceFilter = Boolean(
    (appliedTraceFilter.status && appliedTraceFilter.status !== 'all') ||
      appliedTraceFilter.route ||
      appliedTraceFilter.requestId ||
      appliedTraceFilter.traceId,
  );

  const handleLogFilterSubmit = (e: FormEvent) => {
    e.preventDefault();
    setAppliedLogFilter({
      level: logLevel,
      requestId: logReqId.trim() || undefined,
      traceId: logTraceId.trim() || undefined,
      event: logEvent.trim() || undefined,
    });
  };

  const clearLogFilters = useCallback(() => {
    setLogLevel('all');
    setLogReqId('');
    setLogTraceId('');
    setLogEvent('');
    setAppliedLogFilter({ level: 'all' });
  }, []);

  const handleTraceFilterSubmit = (e: FormEvent) => {
    e.preventDefault();
    setTraceDetailEvicted(false);
    setSelectedTraceId(null);
    setTraceDetail(null);
    setAppliedTraceFilter({
      status: traceStatus,
      route: traceRoute.trim() || undefined,
      requestId: traceReqId.trim() || undefined,
      traceId: traceIdInput.trim() || undefined,
    });
  };

  const clearTraceFilters = useCallback(() => {
    setTraceStatus('all');
    setTraceRoute('');
    setTraceReqId('');
    setTraceIdInput('');
    setSelectedTraceId(null);
    setTraceDetail(null);
    setTraceDetailEvicted(false);
    setTraceDetailError(null);
    autoSelectFirstTraceRef.current = false;
    setAppliedTraceFilter({ status: 'all' });
  }, []);

  const jumpToTraceByTraceId = useCallback((traceId: string) => {
    const clean = traceId.trim();
    if (!clean) return;
    setTraceStatus('all');
    setTraceRoute('');
    setTraceReqId('');
    setTraceIdInput(clean);
    setAppliedTraceFilter({ status: 'all', traceId: clean });
    autoSelectFirstTraceRef.current = false;
    setTraceDetail(null);
    setTraceDetailEvicted(false);
    setTraceDetailError(null);
    setSelectedTraceId(clean);
    setActiveTab('traces');
  }, []);

  const jumpToTraceByRequestId = useCallback((requestId: string) => {
    const clean = requestId.trim();
    if (!clean) return;
    setTraceStatus('all');
    setTraceRoute('');
    setTraceIdInput('');
    setTraceReqId(clean);
    setSelectedTraceId(null);
    setTraceDetail(null);
    setTraceDetailEvicted(false);
    setTraceDetailError(null);
    autoSelectFirstTraceRef.current = true;
    setAppliedTraceFilter({ status: 'all', requestId: clean });
    setActiveTab('traces');
  }, []);

  const jumpToLogsForTrace = useCallback((traceId?: string, requestId?: string) => {
    const cleanTrace = (traceId ?? '').trim();
    const cleanReq = (requestId ?? '').trim();
    setLogLevel('all');
    setLogEvent('');
    if (cleanTrace) {
      setLogTraceId(cleanTrace);
      setLogReqId('');
      setAppliedLogFilter({ level: 'all', traceId: cleanTrace });
    } else if (cleanReq) {
      setLogTraceId('');
      setLogReqId(cleanReq);
      setAppliedLogFilter({ level: 'all', requestId: cleanReq });
    }
    setActiveTab('logs');
  }, []);

  const spanDepths = useMemo(
    () => (traceDetail ? computeSpanDepths(traceDetail.spans) : new Map<string, number>()),
    [traceDetail],
  );

  const traceBounds = useMemo(() => {
    if (!traceDetail || traceDetail.spans.length === 0) return { startMs: 0, totalMs: 1 };
    const startMs = Date.parse(traceDetail.startTime) || Date.parse(traceDetail.spans[0].startTime) || 0;
    const totalMs = Math.max(traceDetail.durationMs, 0.1);
    return { startMs, totalMs };
  }, [traceDetail]);

  const errorRatePct = useMemo(() => {
    if (!overview || overview.http.totalRequests === 0) return '0.0%';
    return `${((overview.http.status5xx / overview.http.totalRequests) * 100).toFixed(2)}%`;
  }, [overview]);

  return (
    <div className="xlh-obs">
      <div className="xlh-obs-banner">
        <div className="xlh-obs-banner-meta">
          <span className="xlh-obs-pill is-info">进程内实时缓冲 · 重启清空 · 已集中脱敏</span>
          {overview && (
            <span className={`xlh-obs-pill${overview.buffers.otelExportEnabled ? ' is-ok' : ''}`}>
              外部 OTLP：{overview.buffers.otelExportEnabled ? '已开启' : '未开启'}
            </span>
          )}
        </div>
        <button
          type="button"
          className="xlh-obs-refresh-btn"
          onClick={() => setRefreshTick((n) => n + 1)}
        >
          刷新
        </button>
      </div>

      <div className="xlh-obs-tabs" role="tablist" aria-label="系统观测视图">
        {(
          [
            { key: 'overview', label: '指标与健康' },
            { key: 'logs', label: '脱敏日志' },
            { key: 'traces', label: '链路追踪' },
          ] as { key: ObsTab; label: string }[]
        ).map((tab) => (
          <button
            key={tab.key}
            type="button"
            role="tab"
            aria-selected={activeTab === tab.key}
            className={`xlh-obs-tab${activeTab === tab.key ? ' is-active' : ''}`}
            onClick={() => setActiveTab(tab.key)}
          >
            {tab.label}
          </button>
        ))}
      </div>

      {activeTab === 'overview' && (
        <section className="xlh-obs-section" role="tabpanel" aria-label="指标与健康">
          {overviewError ? (
            <div className="xlh-obs-alert" role="alert">
              <p>技术指标加载失败：{overviewError}</p>
              <button
                type="button"
                className="xlh-admin-primary-btn"
                onClick={() => setRefreshTick((n) => n + 1)}
              >
                重试
              </button>
            </div>
          ) : overviewLoading && !overview ? (
            <div className="xlh-obs-loading" aria-busy="true">
              正在加载技术指标与依赖健康…
            </div>
          ) : overview ? (
            <>
              <div className="xlh-obs-block">
                <div className="xlh-obs-block-head">
                  <h2>依赖健康</h2>
                  <span className="xlh-obs-sub">探针 10 秒短缓存 · 快照生成于 {formatBeijingTime(overview.generatedAt)}</span>
                </div>
                <div className="xlh-obs-dep-grid">
                  {overview.dependencies.map((dep) => (
                    <article key={dep.name} className="xlh-obs-dep-card">
                      <div className="xlh-obs-dep-top">
                        <strong>{DEP_LABELS[dep.name] ?? dep.name}</strong>
                        <span className={`xlh-obs-status ${dep.status === 'ok' ? 'is-ok' : 'is-err'}`}>
                          {dep.status === 'ok' ? '正常' : '异常'}
                        </span>
                      </div>
                      <div className="xlh-obs-dep-meta">
                        <span>耗时 {formatMs(dep.latencyMs)}</span>
                        <span>探测 {formatBeijingTime(dep.checkedAt)}</span>
                      </div>
                      {dep.errorClass && (
                        <div className="xlh-obs-dep-err">错误分类：{dep.errorClass}</div>
                      )}
                    </article>
                  ))}
                </div>
              </div>

              <AIUsagePanel overview={overview} since={formatBeijingTime(overview.aiUsage?.since ?? '')} />

              <div className="xlh-obs-block">
                <div className="xlh-obs-block-head">
                  <h2>六大核心观测域</h2>
                </div>
                <div className="xlh-obs-kpi-grid">
                  <article className="xlh-obs-kpi">
                    <span className="xlh-obs-kpi-label">HTTP 请求</span>
                    <strong>{overview.http.totalRequests}</strong>
                    <span className="xlh-obs-kpi-hint">
                      5xx {overview.http.status5xx}（{errorRatePct}）· 4xx {overview.http.status4xx} · P95 {formatMs(overview.http.p95LatencyMs)}
                    </span>
                  </article>
                  <article className="xlh-obs-kpi">
                    <span className="xlh-obs-kpi-label">PostgreSQL 连接池</span>
                    <strong>
                      {overview.postgres.acquiredConnections} / {overview.postgres.maxConnections}
                    </strong>
                    <span className="xlh-obs-kpi-hint">
                      总连接 {overview.postgres.totalConnections} · 空闲 {overview.postgres.idleConnections} · 等待 {overview.postgres.emptyAcquireCount} 次 · 已迁移 {overview.postgres.appliedMigrations}
                    </span>
                  </article>
                  <article className="xlh-obs-kpi">
                    <span className="xlh-obs-kpi-label">Redis 连接池</span>
                    <strong>{overview.redis.totalConns} 连接</strong>
                    <span className="xlh-obs-kpi-hint">
                      空闲 {overview.redis.idleConns} · 命中 {overview.redis.hits} · 超时 {overview.redis.timeouts}
                    </span>
                  </article>
                  <article className="xlh-obs-kpi">
                    <span className="xlh-obs-kpi-label">知识库 (Graphiti)</span>
                    <strong>{overview.lightrag.queriesTotal} 次检索</strong>
                    <span className="xlh-obs-kpi-hint">
                      请求 {overview.lightrag.totalRequests}（错 {overview.lightrag.errorRequests}）· 检索 P95 {formatMs(overview.lightrag.queryP95Ms)}
                    </span>
                  </article>
                  <article className="xlh-obs-kpi">
                    <span className="xlh-obs-kpi-label">助手与模型</span>
                    <strong>{overview.assistant.totalRuns} 次运行</strong>
                    <span className="xlh-obs-kpi-hint">
                      TTFT P50 {formatMs(overview.assistant.ttftP50Ms)} / P95 {formatMs(overview.assistant.ttftP95Ms)} · 降级 {overview.assistant.fallbacksTotal} · Token {overview.model.totalTokens}
                    </span>
                  </article>
                  <article className="xlh-obs-kpi">
                    <span className="xlh-obs-kpi-label">Go 运行态与缓冲</span>
                    <strong>{formatMiB(overview.runtime.heapAllocBytes)}</strong>
                    <span className="xlh-obs-kpi-hint">
                      Goroutines {overview.runtime.goroutines} · 运行 {formatDurationSeconds(overview.runtime.uptimeSeconds)} · 日志 {overview.buffers.logsBuffered}/{overview.buffers.logsCapacity}（淘汰 {overview.buffers.logsDropped}）· 链路 {overview.buffers.tracesBuffered}/{overview.buffers.tracesCapacity}（淘汰 {overview.buffers.tracesDropped}）
                    </span>
                  </article>
                </div>
              </div>

              <div className="xlh-obs-block">
                <div className="xlh-obs-block-head">
                  <h2>HTTP 路由聚合</h2>
                  <span className="xlh-obs-sub">已按低基数模板归一化</span>
                </div>
                {overview.http.routes.length === 0 ? (
                  <p className="xlh-obs-empty">暂无 HTTP 业务路由统计，待请求到达后点击刷新查看。</p>
                ) : (
                  <div className="xlh-obs-table-wrap">
                    <table className="xlh-obs-table">
                      <thead>
                        <tr>
                          <th scope="col">方法</th>
                          <th scope="col">路由模板</th>
                          <th scope="col">总量</th>
                          <th scope="col">2xx</th>
                          <th scope="col">4xx</th>
                          <th scope="col">5xx</th>
                          <th scope="col">P95 耗时</th>
                        </tr>
                      </thead>
                      <tbody>
                        {overview.http.routes.map((rt) => (
                          <tr key={`${rt.method}-${rt.route}`}>
                            <td><code>{rt.method}</code></td>
                            <td><code>{rt.route}</code></td>
                            <td>{rt.total}</td>
                            <td>{rt.status2xx}</td>
                            <td>{rt.status4xx}</td>
                            <td>{rt.status5xx}</td>
                            <td>{formatMs(rt.p95LatencyMs)}</td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                )}
              </div>
            </>
          ) : null}
        </section>
      )}

      {activeTab === 'logs' && (
        <section className="xlh-obs-section" role="tabpanel" aria-label="脱敏日志">
          <form className="xlh-obs-filter-bar" onSubmit={handleLogFilterSubmit}>
            <label className="xlh-obs-field">
              <span>级别</span>
              <select
                aria-label="日志级别"
                value={logLevel}
                onChange={(e) => setLogLevel(e.target.value as AdminObservabilityLogLevel)}
              >
                <option value="all">全部级别</option>
                <option value="info">INFO 及以上</option>
                <option value="warn">WARN 及以上</option>
                <option value="error">仅 ERROR</option>
              </select>
            </label>
            <label className="xlh-obs-field">
              <span>Request ID</span>
              <input
                type="text"
                aria-label="按 Request ID 筛选日志"
                placeholder="输入 request_id"
                value={logReqId}
                onChange={(e) => setLogReqId(e.target.value)}
              />
            </label>
            <label className="xlh-obs-field">
              <span>Trace ID</span>
              <input
                type="text"
                aria-label="按 Trace ID 筛选日志"
                placeholder="输入 trace_id"
                value={logTraceId}
                onChange={(e) => setLogTraceId(e.target.value)}
              />
            </label>
            <label className="xlh-obs-field">
              <span>Event</span>
              <input
                type="text"
                aria-label="按事件名筛选日志"
                placeholder="如 assistant.run"
                value={logEvent}
                onChange={(e) => setLogEvent(e.target.value)}
              />
            </label>
            <div className="xlh-obs-filter-actions">
              <button type="submit" className="xlh-admin-primary-btn">
                筛选
              </button>
              <button type="button" className="xlh-obs-secondary-btn" onClick={clearLogFilters}>
                清除筛选
              </button>
            </div>
          </form>

          {logPage && (
            <div className="xlh-obs-buffer-line">
              <span>
                已缓冲 {logPage.totalBuffered} / {logPage.capacity} 条 · 累计淘汰 {logPage.droppedTotal} 条 · 估算占用 {formatKiB(logPage.estimatedBytes)}
              </span>
            </div>
          )}

          {logsError ? (
            <div className="xlh-obs-alert" role="alert">
              <p>脱敏日志加载失败：{logsError}</p>
              <button
                type="button"
                className="xlh-admin-primary-btn"
                onClick={() => setRefreshTick((n) => n + 1)}
              >
                重试
              </button>
            </div>
          ) : logsLoading && !logPage ? (
            <div className="xlh-obs-loading" aria-busy="true">
              正在加载脱敏日志…
            </div>
          ) : logPage && logPage.totalBuffered === 0 ? (
            <div className="xlh-obs-empty-box">
              <p>进程内缓冲暂无日志（服务重启会清空缓冲），待业务请求到达后可点击刷新查看。</p>
            </div>
          ) : logPage && logPage.items.length === 0 ? (
            <div className="xlh-obs-empty-box">
              <p>当前筛选条件下无匹配日志记录。</p>
              {hasActiveLogFilter && (
                <button type="button" className="xlh-obs-secondary-btn" onClick={clearLogFilters}>
                  清除筛选
                </button>
              )}
            </div>
          ) : logPage ? (
            <div className="xlh-obs-log-list">
              {logPage.items.map((item) => (
                <article key={item.seq} className="xlh-obs-log-item">
                  <div className="xlh-obs-log-head">
                    <span className={`xlh-obs-level is-${item.level.toLowerCase()}`}>{item.level}</span>
                    <span className="xlh-obs-time">{formatBeijingTime(item.timestamp)}</span>
                    {item.event && <code className="xlh-obs-event">{item.event}</code>}
                    <div className="xlh-obs-id-chips">
                      {item.traceId && (
                        <button
                          type="button"
                          className="xlh-obs-id-btn"
                          title={`定位链路 ${item.traceId}`}
                          onClick={() => jumpToTraceByTraceId(item.traceId!)}
                        >
                          trace: {shortId(item.traceId)}
                        </button>
                      )}
                      {item.requestId && (
                        <button
                          type="button"
                          className="xlh-obs-id-btn"
                          title={`按 Request ID 查看链路 ${item.requestId}`}
                          onClick={() => jumpToTraceByRequestId(item.requestId!)}
                        >
                          req: {shortId(item.requestId)}
                        </button>
                      )}
                    </div>
                  </div>
                  <p className="xlh-obs-log-msg">{item.message}</p>
                  {item.attrs && Object.keys(item.attrs).length > 0 && (
                    <div className="xlh-obs-attr-list">
                      {Object.entries(item.attrs).map(([k, v]) => (
                        <span key={k} className="xlh-obs-attr">
                          <strong>{k}</strong>={v}
                        </span>
                      ))}
                    </div>
                  )}
                </article>
              ))}
            </div>
          ) : null}
        </section>
      )}

      {activeTab === 'traces' && (
        <section className="xlh-obs-section" role="tabpanel" aria-label="链路追踪">
          <form className="xlh-obs-filter-bar" onSubmit={handleTraceFilterSubmit}>
            <label className="xlh-obs-field">
              <span>状态</span>
              <select
                aria-label="链路状态"
                value={traceStatus}
                onChange={(e) => setTraceStatus(e.target.value as AdminObservabilityTraceStatus)}
              >
                <option value="all">全部状态</option>
                <option value="ok">仅正常</option>
                <option value="error">仅异常</option>
              </select>
            </label>
            <label className="xlh-obs-field">
              <span>路由模板</span>
              <input
                type="text"
                aria-label="按路由模板筛选链路"
                placeholder="如 /api/chat/stream"
                value={traceRoute}
                onChange={(e) => setTraceRoute(e.target.value)}
              />
            </label>
            <label className="xlh-obs-field">
              <span>Request ID</span>
              <input
                type="text"
                aria-label="按 Request ID 筛选链路"
                placeholder="输入 request_id"
                value={traceReqId}
                onChange={(e) => setTraceReqId(e.target.value)}
              />
            </label>
            <label className="xlh-obs-field">
              <span>Trace ID</span>
              <input
                type="text"
                aria-label="按 Trace ID 筛选链路"
                placeholder="输入 trace_id"
                value={traceIdInput}
                onChange={(e) => setTraceIdInput(e.target.value)}
              />
            </label>
            <div className="xlh-obs-filter-actions">
              <button type="submit" className="xlh-admin-primary-btn">
                筛选
              </button>
              <button type="button" className="xlh-obs-secondary-btn" onClick={clearTraceFilters}>
                清除筛选
              </button>
            </div>
          </form>

          {tracePage && (
            <div className="xlh-obs-buffer-line">
              <span>
                已缓冲 {tracePage.totalBuffered} / {tracePage.capacity} 条 · 在途 {tracePage.inflightCount} · 累计淘汰 {tracePage.droppedTotal} 条 · 估算占用 {formatKiB(tracePage.estimatedBytes)}
              </span>
            </div>
          )}

          {traceDetailEvicted && (
            <div className="xlh-obs-evicted" role="status">
              <p>该链路已从最近 100 条进程内缓冲淘汰或未纳入采样（观测接口与静态资源不进入链路缓冲）。</p>
              <button type="button" className="xlh-obs-secondary-btn" onClick={clearTraceFilters}>
                返回最新链路
              </button>
            </div>
          )}

          {traceDetailError && (
            <div className="xlh-obs-alert" role="alert">
              <p>链路详情加载失败：{traceDetailError}</p>
              <button
                type="button"
                className="xlh-admin-primary-btn"
                onClick={() => setRefreshTick((n) => n + 1)}
              >
                重试
              </button>
            </div>
          )}

          {traceDetailLoading && (
            <div className="xlh-obs-loading" aria-busy="true">
              正在加载链路瀑布图…
            </div>
          )}

          {traceDetail && !traceDetailLoading && (
            <div className="xlh-obs-waterfall-card">
              <div className="xlh-obs-waterfall-head">
                <div>
                  <h3>{traceDetail.rootName}</h3>
                  <div className="xlh-obs-waterfall-meta">
                    <span className={`xlh-obs-status ${traceDetail.status === 'ok' ? 'is-ok' : 'is-err'}`}>
                      {traceDetail.status === 'ok' ? '正常' : '异常'}
                    </span>
                    {traceDetail.httpStatus ? <span>HTTP {traceDetail.httpStatus}</span> : null}
                    <span>总耗时 {formatMs(traceDetail.durationMs)}</span>
                    <span>Span {traceDetail.spanCount}</span>
                    {traceDetail.truncatedSpans > 0 && (
                      <span className="xlh-obs-warn-pill">已截断 {traceDetail.truncatedSpans} 个子 Span</span>
                    )}
                  </div>
                  <div className="xlh-obs-waterfall-ids">
                    <code>trace_id: {traceDetail.traceId}</code>
                    {traceDetail.requestId && <code>request_id: {traceDetail.requestId}</code>}
                  </div>
                </div>
                <div className="xlh-obs-waterfall-actions">
                  <button
                    type="button"
                    className="xlh-admin-primary-btn"
                    onClick={() => jumpToLogsForTrace(traceDetail.traceId, traceDetail.requestId)}
                  >
                    查看关联日志
                  </button>
                  {traceDetail.requestId && (
                    <button
                      type="button"
                      className="xlh-obs-secondary-btn"
                      onClick={() => jumpToLogsForTrace('', traceDetail.requestId)}
                    >
                      按 Request ID 查日志
                    </button>
                  )}
                </div>
              </div>

              <div className="xlh-obs-waterfall-list">
                {traceDetail.spans.map((sp) => {
                  const depth = spanDepths.get(sp.spanId) ?? 0;
                  const spStart = Date.parse(sp.startTime) || traceBounds.startMs;
                  const offsetMs = Math.max(0, spStart - traceBounds.startMs);
                  const leftPct = Math.min(96, (offsetMs / traceBounds.totalMs) * 100);
                  const widthPct = Math.max(2, Math.min(100 - leftPct, (sp.durationMs / traceBounds.totalMs) * 100));
                  return (
                    <div key={sp.spanId} className="xlh-obs-span-row">
                      <div className="xlh-obs-span-label" style={{ paddingLeft: `${depth * 14}px` }}>
                        <span className={`xlh-obs-span-dot ${sp.status === 'ok' ? 'is-ok' : 'is-err'}`} />
                        <span className="xlh-obs-span-name" title={sp.name}>{sp.name}</span>
                        {sp.errorClass && <span className="xlh-obs-err-chip">{sp.errorClass}</span>}
                      </div>
                      <div className="xlh-obs-span-bar-col">
                        <div className="xlh-obs-span-track">
                          <div
                            className={`xlh-obs-span-bar ${sp.status === 'ok' ? 'is-ok' : 'is-err'}`}
                            style={{ left: `${leftPct}%`, width: `${widthPct}%` }}
                          />
                        </div>
                        <span className="xlh-obs-span-dur">{formatMs(sp.durationMs)}</span>
                      </div>
                      {sp.attrs && Object.keys(sp.attrs).length > 0 && (
                        <div className="xlh-obs-span-attrs" style={{ paddingLeft: `${depth * 14}px` }}>
                          {Object.entries(sp.attrs).map(([k, v]) => (
                            <span key={k} className="xlh-obs-attr">
                              <strong>{k}</strong>={v}
                            </span>
                          ))}
                        </div>
                      )}
                    </div>
                  );
                })}
              </div>
            </div>
          )}

          {tracesError ? (
            <div className="xlh-obs-alert" role="alert">
              <p>链路列表加载失败：{tracesError}</p>
              <button
                type="button"
                className="xlh-admin-primary-btn"
                onClick={() => setRefreshTick((n) => n + 1)}
              >
                重试
              </button>
            </div>
          ) : tracesLoading && !tracePage ? (
            <div className="xlh-obs-loading" aria-busy="true">
              正在加载链路列表…
            </div>
          ) : tracePage && tracePage.totalBuffered === 0 ? (
            <div className="xlh-obs-empty-box">
              <p>进程内缓冲暂无链路记录（重启会清空缓冲），待业务 API 请求到达后可点击刷新查看。</p>
            </div>
          ) : tracePage && tracePage.items.length === 0 ? (
            !traceDetailEvicted ? (
              <div className="xlh-obs-empty-box">
                <p>当前筛选条件下无匹配链路记录。</p>
                {hasActiveTraceFilter && (
                  <button type="button" className="xlh-obs-secondary-btn" onClick={clearTraceFilters}>
                    清除筛选
                  </button>
                )}
              </div>
            ) : null
          ) : tracePage ? (
            <div className="xlh-obs-table-wrap">
              <table className="xlh-obs-table">
                <thead>
                  <tr>
                    <th scope="col">时间</th>
                    <th scope="col">入口路由</th>
                    <th scope="col">状态</th>
                    <th scope="col">耗时</th>
                    <th scope="col">Span</th>
                    <th scope="col">Trace / Request ID</th>
                  </tr>
                </thead>
                <tbody>
                  {tracePage.items.map((tr) => (
                    <tr
                      key={tr.traceId}
                      className={selectedTraceId === tr.traceId ? 'is-selected' : undefined}
                    >
                      <td>{formatBeijingTime(tr.startTime)}</td>
                      <td>
                        <button
                          type="button"
                          className="xlh-obs-link-btn"
                          onClick={() => setSelectedTraceId(tr.traceId)}
                        >
                          {tr.rootName}
                        </button>
                      </td>
                      <td>
                        <span className={`xlh-obs-status ${tr.status === 'ok' ? 'is-ok' : 'is-err'}`}>
                          {tr.httpStatus ? `${tr.httpStatus}` : tr.status}
                        </span>
                      </td>
                      <td>{formatMs(tr.durationMs)}</td>
                      <td>
                        {tr.spanCount}
                        {tr.truncatedSpans > 0 ? ` (+${tr.truncatedSpans}截断)` : ''}
                      </td>
                      <td>
                        <code className="xlh-obs-code-sm">{shortId(tr.traceId)}</code>
                        {tr.requestId ? (
                          <code className="xlh-obs-code-sm"> / {shortId(tr.requestId)}</code>
                        ) : null}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          ) : null}
        </section>
      )}
    </div>
  );
}
