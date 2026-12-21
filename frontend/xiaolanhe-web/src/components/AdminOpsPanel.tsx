import { useEffect, useRef, useState } from 'react';
import {
  getAdminOpsOverview,
  type AdminOpsAssistantStats,
  type AdminOpsOverview,
  type AdminOpsWindow,
} from '../lib/api';

const WINDOW_OPTIONS: { key: AdminOpsWindow; label: string }[] = [
  { key: 'today', label: '今日' },
  { key: '7d', label: '近 7 天' },
  { key: '30d', label: '近 30 天' },
];

function formatPercent(rate: number | null): string {
  if (rate === null || !Number.isFinite(rate)) return '—';
  return `${(rate * 100).toFixed(1)}%`;
}

function formatAssistantPrimary(stats: AdminOpsAssistantStats): string {
  switch (stats.coverage) {
    case 'no_samples':
      return '无样本';
    case 'uncollected':
      return '未采集';
    case 'partial':
    case 'complete':
      return formatPercent(stats.degradedRate);
  }
}

function formatAssistantHint(stats: AdminOpsAssistantStats): string {
  switch (stats.coverage) {
    case 'no_samples':
      return '已完成 0 次问答';
    case 'uncollected':
      return `已完成 ${stats.totalAnswers} 次（历史未采集降级字段）`;
    case 'partial':
      return `已采集 ${stats.trackedAnswers} 条中降级 ${stats.degradedAnswers} 条，另 ${stats.untrackedAnswers} 条未采集`;
    case 'complete':
      return `已完成 ${stats.totalAnswers} 次，其中降级 ${stats.degradedAnswers} 次`;
  }
}

function formatDayDegradation(stats: AdminOpsAssistantStats): string {
  switch (stats.coverage) {
    case 'no_samples':
      return '无样本';
    case 'uncollected':
      return '未采集';
    case 'partial':
      return `${formatPercent(stats.degradedRate)}（部分采集）`;
    case 'complete':
      return formatPercent(stats.degradedRate);
  }
}

function isAbortError(err: unknown): boolean {
  return (
    (err instanceof DOMException && err.name === 'AbortError') ||
    (err instanceof Error && err.name === 'AbortError')
  );
}

export default function AdminOpsPanel() {
  const [activeWindow, setActiveWindow] = useState<AdminOpsWindow>('7d');
  const [data, setData] = useState<AdminOpsOverview | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [reloadTick, setReloadTick] = useState(0);
  const reqSeqRef = useRef(0);

  useEffect(() => {
    const seq = ++reqSeqRef.current;
    const controller = new AbortController();
    setLoading(true);
    setError(null);

    getAdminOpsOverview(activeWindow, controller.signal)
      .then((result) => {
        if (seq !== reqSeqRef.current || controller.signal.aborted) return;
        setData(result);
        setLoading(false);
      })
      .catch((err: unknown) => {
        if (seq !== reqSeqRef.current || controller.signal.aborted || isAbortError(err)) return;
        const message = err instanceof Error && err.message ? err.message : '运营数据加载失败，请稍后重试';
        setError(message);
        setLoading(false);
      });

    return () => {
      controller.abort();
    };
  }, [activeWindow, reloadTick]);

  const activeData = data && data.window === activeWindow ? data : null;
  const rows = activeData ? [...activeData.days].reverse() : [];

  return (
    <section className="xlh-ops-panel" aria-labelledby="xlh-ops-heading">
      <div className="xlh-ops-header">
        <div className="xlh-ops-title-group">
          <h2 id="xlh-ops-heading">运营概览</h2>
          <p className="xlh-ops-note">
            统计口径：北京时间自然日历史创建口径（删帖或隐藏不回改历史）；助手降级率仅统计已完成落库回答，不含上游中断失败。
          </p>
        </div>
        <div className="xlh-ops-windows" role="group" aria-label="统计时间窗口">
          {WINDOW_OPTIONS.map((opt) => (
            <button
              key={opt.key}
              type="button"
              className={`xlh-ops-window-btn${activeWindow === opt.key ? ' is-active' : ''}`}
              aria-pressed={activeWindow === opt.key}
              onClick={() => {
                if (opt.key !== activeWindow) {
                  setActiveWindow(opt.key);
                }
              }}
            >
              {opt.label}
            </button>
          ))}
        </div>
      </div>

      {error ? (
        <div className="xlh-ops-error" role="alert">
          <p>运营数据加载失败：{error}</p>
          <button
            type="button"
            className="xlh-admin-primary-btn"
            onClick={() => setReloadTick((n) => n + 1)}
          >
            重试
          </button>
        </div>
      ) : loading && !activeData ? (
        <div className="xlh-ops-skeleton" aria-busy="true" aria-label="正在加载运营数据">
          <div className="xlh-ops-kpi-grid">
            {Array.from({ length: 5 }).map((_, i) => (
              <div key={i} className="xlh-ops-kpi-card is-skeleton" />
            ))}
          </div>
          <div className="xlh-ops-table-skeleton" />
        </div>
      ) : activeData ? (
        <>
          <div className="xlh-ops-kpi-grid">
            <article className="xlh-ops-kpi-card">
              <span className="xlh-ops-kpi-label">新增用户</span>
              <strong className="xlh-ops-kpi-value">{activeData.summary.newUsers}</strong>
              <span className="xlh-ops-kpi-hint">北京时间历史创建口径</span>
            </article>
            <article className="xlh-ops-kpi-card">
              <span className="xlh-ops-kpi-label">发帖数</span>
              <strong className="xlh-ops-kpi-value">{activeData.summary.postsCreated}</strong>
              <span className="xlh-ops-kpi-hint">当前公开总数 {activeData.stock.publishedPosts}</span>
            </article>
            <article className="xlh-ops-kpi-card">
              <span className="xlh-ops-kpi-label">独立发帖人数</span>
              <strong className="xlh-ops-kpi-value">{activeData.summary.uniquePostAuthors}</strong>
              <span className="xlh-ops-kpi-hint">窗口内去重发帖账号</span>
            </article>
            <article className="xlh-ops-kpi-card">
              <span className="xlh-ops-kpi-label">评论量</span>
              <strong className="xlh-ops-kpi-value">{activeData.summary.commentsCreated}</strong>
              <span className="xlh-ops-kpi-hint">当前公开总数 {activeData.stock.publishedComments}</span>
            </article>
            <article className="xlh-ops-kpi-card">
              <span className="xlh-ops-kpi-label">助手降级率</span>
              <strong className="xlh-ops-kpi-value">
                {formatAssistantPrimary(activeData.summary.assistant)}
              </strong>
              <span className="xlh-ops-kpi-hint">
                {formatAssistantHint(activeData.summary.assistant)}
              </span>
            </article>
          </div>

          <div className="xlh-ops-table-wrap">
            <table className="xlh-ops-table">
              <thead>
                <tr>
                  <th scope="col">日期（北京时间）</th>
                  <th scope="col">新增用户</th>
                  <th scope="col">发帖数</th>
                  <th scope="col">发帖人数</th>
                  <th scope="col">评论量</th>
                  <th scope="col">助手问答</th>
                  <th scope="col">助手降级率</th>
                </tr>
              </thead>
              <tbody>
                {rows.map((day) => (
                  <tr key={day.date}>
                    <td>{day.date}</td>
                    <td>{day.newUsers}</td>
                    <td>{day.postsCreated}</td>
                    <td>{day.uniquePostAuthors}</td>
                    <td>{day.commentsCreated}</td>
                    <td>{day.assistant.totalAnswers}</td>
                    <td>{formatDayDegradation(day.assistant)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </>
      ) : null}
    </section>
  );
}
