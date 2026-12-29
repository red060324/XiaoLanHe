import { cleanup, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it } from 'vitest';
import { SafeMarkdown, formatPostExcerpt, toSafeHttpUrl, toSafeHttpsUrl } from './markdown';

afterEach(() => {
  cleanup();
});

describe('formatPostExcerpt', () => {
  it('prefers explicit curated summary over raw content', () => {
    expect(
      formatPostExcerpt({
        summary: '  精选摘要内容  ',
        content: '### 标题\n\n**正文**内容'
      })
    ).toBe('精选摘要内容');
  });

  it('strips Markdown tokens safely while keeping HTML as plain text', () => {
    const content = [
      '## 更新要点',
      '',
      '> **重点**：按 [T] 键高亮管道，详见 [官方文档](https://store.steampowered.com/app/457140)',
      '---',
      '- 第一项 `code_val`',
      '1. *斜体说明*',
      '```bash',
      'echo hello',
      '```',
      '<script>alert(1)</script>'
    ].join('\n');

    const excerpt = formatPostExcerpt({ content });
    expect(excerpt).toContain('更新要点');
    expect(excerpt).toContain('重点：按 [T] 键高亮管道，详见 官方文档');
    expect(excerpt).toContain('第一项 code_val');
    expect(excerpt).toContain('斜体说明');
    expect(excerpt).toContain('<script>alert(1)</script>');
    expect(excerpt).not.toContain('**');
    expect(excerpt).not.toContain('---');
    expect(excerpt).not.toContain('```');
    expect(excerpt).not.toContain('https://store.steampowered.com');
  });
});

describe('URL protocol validators', () => {
  it('validates http/https and strict https URLs', () => {
    expect(toSafeHttpUrl('https://store.steampowered.com/app/413150')).toBe('https://store.steampowered.com/app/413150');
    expect(toSafeHttpUrl('http://example.com/a')).toBe('http://example.com/a');
    expect(toSafeHttpUrl('javascript:alert(1)')).toBeNull();
    expect(toSafeHttpUrl('data:text/html,<script>alert(1)</script>')).toBeNull();
    expect(toSafeHttpUrl('vbscript:msgbox(1)')).toBeNull();
    expect(toSafeHttpUrl('//evil.example/x')).toBeNull();

    expect(toSafeHttpsUrl('https://steamcommunity.com/profiles/1/recommended/413150/')).toBe(
      'https://steamcommunity.com/profiles/1/recommended/413150/'
    );
    expect(toSafeHttpsUrl('http://steamcommunity.com/profiles/1/recommended/413150/')).toBeNull();
    expect(toSafeHttpsUrl('https://user:pass@example.com/a')).toBeNull();
    expect(toSafeHttpsUrl('javascript:alert(1)')).toBeNull();
  });
});

describe('SafeMarkdown', () => {
  it('renders horizontal rules, inline code precedence over URLs, safe links, and rejects dangerous schemes', () => {
    const md = [
      '第一段正文',
      '---',
      '代码里的链接 `https://example.com/in-code` 保持纯文本。',
      '支持 [Steam 商店](https://store.steampowered.com/app/413150) 与 [普通链接](http://example.com/doc)。',
      '拦截 [JS](javascript:alert(1))、[Data](data:text/html,hi)、[VBS](vbscript:msgbox(1)) 与 [相对协议](//evil.example/p)。',
      '裸链接：详见https://example.com/guide?a=1&b=2点击查看，来源（https://store.steampowered.com/news/app/457140）以及 (https://example.com/ref)。'
    ].join('\n');

    const { container } = render(<SafeMarkdown content={md} />);

    expect(container.querySelectorAll('hr.xlh-md-hr')).toHaveLength(1);

    const code = container.querySelector('code');
    expect(code?.textContent).toBe('https://example.com/in-code');
    expect(code?.querySelector('a')).toBeNull();

    const links = Array.from(container.querySelectorAll('a.xlh-md-link'));
    expect(links.map((a) => a.getAttribute('href'))).toEqual([
      'https://store.steampowered.com/app/413150',
      'http://example.com/doc',
      'https://example.com/guide?a=1&b=2',
      'https://store.steampowered.com/news/app/457140',
      'https://example.com/ref'
    ]);
    for (const link of links) {
      expect(link).toHaveAttribute('target', '_blank');
      expect(link).toHaveAttribute('rel', 'noopener noreferrer');
    }

    // Dangerous schemes degraded to plain text without <a> elements.
    expect(screen.getByText(/拦截 JS、Data、VBS 与 相对协议/)).toBeInTheDocument();
    expect(container.querySelector('a[href^="javascript:"]')).toBeNull();
    expect(container.querySelector('a[href^="data:"]')).toBeNull();
    expect(container.querySelector('a[href^="//"]')).toBeNull();

    // Chinese text and closing parens are preserved outside the <a> tags.
    expect(container.textContent).toContain('详见https://example.com/guide?a=1&b=2点击查看');
    expect(container.textContent).toContain('来源（https://store.steampowered.com/news/app/457140）');
    expect(container.textContent).toContain('(https://example.com/ref)。');
  });
});
