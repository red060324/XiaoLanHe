import { ComponentPropsWithoutRef, useState } from 'react';
import { Streamdown } from 'streamdown';
import type { ChatFeedbackRating, ChatFeedbackReason, CitationItem, SearchProgressEvent } from '../lib/api';
import { ConversationMessage } from '../lib/conversationStore';

type Props = {
  messages: ConversationMessage[];
  loading: boolean;
  onFeedback?: (messageId: string, rating: ChatFeedbackRating, reason?: ChatFeedbackReason) => void;
};

const FEEDBACK_REASONS: ReadonlyArray<{ value: ChatFeedbackReason; label: string }> = [
  { value: 'inaccurate', label: '信息不准确' },
  { value: 'missing_source', label: '缺少来源' },
  { value: 'bad_format', label: '排版混乱' },
  { value: 'off_topic', label: '答非所问' }
];

const CITE_HASH_PREFIX = '#xlh-cite-';

export function isSafeExternalUrl(raw?: string): boolean {
  if (!raw) return false;
  try {
    const parsed = new URL(raw);
    return parsed.protocol === 'http:' || parsed.protocol === 'https:';
  } catch {
    return false;
  }
}

function sourceBadgeLabel(citation: CitationItem): string {
  switch (citation.source) {
    case 'catalog':
      return '🎮 站内商城';
    case 'lightrag':
      return '📘 官方攻略库';
    case 'forum':
      return '💬 玩家社区';
    default:
      return citation.domain ? `🌐 ${citation.domain}` : '🌐 联网来源';
  }
}

function phaseIcon(phase: string, status: string): string {
  if (status === 'degraded') return '⚠';
  switch (phase) {
    case 'decompose':
      return '✦';
    case 'search':
      return '⌕';
    case 'read_page':
      return '📄';
    case 'evaluate':
      return '◈';
    case 'synthesize':
      return '✓';
    default:
      return '•';
  }
}

function stripStreamingCitations(markdown: string): string {
  const segments = markdown.split(/(```[\s\S]*?```|`[^`\n]+`)/g);
  return segments
    .map((segment, idx) => {
      if (idx % 2 === 1) {
        return segment;
      }
      return segment
        .replace(/ ?\[[1-9][0-9]*\](?!\()/g, '')
        .replace(/ ?\[(?:[1-9][0-9]*)?$/g, '');
    })
    .join('');
}

function injectCitationLinks(markdown: string, citations?: CitationItem[]): string {
  if (!citations || citations.length === 0) {
    return markdown;
  }
  const validIndices = new Set(citations.map((item) => item.index));
  // Split out fenced code blocks and inline code spans so code literals like arr[1] are untouched.
  const segments = markdown.split(/(```[\s\S]*?```|`[^`\n]+`)/g);
  return segments
    .map((segment, idx) => {
      if (idx % 2 === 1) {
        return segment;
      }
      return segment.replace(/\[([1-9][0-9]*)\](?!\()/g, (full, digits: string) => {
        const num = Number(digits);
        if (!validIndices.has(num)) {
          return full;
        }
        return `[${digits}](${CITE_HASH_PREFIX}${digits})`;
      });
    })
    .join('');
}

function normalizeAssistantContent(content: string): string {
  const normalized = content
    .replace(/\r\n/g, '\n')
    .replace(/\u00a0/g, ' ');

  // Normalize outside fenced code blocks so real code blocks are untouched while
  // glued `* ` bullets and accidental 4-space indented list items never turn into <pre><code>.
  const segments = normalized.split(/(```[\s\S]*?```)/g);
  return segments
    .map((segment, idx) => {
      if (idx % 2 === 1) {
        return segment;
      }
      return segment
        .replace(/(^|\n)\s*(#{1,6})\s*\n+\s*(\d+\.\s*[^\n]+)/g, '$1$2 $3')
        .replace(/(^|\n)\s*(#{1,6})\s*\n+\s*([^\n#-][^\n]*)/g, '$1$2 $3')
        .replace(/(^|\n)\s*(#{1,6})\s*([^\s#][^\n]*)/g, '$1$2 $3')
        // Split inline "* " bullets accidentally glued to headings or sentences (e.g. "3. 排位赛* 段位结构：")
        .replace(/([^\n\s*])(\*\s+(?:\*\*[^*\n]+\*\*|[^*\n]{1,24}[：:]))/g, '$1\n\n$2')
        .replace(/([。！？\])】])\s+(\*\s+(?:\*\*[^*\n]+\*\*|[^*\n]+))/g, '$1\n$2')
        .replace(/(^|\n)\s*(\d+)\.\s*([^\n]{1,40})(?=\n(?:- |\* |\d+\.|$))/g, '$1### $2. $3')
        .replace(/(^|\n)\s*(\d+)\.\s*([^\n]+)/g, '$1$2. $3')
        // Collapse 4+ leading spaces on list items to 2-space nested list indentation so CommonMark does not parse them as indented code blocks.
        .replace(/(^|\n)[ \t]{4,}([-*] |\d+\.\s)/g, '$1  $2')
        .replace(/([^\n])\n(#{1,6}\s)/g, '$1\n\n$2')
        .replace(/([。！？：:])\s*(#{1,6}\s)/g, '$1\n\n$2')
        .replace(/([。！？])\s*(-\s+\*\*|- |\d+\.\s)/g, '$1\n$2')
        .replace(/([^\n])\n([-*]\s+\*\*)/g, '$1\n\n$2')
        .replace(/([^\n])\n([-*]\s)/g, '$1\n$2')
        .replace(/([：:])\n(?=[-*]\s)/g, '$1\n\n')
        .replace(/([：:])\n(?=\d+\.\s)/g, '$1\n\n')
        .replace(/([：:])\s+([-*]\s)/g, '$1\n\n$2')
        .replace(/([：:])\s+(\d+\.\s)/g, '$1\n\n$2')
        // Repair Markdown tables accidentally collapsed onto a single line (e.g. "| A | B | | :--- | :--- || 1 | 2 |")
        .replace(/\|\s*\|\s*(?=:?-+:?\s*\|)/g, '|\n| ')
        .replace(/\|\|\s*(?=[^|\n]+\|)/g, '|\n| ');
    })
    .join('')
    .replace(/\n{3,}/g, '\n\n')
    .trim();
}

type GroupedTrace = {
  webQueries: string[];
  internalQueries: string[];
  otherSteps: SearchProgressEvent[];
};

function groupProgressSteps(steps: SearchProgressEvent[]): GroupedTrace {
  const webQueries: string[] = [];
  const internalQueries: string[] = [];
  const otherSteps: SearchProgressEvent[] = [];
  const seenWeb = new Set<string>();
  const seenInternal = new Set<string>();

  for (const step of steps) {
    const title = (step.title || '').trim();
    if (title.startsWith('联网搜索：') || title.startsWith('联网搜索:')) {
      const q = title.replace(/^联网搜索[：:]\s*/, '').trim();
      if (q && !seenWeb.has(q.toLowerCase())) {
        seenWeb.add(q.toLowerCase());
        webQueries.push(q);
      }
      continue;
    }
    if (
      title.startsWith('查询站内目录：') ||
      title.startsWith('查询站内目录:') ||
      title.startsWith('检索站内攻略库：') ||
      title.startsWith('检索站内攻略库:')
    ) {
      const q = title.replace(/^(查询站内目录|检索站内攻略库)[：:]\s*/, '').trim();
      if (q && !seenInternal.has(q.toLowerCase())) {
        seenInternal.add(q.toLowerCase());
        internalQueries.push(q);
      }
      continue;
    }
    otherSteps.push(step);
  }
  return { webQueries, internalQueries, otherSteps };
}

function SearchProgressPanel({
  steps,
  isRetrieving,
  isStreaming,
  deepSearch,
  hasWebSource
}: {
  steps: SearchProgressEvent[];
  isRetrieving: boolean;
  isStreaming: boolean;
  deepSearch: boolean;
  hasWebSource: boolean;
}) {
  const [manualOpen, setManualOpen] = useState<boolean | null>(null);
  const expanded = manualOpen ?? isRetrieving;
  const pageCount = steps
    .filter((step) => step.phase === 'read_page' && step.status === 'done')
    .reduce((sum, step) => sum + (typeof step.count === 'number' ? Math.max(0, step.count) : 1), 0);
  const grouped = groupProgressSteps(steps);
  const hasWebSearch =
    hasWebSource ||
    grouped.webQueries.length > 0 ||
    steps.some(
      (step) =>
        step.phase === 'read_page' ||
        step.stepId === 'r1-web-fallback' ||
        /联网/.test((step.title || '').trim())
    );

  const ariaLabel = deepSearch ? '深度思考过程' : '资料检索过程';
  const headerLabel = deepSearch
    ? isRetrieving
      ? '正在深度思考…'
      : isStreaming
        ? '已深度思考'
        : pageCount > 0
          ? `已深度思考 · 查阅 ${pageCount} 篇网页`
          : '已深度思考'
    : isRetrieving
      ? '正在检索资料…'
      : isStreaming
        ? hasWebSearch
          ? '已联网检索'
          : '已完成资料检索'
        : hasWebSearch
          ? pageCount > 0
            ? `已联网检索 · 查阅 ${pageCount} 篇网页`
            : '已联网检索'
          : '已完成资料检索';

  return (
    <section className={`search-progress-panel ${expanded ? 'expanded' : 'collapsed'}`} aria-label={ariaLabel}>
      <button
        type="button"
        className="search-progress-header"
        aria-expanded={expanded}
        onClick={() => setManualOpen(!expanded)}
      >
        <span className={`search-progress-spark ${isRetrieving ? 'active' : 'done'}`} aria-hidden="true">✦</span>
        <span className="search-progress-summary">{headerLabel}</span>
        <span className="search-progress-chevron" aria-hidden="true">{expanded ? '▾' : '▸'}</span>
      </button>
      {expanded && steps.length > 0 ? (
        <div className="search-progress-timeline">
          {grouped.webQueries.length > 0 ? (
            <div className="trace-group">
              <div className="trace-group-label">联网搜索</div>
              <div className="trace-chips">
                {grouped.webQueries.map((q) => (
                  <span key={q} className="trace-chip">⌕ {q}</span>
                ))}
              </div>
            </div>
          ) : null}

          {grouped.internalQueries.length > 0 ? (
            <div className="trace-group">
              <div className="trace-group-label">站内核对</div>
              <div className="trace-chips">
                {grouped.internalQueries.map((q) => (
                  <span key={q} className="trace-chip internal">{q}</span>
                ))}
              </div>
            </div>
          ) : null}

          {grouped.otherSteps.length > 0 ? (
            <ol className="search-progress-steps">
              {grouped.otherSteps.map((step, index) => (
                <li key={step.stepId || `${step.phase}-${index}`} className={`search-progress-step ${step.status}`}>
                  <span className="step-icon" aria-hidden="true">{phaseIcon(step.phase, step.status)}</span>
                  <div className="step-body">
                    <div className="step-title-row">
                      <span className="step-title">{step.title}</span>
                      {step.domain ? <span className="step-domain-pill">{step.domain}</span> : null}
                    </div>
                    {step.detail ? <div className="step-detail">{step.detail}</div> : null}
                  </div>
                </li>
              ))}
            </ol>
          ) : null}
        </div>
      ) : null}
    </section>
  );
}

function CitationSourcesBar({ citations }: { citations: CitationItem[] }) {
  const [expanded, setExpanded] = useState(false);
  const previewDomains = Array.from(
    new Set(citations.map((item) => item.domain || sourceBadgeLabel(item)))
  ).slice(0, 3);
  const remainingCount = Math.max(0, citations.length - previewDomains.length);

  return (
    <div className={`citation-sources-bar ${expanded ? 'expanded' : 'collapsed'}`} aria-label="参考资料来源">
      <button
        type="button"
        className="citation-sources-toggle"
        aria-expanded={expanded}
        onClick={() => setExpanded((current) => !current)}
      >
        <span className="citation-sources-heading">参考来源（{citations.length}）</span>
        <span className="citation-sources-preview">
          {previewDomains.map((label) => (
            <span key={label} className="citation-preview-pill">{label}</span>
          ))}
          {remainingCount > 0 ? <span className="citation-preview-more">+{remainingCount}</span> : null}
        </span>
        <span className="citation-sources-chevron" aria-hidden="true">{expanded ? '▾' : '▸'}</span>
      </button>
      {expanded ? (
        <div className="citation-sources-list">
          {citations.map((item) => {
            const external = isSafeExternalUrl(item.url);
            const inner = (
              <>
                <span className="citation-card-top">
                  <span className="citation-card-index">{item.index}</span>
                  <span className="citation-card-source">{sourceBadgeLabel(item)}</span>
                </span>
                <strong className="citation-card-title">{item.title}</strong>
                {item.snippet ? <span className="citation-card-snippet">{item.snippet}</span> : null}
              </>
            );

            return external ? (
              <a
                key={`${item.id}-${item.index}`}
                className="citation-source-card"
                href={item.url}
                target="_blank"
                rel="noopener noreferrer"
              >
                {inner}
              </a>
            ) : (
              <div key={`${item.id}-${item.index}`} className="citation-source-card internal">
                {inner}
              </div>
            );
          })}
        </div>
      ) : null}
    </div>
  );
}

function CopyIcon() {
  return (
    <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <rect x="9" y="9" width="13" height="13" rx="2" ry="2" />
      <path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1" />
    </svg>
  );
}

function CheckIcon() {
  return (
    <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <polyline points="20 6 9 17 4 12" />
    </svg>
  );
}

function ThumbUpIcon({ filled }: { filled: boolean }) {
  return (
    <svg width="15" height="15" viewBox="0 0 24 24" fill={filled ? 'currentColor' : 'none'} stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <path d="M7 10v12" />
      <path d="M15 5.88 14 10h5.83a2 2 0 0 1 1.92 2.56l-2.33 8A2 2 0 0 1 17.5 22H4a2 2 0 0 1-2-2v-8a2 2 0 0 1 2-2h2.76a2 2 0 0 0 1.79-1.11L12 2a3.13 3.13 0 0 1 3 3.88Z" />
    </svg>
  );
}

function ThumbDownIcon({ filled }: { filled: boolean }) {
  return (
    <svg width="15" height="15" viewBox="0 0 24 24" fill={filled ? 'currentColor' : 'none'} stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <path d="M17 14V2" />
      <path d="M9 18.12 10 14H4.17a2 2 0 0 1-1.92-2.56l2.33-8A2 2 0 0 1 6.5 2H20a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2h-2.76a2 2 0 0 0-1.79 1.11L12 22a3.13 3.13 0 0 1-3-3.88Z" />
    </svg>
  );
}

function MessageFeedbackBar({
  message,
  onFeedback
}: {
  message: ConversationMessage;
  onFeedback: (messageId: string, rating: ChatFeedbackRating, reason?: ChatFeedbackReason) => void;
}) {
  const current = message.feedback;
  const [showReasons, setShowReasons] = useState(false);
  const [copied, setCopied] = useState(false);

  function handleRate(rating: 'up' | 'down') {
    if (current?.rating === rating) {
      setShowReasons(false);
      onFeedback(message.id, 'none', '');
      return;
    }
    if (rating === 'down') {
      setShowReasons(true);
      onFeedback(message.id, 'down', '');
    } else {
      setShowReasons(false);
      onFeedback(message.id, 'up', '');
    }
  }

  function handleCopy() {
    if (typeof navigator !== 'undefined' && navigator.clipboard?.writeText) {
      void navigator.clipboard.writeText(message.content).catch(() => {});
    }
    setCopied(true);
    window.setTimeout(() => setCopied(false), 1500);
  }

  return (
    <div className="message-feedback-wrap" aria-label="回答反馈">
      <div className="message-feedback-bar">
        <button
          type="button"
          className={`feedback-icon-btn ${copied ? 'active-copy' : ''}`}
          title={copied ? '已复制' : '复制回答'}
          aria-label={copied ? '已复制' : '复制回答'}
          onClick={handleCopy}
        >
          {copied ? <CheckIcon /> : <CopyIcon />}
        </button>
        <button
          type="button"
          className={`feedback-icon-btn ${current?.rating === 'up' ? 'active-up' : ''}`}
          title="有帮助"
          aria-pressed={current?.rating === 'up'}
          aria-label="赞同该回答"
          onClick={() => handleRate('up')}
        >
          <ThumbUpIcon filled={current?.rating === 'up'} />
        </button>
        <button
          type="button"
          className={`feedback-icon-btn ${current?.rating === 'down' ? 'active-down' : ''}`}
          title="没解决"
          aria-pressed={current?.rating === 'down'}
          aria-label="点踩该回答"
          onClick={() => handleRate('down')}
        >
          <ThumbDownIcon filled={current?.rating === 'down'} />
        </button>
        {current ? <span className="feedback-thanks">已反馈</span> : null}
      </div>
      {showReasons && current?.rating === 'down' ? (
        <div className="feedback-reason-chips" role="group" aria-label="选择不满意原因">
          {FEEDBACK_REASONS.map((item) => (
            <button
              key={item.value}
              type="button"
              className={`feedback-reason-chip ${current.reason === item.value ? 'active' : ''}`}
              aria-pressed={current.reason === item.value}
              onClick={() => onFeedback(message.id, 'down', item.value)}
            >
              {item.label}
            </button>
          ))}
        </div>
      ) : null}
    </div>
  );
}

export default function ChatMessageList({ messages, loading, onFeedback }: Props) {
  const lastAssistantMessageId = [...messages].reverse().find((message) => message.role === 'assistant')?.id;

  return (
    <div className="message-list">
      {messages.map((message) => {
        const isStreamingAssistant = loading && message.role === 'assistant' && message.id === lastAssistantMessageId;
        const progressSteps = message.progress ?? [];
        const showProgressPanel =
          message.role === 'assistant' && (progressSteps.length > 0 || (isStreamingAssistant && Boolean(message.deepSearch)));
        const isRetrieving = isStreamingAssistant && !message.content;
        const citations = message.citations ?? [];
        const citationsByIndex = new Map<number, CitationItem>(citations.map((item) => [item.index, item]));

        const markdownText =
          isStreamingAssistant && !message.content
            ? message.deepSearch
              ? '正在深度检索与阅读网页资料…'
              : '正在生成…'
            : isStreamingAssistant
              ? stripStreamingCitations(normalizeAssistantContent(message.content))
              : injectCitationLinks(normalizeAssistantContent(message.content), citations);

        return (
          <article
            key={message.id}
            className={`message-row ${message.role}`}
            role={isStreamingAssistant ? 'status' : undefined}
            aria-live={isStreamingAssistant ? 'polite' : undefined}
            aria-busy={isStreamingAssistant ? true : undefined}
          >
            {message.role === 'assistant' ? <div className="avatar">盒</div> : null}
            <div className="message-bubble">
              {message.role === 'assistant' ? (
                <>
                  {showProgressPanel ? (
                    <SearchProgressPanel
                      steps={progressSteps}
                      isRetrieving={isRetrieving}
                      isStreaming={isStreamingAssistant}
                      deepSearch={Boolean(message.deepSearch)}
                      hasWebSource={citations.some((item) => item.source === 'web')}
                    />
                  ) : null}
                  <div className="message-markdown">
                    <Streamdown
                      mode={isStreamingAssistant ? 'streaming' : 'static'}
                      parseIncompleteMarkdown={isStreamingAssistant}
                      isAnimating={isStreamingAssistant}
                      components={{
                        a: ({ href, children, ...rest }: ComponentPropsWithoutRef<'a'>) => {
                          if (href && href.startsWith(CITE_HASH_PREFIX)) {
                            const citeIndex = Number(href.slice(CITE_HASH_PREFIX.length));
                            const citation = citationsByIndex.get(citeIndex);
                            if (citation) {
                              const external = isSafeExternalUrl(citation.url);
                              return (
                                <span className="citation-inline-wrap">
                                  {external ? (
                                    <a
                                      className="citation-badge"
                                      href={citation.url}
                                      target="_blank"
                                      rel="noopener noreferrer"
                                      aria-label={`引用 ${citation.index}：${citation.title}`}
                                    >
                                      {citation.index}
                                    </a>
                                  ) : (
                                    <span
                                      className="citation-badge internal"
                                      tabIndex={0}
                                      aria-label={`引用 ${citation.index}：${citation.title}`}
                                    >
                                      {citation.index}
                                    </span>
                                  )}
                                  <span className="citation-popover" role="tooltip">
                                    <span className="citation-popover-source">{sourceBadgeLabel(citation)}</span>
                                    <strong className="citation-popover-title">{citation.title}</strong>
                                    {citation.snippet ? (
                                      <span className="citation-popover-snippet">{citation.snippet}</span>
                                    ) : null}
                                  </span>
                                </span>
                              );
                            }
                          }
                          if (isSafeExternalUrl(href)) {
                            return (
                              <a href={href} target="_blank" rel="noopener noreferrer" {...rest}>
                                {children}
                              </a>
                            );
                          }
                          return <span>{children}</span>;
                        }
                      }}
                    >
                      {markdownText}
                    </Streamdown>
                  </div>
                  {!isStreamingAssistant && citations.length > 0 ? <CitationSourcesBar citations={citations} /> : null}
                  {!isStreamingAssistant && message.content && onFeedback ? (
                    <MessageFeedbackBar message={message} onFeedback={onFeedback} />
                  ) : null}
                </>
              ) : (
                <div className="message-text">{message.content}</div>
              )}
            </div>
          </article>
        );
      })}
      {loading && messages.length === 0 ? (
        <article className="message-row assistant" role="status" aria-live="polite" aria-busy="true">
          <div className="avatar">盒</div>
          <div className="message-bubble">
            <div className="message-text">正在生成中...</div>
          </div>
        </article>
      ) : null}
    </div>
  );
}
