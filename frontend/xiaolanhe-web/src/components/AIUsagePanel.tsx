import type { AdminObservabilityOverview, AIUsage, UsageSummary, UsageTokens } from '../lib/api';
import './AIUsagePanel.css';

const sources = [['chat', '对话'], ['title', '自动标题'], ['live_eval', '在线评测'], ['other', '其他后台']] as const;
const groups = [['chat', '对话'], ['title', '自动标题'], ['search', '公开检索']] as const;
const unknown = '—';

// Round exactly once, after aggregation. Never convert nano-CNY to a JS float.
export function formatNanoCny(raw: string | null): string {
  if (typeof raw !== 'string' || !/^\d{1,20}$/.test(raw)) return unknown;
  const nano = BigInt(raw);
  if (nano > 0n && nano < 1000n) return '< ¥0.000001';
  const micros = (nano + 500n) / 1000n;
  return `¥${micros / 1000000n}.${String(micros % 1000000n).padStart(6, '0')}`;
}

function fraction(part?: number, total?: number) {
  return total && part != null ? `${part} / ${total}` : unknown;
}

function HitRate({ label, hit, miss, bypass, error }: {
  label: string; hit?: number; miss?: number; bypass?: number; error?: number;
}) {
  const denominator = hit != null && miss != null ? hit + miss : 0;
  const rate = denominator > 0 && hit != null ? `${Number((hit * 100 / denominator).toFixed(2))}%` : unknown;
  return (
    <div className="xlh-usage-hit">
      <span>{label}命中率</span>
      <strong>{rate}</strong>
      <span>{fraction(hit, denominator)}</span>
      <small>绕过 {bypass ?? unknown} · 错误 {error ?? unknown}</small>
    </div>
  );
}

function SourceRow({ label, row }: { label: string; row: UsageSummary }) {
  const t = row.overflow ? null : row.tokens;
  return (
    <div className="xlh-usage-row">
      <strong>{label}</strong>
      <div>尝试 {row.attempts} · 已结束 {row.finished}<small>进行中 {row.inFlight} · 失败 {row.failed}</small></div>
      <div>有效 Token {t?.total ?? unknown}（{row.validUsage} 次）<small>输入 {t?.input ?? unknown} · 输出 {t?.output ?? unknown}</small>
        <small>其中命中输入 {t?.cached ?? unknown} · 推理 {t?.reasoning ?? unknown}</small>
      </div>
      <div>已估 {fraction(row.estimatedCalls, row.finished)}<small>缺用量 {row.missingUsage} · 缺价格 {row.missingPrice}</small></div>
      <strong>{row.overflow ? '超出统计范围' : formatNanoCny(row.costNanoCny)}</strong>
    </div>
  );
}

function PriceRow({ label, tokens, amount, overflow }: {
  label: string; tokens: UsageTokens | null; amount: string | null; overflow: boolean;
}) {
  return (
    <div className="xlh-usage-raw">
      <strong>{label}</strong>
      {overflow || !tokens || amount == null ? <span>{unknown}</span> : <>
        <span>P {tokens.input}</span><span>C {tokens.cached}</span><span>O {tokens.output}</span><span>{amount} 纳元</span>
      </>}
    </div>
  );
}

function PriceDetails({ usage }: { usage: AIUsage }) {
  const { priceBasis: price, total, replySavings } = usage;
  return (
    <details>
      <summary>计价明细</summary>
      <p>按每个 Token 的纳元单价计算，1 元等于 10 亿纳元。P 为输入，C 为其中的命中输入，O 为输出。</p>
      <p className="xlh-usage-formula">（P − C）× {price.inputNanoCny} ＋ C × {price.cachedNanoCny} ＋ O × {price.outputNanoCny}</p>
      <PriceRow label="已估调用" tokens={total.pricedTokens} amount={total.costNanoCny} overflow={total.overflow} />
      {sources.map(([key, label]) => {
        const row = usage.sources[key];
        return <PriceRow key={key} label={label} tokens={row.pricedTokens} amount={row.costNanoCny} overflow={row.overflow} />;
      })}
      <PriceRow label="可估回复命中" tokens={replySavings.pricedTokens} amount={replySavings.savedNanoCny} overflow={replySavings.overflow} />
      <p>只列有依据的样本。右侧金额未经舍入。估价版本 {price.version}。</p>
    </details>
  );
}

function Admission({ admission }: Pick<AIUsage, 'admission'>) {
  return (
    <section className="xlh-usage-admission">
      <h3>公网请求配额 <span className={`xlh-obs-pill${admission.enabled ? ' is-ok' : ''}`}>{admission.enabled ? '已启用' : '未启用'}</span></h3>
      {admission.enabled && <>
        <p>每次获准请求计一次，包含缓存命中和静态拒答。一次请求可能不调用模型，也可能调用多次。</p>
        {groups.map(([key, label]) => {
          const row = admission[key];
          return <div key={key} className="xlh-usage-group">
            <strong>{label}</strong><span>放行 {row.allowed}</span><span>分钟限制 {row.minute}</span>
            <span>日限 {row.day}</span><span>并发限制 {row.concurrency}</span>
            <span>容量限制 {row.capacity}</span><span>依赖失败 {row.unavailable}</span>
          </div>;
        })}
      </>}
    </section>
  );
}

export default function AIUsagePanel({ overview, since }: { overview: AdminObservabilityOverview; since: string }) {
  const { aiUsage: u, assistant: a, lightrag: k, model } = overview;
  // During rollbacks an older server may only provide model and cache counters.
  const usage = u?.since && u.total && u.priceBasis && u.replySavings &&
    sources.every(([key]) => u.sources?.[key]) && groups.every(([key]) => u.admission?.[key]) ? u : null;
  const price = usage?.priceBasis;
  const saved = usage?.replySavings;
  const total = usage?.total;
  return (
    <section className="xlh-obs-block xlh-usage" aria-labelledby="ai-usage-heading">
      <div className="xlh-obs-block-head">
        <h2 id="ai-usage-heading">AI 用量与预估费用</h2>
        <span className="xlh-obs-sub">本次启动以来{usage && ` · 北京时间 ${since} 起`} · 重启清空</span>
      </div>
      {usage && price && total && saved ? <>
        <div className="xlh-usage-pair">
          <div className="xlh-usage-card">
            <span>已发生调用预估</span>
            <strong>{total.overflow ? unknown : formatNanoCny(total.costNanoCny)}</strong>
            <small>已估调用 / 已结束调用　{fraction(total.estimatedCalls, total.finished)}</small>
          </div>
          <div className="xlh-usage-card is-saved">
            <span>回复命中预估节省</span>
            <strong>{saved.overflow ? unknown : formatNanoCny(saved.savedNanoCny)}</strong>
            <small>可估命中 / 回复命中　{fraction(saved.estimatedHits, saved.hits)} · 未知 {saved.unknownHits}</small>
          </div>
        </div>
        <div>
          <p><b>人民币估算，非账单。</b>仅按 {price.asOf} 百炼{price.region} {price.model} 标准在线文本价格估算。
            回答模型{price.answerSupported ? '有参考价' : '未定价'}，结构化模型{price.structuredSupported ? '有参考价' : '未定价'}。</p>
          <p>总计含在线评测和后台任务。缺少命中明细时按普通输入估算，可能偏高。推理已含在输出内。失败、缺用量、未定价及外部检索、向量、重排、知识图谱内部调用和独立进程不计费用。</p>
        </div>
        <div>
          <SourceRow label="总计" row={total} />
          {sources.map(([key, label]) => <SourceRow key={key} label={label} row={usage.sources[key]} />)}
        </div>
      </> : <p>费用与节省暂不可用。模型请求 {model.totalRequests} 次，失败 {model.errorRequests} 次，Token {model.totalTokens}（输入 {model.promptTokens}，输出 {model.completionTokens}）。</p>}
      <div className="xlh-usage-pair">
        <HitRate label="回复缓存" hit={a.replyCacheHit} miss={a.replyCacheMiss} bypass={a.replyCacheBypass} error={a.replyCacheError} />
        <HitRate label="知识检索缓存" hit={k.searchCacheHit} miss={k.searchCacheMiss} bypass={k.searchCacheBypass} error={k.searchCacheError} />
      </div>
      <p>命中率按命中数除以命中与未命中之和计算。绕过和错误另列。仅按命中时再生成一次原回复估算节省，不从费用中抵扣。检索可能合并多次请求，不估算金额。「—」表示无可用数据。</p>
      {usage && <>
        <PriceDetails usage={usage} />
        <Admission admission={usage.admission} />
      </>}
    </section>
  );
}
