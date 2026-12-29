import { Fragment, ReactNode } from 'react';

const HR_LINE_RE = /^\s*(?:---+|\*\*\*+|___+)\s*$/;
const INLINE_PATTERN =
  /(`[^`]+`|\*\*[^*\n]+\*\*|\[[^\]]+\]\((?:[^()\s]|\([^()\s]*\))+\)|https?:\/\/[A-Za-z0-9\-._~:/?#[\]@!$&'()*+,;=%]+|\*[^*\n]+\*)/g;
const TRAILING_PUNCT_RE = /[）)】\]》>。、；，.,!?"']$/;

export function toSafeHttpUrl(raw?: string | null): string | null {
  const trimmed = (raw ?? '').trim();
  if (!trimmed || trimmed.startsWith('//') || trimmed.includes('\\')) return null;
  if (/[\u0000-\u001f\u007f\s]/.test(trimmed)) return null;
  try {
    const parsed = new URL(trimmed);
    if ((parsed.protocol !== 'http:' && parsed.protocol !== 'https:') || !parsed.hostname) {
      return null;
    }
    return trimmed;
  } catch {
    return null;
  }
}

export function toSafeHttpsUrl(raw?: string | null): string | null {
  const trimmed = (raw ?? '').trim();
  if (!trimmed || trimmed.length > 2048 || trimmed.startsWith('//') || trimmed.includes('\\')) return null;
  if (/[\u0000-\u001f\u007f\s]/.test(trimmed)) return null;
  try {
    const parsed = new URL(trimmed);
    if (parsed.protocol !== 'https:' || !parsed.hostname || parsed.username || parsed.password) {
      return null;
    }
    return trimmed;
  } catch {
    return null;
  }
}

function splitBareUrlTrailing(rawUrl: string): { url: string; trailing: string } {
  let url = rawUrl;
  let trailing = '';
  while (url.length > 0 && TRAILING_PUNCT_RE.test(url)) {
    const last = url[url.length - 1];
    if (last === ')') {
      const opens = (url.match(/\(/g) ?? []).length;
      const closes = (url.match(/\)/g) ?? []).length;
      if (closes <= opens) break;
    }
    if (last === ']') {
      const opens = (url.match(/\[/g) ?? []).length;
      const closes = (url.match(/\]/g) ?? []).length;
      if (closes <= opens) break;
    }
    trailing = last + trailing;
    url = url.slice(0, -1);
  }
  return { url, trailing };
}

/**
 * Produces a clean plain-text card excerpt without using innerHTML.
 * Prefers explicit curated summary; otherwise strips Markdown syntax safely.
 */
export function formatPostExcerpt(post: { summary?: string | null; content?: string | null }): string {
  const summary = (post.summary ?? '').trim();
  if (summary) return summary;
  const raw = (post.content ?? '').replace(/\r\n/g, '\n').replace(/\r/g, '\n');
  if (!raw.trim()) return '';

  const lines = raw.split('\n');
  const plainLines: string[] = [];
  for (const line of lines) {
    const trimmed = line.trim();
    if (!trimmed) continue;
    if (trimmed.startsWith('```')) continue;
    if (HR_LINE_RE.test(trimmed)) continue;

    let clean = line
      .replace(/^\s*(?:>\s?)+/, '')
      .replace(/^\s*#{1,6}\s+/, '')
      .replace(/^\s*(?:[-*•]|\d+\.)\s+/, '');

    clean = clean
      .replace(/\[([^\]]+)\]\((?:[^()\s]|\([^()\s]*\))+\)/g, '$1')
      .replace(/`([^`]+)`/g, '$1')
      .replace(/\*\*([^*]+)\*\*/g, '$1')
      .replace(/__([^_]+)__/g, '$1')
      .replace(/\*([^*\n]+)\*/g, '$1')
      .trim();

    if (clean) plainLines.push(clean);
  }
  return plainLines.join(' ').replace(/\s+/g, ' ').trim();
}

function renderInline(text: string, keyPrefix: string): ReactNode[] {
  const nodes: ReactNode[] = [];
  const pattern = new RegExp(INLINE_PATTERN.source, 'g');
  let lastIndex = 0;
  let match: RegExpExecArray | null;
  let idx = 0;

  while ((match = pattern.exec(text)) !== null) {
    if (match.index > lastIndex) {
      nodes.push(text.slice(lastIndex, match.index));
    }
    const token = match[0];

    if (token.startsWith('`') && token.endsWith('`')) {
      // Inline code takes highest precedence: URLs inside code stay plain text.
      nodes.push(<code key={`${keyPrefix}-c-${idx}`}>{token.slice(1, -1)}</code>);
    } else if (token.startsWith('**') && token.endsWith('**')) {
      nodes.push(<strong key={`${keyPrefix}-b-${idx}`}>{token.slice(2, -2)}</strong>);
    } else if (token.startsWith('[')) {
      const linkMatch = token.match(/^\[([^\]]+)\]\(((?:[^()\s]|\([^()\s]*\))+)\)$/);
      if (linkMatch) {
        const label = linkMatch[1];
        const safeHref = toSafeHttpUrl(linkMatch[2]);
        if (safeHref) {
          nodes.push(
            <a
              key={`${keyPrefix}-a-${idx}`}
              href={safeHref}
              target="_blank"
              rel="noopener noreferrer"
              className="xlh-md-link"
            >
              {label}
            </a>
          );
        } else {
          nodes.push(label);
        }
      } else {
        nodes.push(token);
      }
    } else if (/^https?:\/\//i.test(token)) {
      const { url, trailing } = splitBareUrlTrailing(token);
      const safeHref = toSafeHttpUrl(url);
      if (safeHref) {
        nodes.push(
          <a
            key={`${keyPrefix}-u-${idx}`}
            href={safeHref}
            target="_blank"
            rel="noopener noreferrer"
            className="xlh-md-link"
          >
            {url}
          </a>
        );
        if (trailing) nodes.push(trailing);
      } else {
        nodes.push(token);
      }
    } else if (token.startsWith('*') && token.endsWith('*')) {
      nodes.push(<em key={`${keyPrefix}-i-${idx}`}>{token.slice(1, -1)}</em>);
    } else {
      nodes.push(token);
    }

    lastIndex = pattern.lastIndex;
    idx += 1;
  }
  if (lastIndex < text.length) {
    nodes.push(text.slice(lastIndex));
  }
  return nodes;
}

/**
 * Lightweight, zero-dependency, XSS-safe Markdown renderer (pure React nodes, no innerHTML).
 * Supports headings, horizontal rules, fenced code blocks, blockquotes, lists,
 * safe http/https links, bold, italic, and inline code.
 */
export function SafeMarkdown({ content }: { content: string }) {
  const lines = content.replace(/\r\n/g, '\n').replace(/\r/g, '\n').split('\n');
  const blocks: ReactNode[] = [];
  let i = 0;

  while (i < lines.length) {
    const line = lines[i];

    // Fenced code block
    if (line.trimStart().startsWith('```')) {
      const codeLines: string[] = [];
      i += 1;
      while (i < lines.length && !lines[i].trimStart().startsWith('```')) {
        codeLines.push(lines[i]);
        i += 1;
      }
      if (i < lines.length) i += 1;
      blocks.push(
        <pre key={`code-${i}`} className="xlh-md-pre">
          <code>{codeLines.join('\n')}</code>
        </pre>
      );
      continue;
    }

    // Blank line
    if (!line.trim()) {
      i += 1;
      continue;
    }

    // Horizontal rule
    if (HR_LINE_RE.test(line)) {
      blocks.push(<hr key={`hr-${i}`} className="xlh-md-hr" />);
      i += 1;
      continue;
    }

    // Headings
    const headingMatch = line.match(/^(#{1,3})\s+(.+)$/);
    if (headingMatch) {
      const level = headingMatch[1].length;
      const body = renderInline(headingMatch[2], `h-${i}`);
      if (level === 1) blocks.push(<h2 key={`h-${i}`} className="xlh-md-h1">{body}</h2>);
      else if (level === 2) blocks.push(<h3 key={`h-${i}`} className="xlh-md-h2">{body}</h3>);
      else blocks.push(<h4 key={`h-${i}`} className="xlh-md-h3">{body}</h4>);
      i += 1;
      continue;
    }

    // Blockquote
    if (line.trimStart().startsWith('>')) {
      const quoteLines: string[] = [];
      while (i < lines.length && lines[i].trimStart().startsWith('>')) {
        quoteLines.push(lines[i].trimStart().replace(/^>\s?/, ''));
        i += 1;
      }
      blocks.push(
        <blockquote key={`q-${i}`} className="xlh-md-quote">
          {quoteLines.map((ql, idx) => (
            <p key={idx}>{renderInline(ql, `q-${i}-${idx}`)}</p>
          ))}
        </blockquote>
      );
      continue;
    }

    // Unordered list
    if (/^\s*[-*•]\s+/.test(line)) {
      const items: string[] = [];
      while (i < lines.length && /^\s*[-*•]\s+/.test(lines[i])) {
        items.push(lines[i].replace(/^\s*[-*•]\s+/, ''));
        i += 1;
      }
      blocks.push(
        <ul key={`ul-${i}`} className="xlh-md-list">
          {items.map((item, idx) => (
            <li key={idx}>{renderInline(item, `ul-${i}-${idx}`)}</li>
          ))}
        </ul>
      );
      continue;
    }

    // Ordered list
    if (/^\s*\d+\.\s+/.test(line)) {
      const items: string[] = [];
      while (i < lines.length && /^\s*\d+\.\s+/.test(lines[i])) {
        items.push(lines[i].replace(/^\s*\d+\.\s+/, ''));
        i += 1;
      }
      blocks.push(
        <ol key={`ol-${i}`} className="xlh-md-list">
          {items.map((item, idx) => (
            <li key={idx}>{renderInline(item, `ol-${i}-${idx}`)}</li>
          ))}
        </ol>
      );
      continue;
    }

    // Paragraph (consecutive non-blank, non-special lines)
    const paraLines: string[] = [];
    while (
      i < lines.length &&
      lines[i].trim() !== '' &&
      !lines[i].trimStart().startsWith('```') &&
      !HR_LINE_RE.test(lines[i]) &&
      !lines[i].trimStart().startsWith('>') &&
      !/^#{1,3}\s+/.test(lines[i]) &&
      !/^\s*[-*•]\s+/.test(lines[i]) &&
      !/^\s*\d+\.\s+/.test(lines[i])
    ) {
      paraLines.push(lines[i]);
      i += 1;
    }
    blocks.push(
      <p key={`p-${i}`} className="xlh-md-p">
        {paraLines.map((pl, idx) => (
          <Fragment key={idx}>
            {idx > 0 ? <br /> : null}
            {renderInline(pl, `p-${i}-${idx}`)}
          </Fragment>
        ))}
      </p>
    );
  }

  return <div className="xlh-md-body">{blocks}</div>;
}
