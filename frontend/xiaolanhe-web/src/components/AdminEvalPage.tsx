import { useCallback, useEffect, useState } from 'react';
import {
  APIError,
  compareAdminEvalRuns,
  createAdminEvalCase,
  deleteAdminEvalCase,
  getAdminEvalRun,
  listAdminEvalBadcases,
  listAdminEvalCases,
  listAdminEvalRuns,
  promoteAdminEvalBadcase,
  runAdminEvalLive,
  runAdminEvalOffline,
  type AdminEvalBadcaseItem,
  type AdminEvalBadcaseKind,
  type AdminEvalBadcaseList,
  type AdminEvalBadcaseWindow,
  type AdminEvalCase,
  type AdminEvalCaseType,
  type AdminEvalComparison,
  type AdminEvalRun,
} from '../lib/api';
import './AdminEvalPage.css';

type EvalTab = 'offline' | 'badcases' | 'live' | 'history';

const CASE_TYPE_LABELS: Record<AdminEvalCaseType, string> = {
  assistant_e2e: '端到端回答',
  kb_recall: '知识库召回',
  web_extract: '网页与摘录提取',
  preference_extract: '偏好提取',
};

const REASON_LABELS: Record<string, string> = {
  inaccurate: '信息不准确',
  missing_source: '缺少来源',
  bad_format: '排版混乱',
  off_topic: '答非所问',
  unspecified: '未填原因',
};

function formatPercent(val: number | null | undefined): string {
  if (val === null || val === undefined || Number.isNaN(val)) return '—';
  return `${(val * 100).toFixed(1)}%`;
}

function parseKeywords(raw: string): string[] {
  return raw
    .split(/[,，\n]/)
    .map((s) => s.trim())
    .filter(Boolean);
}

function friendlyErrorMessage(err: unknown, fallback: string): string {
  if (err instanceof APIError && (err.status === 409 || err.code === 'live_eval_busy')) {
    return '已有正在执行的真模型实测任务，请稍候完成后再试（单进程单活保护）。';
  }
  if (err instanceof Error && err.message) {
    if (err.message.includes('live_eval_busy') || err.message.includes('currently running') || err.message.includes('409')) {
      return '已有正在执行的真模型实测任务，请稍候完成后再试（单进程单活保护）。';
    }
    return err.message;
  }
  return fallback;
}

export default function AdminEvalPage() {
  const [tab, setTab] = useState<EvalTab>('offline');
  const [notice, setNotice] = useState<string>('');
  const [error, setError] = useState<string>('');

  // Tab 1: Offline Suite
  const [offlineRunning, setOfflineRunning] = useState(false);
  const [offlineLabel, setOfflineLabel] = useState('');
  const [latestOfflineRun, setLatestOfflineRun] = useState<AdminEvalRun | null>(null);

  // Tab 2: Online Badcases
  const [badcaseWindow, setBadcaseWindow] = useState<AdminEvalBadcaseWindow>('7d');
  const [badcaseKind, setBadcaseKind] = useState<AdminEvalBadcaseKind>('all');
  const [badcases, setBadcases] = useState<AdminEvalBadcaseList | null>(null);
  const [badcasesLoading, setBadcasesLoading] = useState(false);
  const [promotingRef, setPromotingRef] = useState<string>('');
  const [promotedRefs, setPromotedRefs] = useState<Record<string, boolean>>({});

  // Tab 3: Live 3-in-1 Diagnostics & Cases
  const [probeType, setProbeType] = useState<AdminEvalCaseType>('assistant_e2e');
  const [probePrompt, setProbePrompt] = useState('');
  const [probeDeepSearch, setProbeDeepSearch] = useState(false);
  const [probeKBMode, setProbeKBMode] = useState('mix');
  const [probeKBLimit, setProbeKBLimit] = useState(5);
  const [probeURL, setProbeURL] = useState('');
  const [probeExtractQuery, setProbeExtractQuery] = useState('');
  const [probeDialogText, setProbeDialogText] = useState('');
  const [probeKeywords, setProbeKeywords] = useState('');
  const [enableJudge, setEnableJudge] = useState(false);
  const [liveRunning, setLiveRunning] = useState(false);
  const [latestLiveRun, setLatestLiveRun] = useState<AdminEvalRun | null>(null);

  const [cases, setCases] = useState<AdminEvalCase[]>([]);
  const [casesLoading, setCasesLoading] = useState(false);
  const [selectedCaseIds, setSelectedCaseIds] = useState<number[]>([]);
  const [newCaseTitle, setNewCaseTitle] = useState('');

  // Tab 4: History & Compare
  const [runs, setRuns] = useState<AdminEvalRun[]>([]);
  const [runsLoading, setRunsLoading] = useState(false);
  const [liveRunActive, setLiveRunActive] = useState(false);
  const [selectedRunDetail, setSelectedRunDetail] = useState<AdminEvalRun | null>(null);
  const [baseRunId, setBaseRunId] = useState<string>('');
  const [targetRunId, setTargetRunId] = useState<string>('');
  const [comparison, setComparison] = useState<AdminEvalComparison | null>(null);

  const loadRuns = useCallback(async () => {
    setRunsLoading(true);
    try {
      const res = await listAdminEvalRuns('', 50);
      setRuns(res.items ?? []);
      setLiveRunActive(Boolean(res.liveRunActive));
    } catch (e) {
      setError(friendlyErrorMessage(e, '加载历史评测记录失败'));
    } finally {
      setRunsLoading(false);
    }
  }, []);

  const loadBadcases = useCallback(async () => {
    setBadcasesLoading(true);
    setError('');
    try {
      const res = await listAdminEvalBadcases({ window: badcaseWindow, kind: badcaseKind, limit: 30 });
      setBadcases(res);
    } catch (e) {
      setError(friendlyErrorMessage(e, '加载线上 Badcase 失败'));
    } finally {
      setBadcasesLoading(false);
    }
  }, [badcaseWindow, badcaseKind]);

  const loadCases = useCallback(async () => {
    setCasesLoading(true);
    try {
      const res = await listAdminEvalCases('', 50);
      setCases(res.items ?? []);
    } catch (e) {
      setError(friendlyErrorMessage(e, '加载评测用例失败'));
    } finally {
      setCasesLoading(false);
    }
  }, []);

  useEffect(() => {
    if (tab === 'badcases') void loadBadcases();
    if (tab === 'live') void loadCases();
    if (tab === 'history' || tab === 'offline') void loadRuns();
  }, [tab, loadBadcases, loadCases, loadRuns]);

  async function handleRunOffline() {
    setError('');
    setNotice('');
    setOfflineRunning(true);
    try {
      const res = await runAdminEvalOffline(offlineLabel.trim());
      setLatestOfflineRun(res.run);
      setNotice(`离线基线评测完成：${res.run.passedCases}/${res.run.totalCases} 通过（${formatPercent(res.run.passRate)}）`);
      void loadRuns();
    } catch (e) {
      setError(friendlyErrorMessage(e, '离线回放运行失败'));
    } finally {
      setOfflineRunning(false);
    }
  }

  async function handlePromoteBadcase(item: AdminEvalBadcaseItem) {
    if (!item.userPrompt.trim()) return;
    setError('');
    setNotice('');
    setPromotingRef(item.sourceRef);
    try {
      const res = await promoteAdminEvalBadcase({
        sourceRef: item.sourceRef,
        prompt: item.userPrompt,
        deepSearch: item.deepSearch,
      });
      setPromotedRefs((prev) => ({ ...prev, [item.sourceRef]: true }));
      setNotice(
        res.alreadyExists
          ? `该 Badcase 已沉淀过用例（${res.item.caseKey}），已幂等保留原用例。`
          : `已沉淀为评测用例：${res.item.title}`,
      );
    } catch (e) {
      setError(friendlyErrorMessage(e, '沉淀用例失败'));
    } finally {
      setPromotingRef('');
    }
  }

  function buildProbeInput() {
    const expectedKeywords = parseKeywords(probeKeywords);
    switch (probeType) {
      case 'assistant_e2e':
        return {
          input: { prompt: probePrompt.trim(), deepSearch: probeDeepSearch },
          expected: { expectedKeywords },
        };
      case 'kb_recall':
        return {
          input: { prompt: probePrompt.trim(), kbMode: probeKBMode, kbLimit: probeKBLimit },
          expected: { expectedKeywords, minHits: 1 },
        };
      case 'web_extract':
        return {
          input: { url: probeURL.trim(), extractQuery: probeExtractQuery.trim() },
          expected: { expectedKeywords },
        };
      case 'preference_extract':
        return {
          input: { dialogText: probeDialogText.trim() },
          expected: { expectedGenres: expectedKeywords },
        };
    }
  }

  async function handleRunSingleProbe() {
    setError('');
    setNotice('');
    setLiveRunning(true);
    try {
      const { input, expected } = buildProbeInput();
      const res = await runAdminEvalLive({
        mode: 'single',
        caseType: probeType,
        enableJudge,
        input,
        expected,
      });
      setLatestLiveRun(res.run);
      setNotice(`单次实测完成（状态：${res.run.status}，通过 ${res.run.passedCases}/${res.run.totalCases}）`);
      void loadRuns();
    } catch (e) {
      setError(friendlyErrorMessage(e, '单次实测失败'));
    } finally {
      setLiveRunning(false);
    }
  }

  async function handleSaveCase() {
    setError('');
    setNotice('');
    try {
      const { input, expected } = buildProbeInput();
      const title = newCaseTitle.trim() || probePrompt.trim() || probeURL.trim() || '自定义评测用例';
      const res = await createAdminEvalCase({
        title: title.slice(0, 120),
        caseType: probeType,
        input,
        expected,
      });
      setNewCaseTitle('');
      setNotice(`已保存用例：${res.item.title}`);
      void loadCases();
    } catch (e) {
      setError(friendlyErrorMessage(e, '保存用例失败，请检查输入字段'));
    }
  }

  async function handleDeleteCase(id: number) {
    setError('');
    try {
      await deleteAdminEvalCase(id);
      setSelectedCaseIds((prev) => prev.filter((x) => x !== id));
      void loadCases();
    } catch (e) {
      setError(friendlyErrorMessage(e, '删除用例失败'));
    }
  }

  async function handleRunSelectedBatch() {
    if (selectedCaseIds.length === 0) return;
    if (selectedCaseIds.length > 10) {
      setError('单次批量实测最多选择 10 条用例');
      return;
    }
    setError('');
    setNotice('');
    setLiveRunning(true);
    try {
      const res = await runAdminEvalLive({
        mode: 'batch',
        caseIds: selectedCaseIds,
        enableJudge,
      });
      setLatestLiveRun(res.run);
      setNotice(`批量实测完成（状态：${res.run.status}，通过 ${res.run.passedCases}/${res.run.totalCases}）`);
      void loadRuns();
    } catch (e) {
      setError(friendlyErrorMessage(e, '批量实测失败'));
    } finally {
      setLiveRunning(false);
    }
  }

  async function handleInspectRun(runId: number) {
    setError('');
    try {
      const res = await getAdminEvalRun(runId);
      setSelectedRunDetail(res.run);
    } catch (e) {
      setError(friendlyErrorMessage(e, '加载评测批次详情失败'));
    }
  }

  async function handleCompare() {
    const b = Number(baseRunId);
    const t = Number(targetRunId);
    if (!b || !t) {
      setError('请先选择基准批次与目标批次');
      return;
    }
    setError('');
    try {
      const res = await compareAdminEvalRuns(b, t);
      setComparison(res.comparison);
    } catch (e) {
      setError(friendlyErrorMessage(e, '批次对比失败（请确认两批次类型一致）'));
    }
  }

  function toggleCaseSelect(id: number) {
    setSelectedCaseIds((prev) => (prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id]));
  }

  return (
    <div className="xlh-eval">
      <div className="xlh-eval-tabs" role="tablist" aria-label="效果评测模块">
        {(
          [
            ['offline', '离线回放基线'],
            ['badcases', '线上 Badcase 池'],
            ['live', '按需实测与用例集'],
            ['history', '历史与版本对比'],
          ] as const
        ).map(([key, label]) => (
          <button
            key={key}
            type="button"
            role="tab"
            aria-selected={tab === key}
            className={`xlh-eval-tab${tab === key ? ' is-active' : ''}`}
            onClick={() => {
              setTab(key);
              setError('');
              setNotice('');
            }}
          >
            {label}
          </button>
        ))}
      </div>

      <p className="xlh-eval-banner">
        只读隔离说明：所有实测均以匿名零会话方式运行，不会写入真实用户对话、L3 长期记忆或触发发券/下单/发帖；真模型与外网实测按需触发并受单进程单活与单批 ≤10 条保护。
      </p>

      {notice && (
        <div className="xlh-eval-alert is-ok" role="status">
          {notice}
        </div>
      )}
      {error && (
        <div className="xlh-eval-alert is-err" role="alert">
          {error}
        </div>
      )}

      {tab === 'offline' && (
        <section className="xlh-eval-card" aria-label="离线回放基线">
          <div className="xlh-eval-row">
            <div>
              <h2>离线确定性基线（Fixture + 70 题回放）</h2>
              <p>零模型与外网费用，自动抑制生产日志与指标污染，运行后持久化入库供跨版本对比。</p>
            </div>
            <div className="xlh-eval-actions">
              <input
                type="text"
                className="xlh-eval-input"
                placeholder="批次备注（可选）"
                aria-label="离线批次备注"
                value={offlineLabel}
                onChange={(e) => setOfflineLabel(e.target.value)}
              />
              <button
                type="button"
                className="xlh-eval-primary"
                disabled={offlineRunning}
                onClick={handleRunOffline}
              >
                {offlineRunning ? '正在运行离线回放…' : '一键运行离线回放'}
              </button>
            </div>
          </div>

          {latestOfflineRun && (
            <div className="xlh-eval-result">
              <div className="xlh-eval-kpis">
                <div className="xlh-eval-kpi">
                  <span>通过率</span>
                  <strong>{formatPercent(latestOfflineRun.passRate)}</strong>
                </div>
                <div className="xlh-eval-kpi">
                  <span>通过 / 总计</span>
                  <strong>
                    {latestOfflineRun.passedCases} / {latestOfflineRun.totalCases}
                  </strong>
                </div>
                <div className="xlh-eval-kpi">
                  <span>状态</span>
                  <strong>{latestOfflineRun.status}</strong>
                </div>
              </div>
              {latestOfflineRun.summary?.byCategory ? (
                <div className="xlh-eval-pills">
                  {Object.entries(latestOfflineRun.summary.byCategory as Record<string, number>).map(([cat, count]) => (
                    <span key={cat} className="xlh-eval-pill">
                      {cat}: {count}
                    </span>
                  ))}
                </div>
              ) : null}
            </div>
          )}
        </section>
      )}

      {tab === 'badcases' && (
        <section className="xlh-eval-card" aria-label="线上 Badcase 池">
          <div className="xlh-eval-row">
            <h2>线上点踩与降级 Badcase 池</h2>
            <div className="xlh-eval-actions">
              <select
                aria-label="时间窗口"
                className="xlh-eval-select"
                value={badcaseWindow}
                onChange={(e) => setBadcaseWindow(e.target.value as AdminEvalBadcaseWindow)}
              >
                <option value="today">今日</option>
                <option value="7d">近 7 天</option>
                <option value="30d">近 30 天</option>
              </select>
              <select
                aria-label="样本类型"
                className="xlh-eval-select"
                value={badcaseKind}
                onChange={(e) => setBadcaseKind(e.target.value as AdminEvalBadcaseKind)}
              >
                <option value="all">全部 Badcase</option>
                <option value="thumbs_down">仅用户点踩</option>
                <option value="degraded">仅链路降级</option>
              </select>
              <button type="button" className="xlh-eval-btn" onClick={() => void loadBadcases()}>
                刷新
              </button>
            </div>
          </div>

          {badcasesLoading ? (
            <p role="status">正在加载 Badcase 数据…</p>
          ) : badcases ? (
            <>
              <div className="xlh-eval-kpis">
                <div className="xlh-eval-kpi">
                  <span>赞 / 踩</span>
                  <strong>
                    {badcases.summary.feedbackUp} / {badcases.summary.feedbackDown}
                  </strong>
                </div>
                <div className="xlh-eval-kpi">
                  <span>降级回答 / 已跟踪</span>
                  <strong>
                    {badcases.summary.degradedAnswers} / {badcases.summary.trackedAnswers}
                  </strong>
                </div>
                <div className="xlh-eval-kpi">
                  <span>降级率</span>
                  <strong>{formatPercent(badcases.summary.degradedRate)}</strong>
                </div>
              </div>

              {Object.keys(badcases.summary.reasonCounts).length > 0 && (
                <div className="xlh-eval-pills">
                  {Object.entries(badcases.summary.reasonCounts).map(([reason, cnt]) => (
                    <span key={reason} className="xlh-eval-pill">
                      {REASON_LABELS[reason] ?? reason}: {cnt}
                    </span>
                  ))}
                </div>
              )}

              {badcases.items.length === 0 ? (
                <p className="xlh-eval-empty">当前窗口暂无 Badcase 样本。</p>
              ) : (
                <ul className="xlh-eval-list">
                  {badcases.items.map((item) => {
                    const hasPrompt = item.userPrompt.trim().length > 0;
                    const promoted = Boolean(promotedRefs[item.sourceRef]);
                    return (
                      <li key={item.sourceRef} className="xlh-eval-list-item">
                        <div className="xlh-eval-item-head">
                          <span className="xlh-eval-badge">{item.kind === 'thumbs_down' ? '点踩' : '降级'}</span>
                          {item.reason && (
                            <span className="xlh-eval-badge is-warn">{REASON_LABELS[item.reason] ?? item.reason}</span>
                          )}
                          {item.degraded && <span className="xlh-eval-badge is-warn">已降级</span>}
                          {item.deepSearch && <span className="xlh-eval-badge">深度搜索</span>}
                          <span className="xlh-eval-meta">{item.sourceRef}</span>
                          <button
                            type="button"
                            className="xlh-eval-btn"
                            disabled={!hasPrompt || promoted || promotingRef === item.sourceRef}
                            title={!hasPrompt ? '缺少关联用户提问，无法直接沉淀' : undefined}
                            onClick={() => void handlePromoteBadcase(item)}
                          >
                            {!hasPrompt
                              ? '缺少关联提问'
                              : promoted
                                ? '已沉淀'
                                : promotingRef === item.sourceRef
                                  ? '沉淀中…'
                                  : '沉淀为评测用例'}
                          </button>
                        </div>
                        <div className="xlh-eval-preview">
                          <strong>用户提问：</strong>
                          {hasPrompt ? item.userPrompt : '（未匹配到原提问）'}
                        </div>
                        {item.answerPreview && (
                          <div className="xlh-eval-preview">
                            <strong>助手回答预览：</strong>
                            {item.answerPreview}
                          </div>
                        )}
                      </li>
                    );
                  })}
                </ul>
              )}
            </>
          ) : null}
        </section>
      )}

      {tab === 'live' && (
        <div className="xlh-eval-stack">
          <section className="xlh-eval-card" aria-label="按需三合一诊断">
            <h2>按需真模型三合一诊断</h2>
            <div className="xlh-eval-form">
              <label className="xlh-eval-field">
                <span>评测维度</span>
                <select
                  aria-label="评测维度"
                  className="xlh-eval-select"
                  value={probeType}
                  onChange={(e) => setProbeType(e.target.value as AdminEvalCaseType)}
                >
                  {Object.entries(CASE_TYPE_LABELS).map(([k, v]) => (
                    <option key={k} value={k}>
                      {v}
                    </option>
                  ))}
                </select>
              </label>

              {(probeType === 'assistant_e2e' || probeType === 'kb_recall') && (
                <label className="xlh-eval-field">
                  <span>提问 / 检索词</span>
                  <input
                    type="text"
                    className="xlh-eval-input"
                    aria-label="提问或检索词"
                    placeholder="例如：Apex Legends 最新赛季改动"
                    value={probePrompt}
                    onChange={(e) => setProbePrompt(e.target.value)}
                  />
                </label>
              )}

              {probeType === 'assistant_e2e' && (
                <label className="xlh-eval-check">
                  <input
                    type="checkbox"
                    checked={probeDeepSearch}
                    onChange={(e) => setProbeDeepSearch(e.target.checked)}
                  />
                  <span>开启深度搜索（T4，耗时更长且最多批量 3 题）</span>
                </label>
              )}

              {probeType === 'kb_recall' && (
                <div className="xlh-eval-inline">
                  <label className="xlh-eval-field">
                    <span>LightRAG 模式</span>
                    <select
                      aria-label="LightRAG 模式"
                      className="xlh-eval-select"
                      value={probeKBMode}
                      onChange={(e) => setProbeKBMode(e.target.value)}
                    >
                      <option value="mix">mix</option>
                      <option value="hybrid">hybrid</option>
                      <option value="local">local</option>
                      <option value="global">global</option>
                    </select>
                  </label>
                  <label className="xlh-eval-field">
                    <span>返回条数（1-10）</span>
                    <input
                      type="number"
                      min={1}
                      max={10}
                      className="xlh-eval-input"
                      value={probeKBLimit}
                      onChange={(e) => setProbeKBLimit(Number(e.target.value) || 5)}
                    />
                  </label>
                </div>
              )}

              {probeType === 'web_extract' && (
                <>
                  <label className="xlh-eval-field">
                    <span>目标网页 URL（经 SSRF 防护校验）</span>
                    <input
                      type="url"
                      className="xlh-eval-input"
                      aria-label="目标网页 URL"
                      placeholder="https://www.ea.com/games/apex-legends/news"
                      value={probeURL}
                      onChange={(e) => setProbeURL(e.target.value)}
                    />
                  </label>
                  <label className="xlh-eval-field">
                    <span>可选定向摘录问题（留空仅测正文抓取）</span>
                    <input
                      type="text"
                      className="xlh-eval-input"
                      value={probeExtractQuery}
                      onChange={(e) => setProbeExtractQuery(e.target.value)}
                    />
                  </label>
                </>
              )}

              {probeType === 'preference_extract' && (
                <label className="xlh-eval-field">
                  <span>测试对话文本（每行「用户：... / 助手：...」）</span>
                  <textarea
                    rows={3}
                    className="xlh-eval-textarea"
                    aria-label="测试对话文本"
                    placeholder="用户：我最近喜欢在 Steam 上玩肉鸽卡牌，不太想玩魂类了"
                    value={probeDialogText}
                    onChange={(e) => setProbeDialogText(e.target.value)}
                  />
                </label>
              )}

              <label className="xlh-eval-field">
                <span>期望命中关键词（逗号分隔，可选）</span>
                <input
                  type="text"
                  className="xlh-eval-input"
                  value={probeKeywords}
                  onChange={(e) => setProbeKeywords(e.target.value)}
                />
              </label>

              <label className="xlh-eval-check">
                <input
                  type="checkbox"
                  checked={enableJudge}
                  onChange={(e) => setEnableJudge(e.target.checked)}
                />
                <span>开启 LLM-as-a-Judge 裁判打分（默认关闭，会消耗额外裁判 token）</span>
              </label>

              <div className="xlh-eval-actions">
                <button
                  type="button"
                  className="xlh-eval-primary"
                  disabled={liveRunning}
                  onClick={() => void handleRunSingleProbe()}
                >
                  {liveRunning ? '正在执行实测…' : '立即单次实测'}
                </button>
                <input
                  type="text"
                  className="xlh-eval-input"
                  placeholder="存为用例标题（可选）"
                  value={newCaseTitle}
                  onChange={(e) => setNewCaseTitle(e.target.value)}
                />
                <button type="button" className="xlh-eval-btn" onClick={() => void handleSaveCase()}>
                  存为评测用例
                </button>
              </div>
            </div>

            {latestLiveRun && latestLiveRun.items && latestLiveRun.items.length > 0 && (
              <div className="xlh-eval-result">
                <h3>最近实测结果（批次 #{latestLiveRun.id} · {latestLiveRun.status}）</h3>
                <ul className="xlh-eval-list">
                  {latestLiveRun.items.map((it) => {
                    const ssrfBlocked = Boolean(it.metrics?.ssrfBlocked);
                    const emptyShell = Boolean(it.metrics?.emptyShell);
                    return (
                      <li key={it.id || it.caseKey} className="xlh-eval-list-item">
                        <div className="xlh-eval-item-head">
                          <span className={`xlh-eval-badge ${it.passed ? 'is-ok' : 'is-err'}`}>
                            {it.passed ? '通过' : '未通过'}
                          </span>
                          <strong>{it.title}</strong>
                          <span className="xlh-eval-meta">{it.latencyMs} ms</span>
                          {ssrfBlocked && <span className="xlh-eval-badge is-err">SSRF 阻断 (forbidden)</span>}
                          {emptyShell && <span className="xlh-eval-badge is-warn">反爬空壳 (empty_shell)</span>}
                          {it.errorClass && !ssrfBlocked && !emptyShell && (
                            <span className="xlh-eval-badge is-err">{it.errorClass}</span>
                          )}
                          {it.judge && !it.judge.error && (
                            <span className="xlh-eval-badge">
                              Judge {it.judge.average.toFixed(1)}/5（忠{it.judge.faithfulness} 相{it.judge.relevance} 完{it.judge.completeness}）
                            </span>
                          )}
                          {it.judge?.error && <span className="xlh-eval-badge is-warn">Judge 降级：{it.judge.error}</span>}
                        </div>
                        {it.judge?.rationale && <div className="xlh-eval-preview">裁判评语：{it.judge.rationale}</div>}
                        {it.outputPreview && <pre className="xlh-eval-pre">{it.outputPreview}</pre>}
                      </li>
                    );
                  })}
                </ul>
              </div>
            )}
          </section>

          <section className="xlh-eval-card" aria-label="自定义评测用例集">
            <div className="xlh-eval-row">
              <h2>自定义评测用例集（已选 {selectedCaseIds.length}/10）</h2>
              <button
                type="button"
                className="xlh-eval-primary"
                disabled={liveRunning || selectedCaseIds.length === 0}
                onClick={() => void handleRunSelectedBatch()}
              >
                批量实测已选用例
              </button>
            </div>
            {casesLoading ? (
              <p role="status">正在加载用例…</p>
            ) : cases.length === 0 ? (
              <p className="xlh-eval-empty">暂无自定义评测用例，可从上方表单保存或从 Badcase 池一键沉淀。</p>
            ) : (
              <ul className="xlh-eval-list">
                {cases.map((c) => (
                  <li key={c.id} className="xlh-eval-list-item">
                    <div className="xlh-eval-item-head">
                      <input
                        type="checkbox"
                        aria-label={`选择用例 ${c.title}`}
                        checked={selectedCaseIds.includes(c.id)}
                        onChange={() => toggleCaseSelect(c.id)}
                      />
                      <span className="xlh-eval-badge">{CASE_TYPE_LABELS[c.caseType] ?? c.caseType}</span>
                      <strong>{c.title}</strong>
                      <span className="xlh-eval-meta">{c.source}</span>
                      <button type="button" className="xlh-eval-btn is-danger" onClick={() => void handleDeleteCase(c.id)}>
                        删除
                      </button>
                    </div>
                  </li>
                ))}
              </ul>
            )}
          </section>
        </div>
      )}

      {tab === 'history' && (
        <section className="xlh-eval-card" aria-label="历史批次与版本对比">
          <div className="xlh-eval-row">
            <h2>历史评测批次{liveRunActive ? '（当前有实测任务运行中）' : ''}</h2>
            <div className="xlh-eval-actions">
              <select aria-label="基准批次" className="xlh-eval-select" value={baseRunId} onChange={(e) => setBaseRunId(e.target.value)}>
                <option value="">选择基准批次…</option>
                {runs.map((r) => (
                  <option key={r.id} value={String(r.id)}>
                    #{r.id} [{r.runType}] {r.label} ({formatPercent(r.passRate)})
                  </option>
                ))}
              </select>
              <select aria-label="目标批次" className="xlh-eval-select" value={targetRunId} onChange={(e) => setTargetRunId(e.target.value)}>
                <option value="">选择目标批次…</option>
                {runs.map((r) => (
                  <option key={r.id} value={String(r.id)}>
                    #{r.id} [{r.runType}] {r.label} ({formatPercent(r.passRate)})
                  </option>
                ))}
              </select>
              <button type="button" className="xlh-eval-primary" onClick={() => void handleCompare()}>
                对比两批次
              </button>
            </div>
          </div>

          {comparison && (
            <div className="xlh-eval-result" aria-label="批次对比结果">
              <div className="xlh-eval-kpis">
                <div className="xlh-eval-kpi">
                  <span>通过率变化</span>
                  <strong>{`${comparison.passRateDelta >= 0 ? '+' : ''}${(comparison.passRateDelta * 100).toFixed(1)}%`}</strong>
                </div>
                <div className="xlh-eval-kpi">
                  <span>回归 / 改善 / 持平</span>
                  <strong>
                    {comparison.regressedCount} / {comparison.improvedCount} / {comparison.unchangedCount}
                  </strong>
                </div>
                <div className="xlh-eval-kpi">
                  <span>Judge 均分变化</span>
                  <strong>
                    {comparison.judgeAvgDelta === null
                      ? '—'
                      : `${comparison.judgeAvgDelta >= 0 ? '+' : ''}${comparison.judgeAvgDelta.toFixed(2)}`}
                  </strong>
                </div>
              </div>
              <ul className="xlh-eval-list">
                {comparison.items.map((diff) => (
                  <li key={diff.matchKey} className="xlh-eval-list-item">
                    <div className="xlh-eval-item-head">
                      <span
                        className={`xlh-eval-badge ${
                          diff.status === 'regressed' ? 'is-err' : diff.status === 'improved' ? 'is-ok' : ''
                        }`}
                      >
                        {diff.status}
                      </span>
                      <strong>{diff.title || diff.caseKey}</strong>
                      <span className="xlh-eval-meta">{diff.caseType}</span>
                    </div>
                  </li>
                ))}
              </ul>
            </div>
          )}

          {runsLoading ? (
            <p role="status">正在加载历史记录…</p>
          ) : runs.length === 0 ? (
            <p className="xlh-eval-empty">尚无历史评测批次。</p>
          ) : (
            <ul className="xlh-eval-list">
              {runs.map((r) => (
                <li key={r.id} className="xlh-eval-list-item">
                  <div className="xlh-eval-item-head">
                    <span className="xlh-eval-badge">#{r.id}</span>
                    <span className="xlh-eval-badge">{r.runType}</span>
                    <strong>{r.label}</strong>
                    <span className="xlh-eval-meta">
                      {r.passedCases}/{r.totalCases} ({formatPercent(r.passRate)}) · {r.status}
                    </span>
                    <button type="button" className="xlh-eval-btn" onClick={() => void handleInspectRun(r.id)}>
                      查看明细
                    </button>
                  </div>
                </li>
              ))}
            </ul>
          )}

          {selectedRunDetail && (
            <div className="xlh-eval-result">
              <h3>批次 #{selectedRunDetail.id} 明细（{selectedRunDetail.items?.length ?? 0} 条）</h3>
              <ul className="xlh-eval-list">
                {(selectedRunDetail.items ?? []).map((it) => (
                  <li key={it.id} className="xlh-eval-list-item">
                    <div className="xlh-eval-item-head">
                      <span className={`xlh-eval-badge ${it.passed ? 'is-ok' : 'is-err'}`}>
                        {it.passed ? '通过' : '失败'}
                      </span>
                      <strong>{it.title || it.caseKey}</strong>
                      <span className="xlh-eval-meta">{it.caseType} · {it.latencyMs} ms</span>
                    </div>
                  </li>
                ))}
              </ul>
            </div>
          )}
        </section>
      )}
    </div>
  );
}
