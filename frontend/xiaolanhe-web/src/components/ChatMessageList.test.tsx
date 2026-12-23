import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it } from 'vitest';
import type { ConversationMessage } from '../lib/conversationStore';
import ChatMessageList from './ChatMessageList';

const liveStatusSelector = '[role="status"], [aria-live="polite"]';

function getMessageRow(content: string): HTMLElement {
  const row = screen.getByText(content).closest('article');
  if (!(row instanceof HTMLElement)) {
    throw new Error(`No message row found for: ${content}`);
  }
  return row;
}

function findSelfOrDescendant(row: HTMLElement, selector: string): HTMLElement | null {
  return row.matches(selector)
    ? row
    : row.querySelector<HTMLElement>(selector);
}

afterEach(cleanup);

describe('ChatMessageList', () => {
  it('exposes only the streaming assistant response as a polite busy status', () => {
    const messages: ConversationMessage[] = [
      { id: 'assistant-history', role: 'assistant', content: 'Earlier assistant answer' },
      { id: 'user-follow-up', role: 'user', content: 'Follow-up question' },
      { id: 'assistant-active', role: 'assistant', content: 'Current assistant answer' }
    ];
    const view = render(<ChatMessageList messages={messages} loading />);

    const historicalRow = getMessageRow('Earlier assistant answer');
    const streamingRow = getMessageRow('Current assistant answer');
    const streamingStatus = findSelfOrDescendant(streamingRow, liveStatusSelector);

    expect(streamingStatus).not.toBeNull();
    expect(streamingStatus).toHaveAttribute('aria-busy', 'true');
    expect(findSelfOrDescendant(historicalRow, liveStatusSelector)).toBeNull();
    expect(screen.queryAllByRole('alert')).toHaveLength(0);

    view.rerender(<ChatMessageList messages={messages} loading={false} />);

    const completedRow = getMessageRow('Current assistant answer');
    const completedStatus = findSelfOrDescendant(completedRow, liveStatusSelector);

    expect(findSelfOrDescendant(completedRow, '[aria-busy="true"]')).toBeNull();
    if (completedStatus) {
      expect(completedStatus).toHaveAttribute('aria-busy', 'false');
    }
  });

  it('expands deep search progress while retrieving and auto-collapses once text streams', () => {
    const progressSteps = [
      { stepId: 's1', phase: 'decompose', status: 'done', round: 0, title: '已拆解为 2 个研究子问题' },
      { stepId: 's2', phase: 'read_page', status: 'done', round: 1, domain: 'gamersky.com', title: '精读网页正文：紫云山全支线' }
    ];
    const retrievingMessages: ConversationMessage[] = [
      { id: 'u1', role: 'user', content: '紫云山怎么进' },
      { id: 'a1', role: 'assistant', content: '', deepSearch: true, progress: progressSteps }
    ];

    const view = render(<ChatMessageList messages={retrievingMessages} loading />);
    const toggleBtn = screen.getByRole('button', { name: /正在深度思考/ });
    expect(toggleBtn).toHaveAttribute('aria-expanded', 'true');
    expect(screen.getByText('已拆解为 2 个研究子问题')).toBeInTheDocument();
    expect(screen.getByText('gamersky.com')).toBeInTheDocument();

    const streamingAnswerMessages: ConversationMessage[] = [
      { id: 'u1', role: 'user', content: '紫云山怎么进' },
      {
        id: 'a1',
        role: 'assistant',
        content: '需要先击败黑手道人 [1]，注意危险链接 [2]。',
        deepSearch: true,
        progress: progressSteps,
        citations: [
          {
            index: 1,
            id: 'ev_1',
            source: 'web',
            title: '紫云山全支线攻略',
            url: 'https://www.gamersky.com/ziyun',
            domain: 'gamersky.com',
            snippet: '两次击败黑手道人后进入壁画。'
          },
          {
            index: 2,
            id: 'ev_2',
            source: 'web',
            title: '不安全协议来源',
            url: 'javascript:alert(1)',
            snippet: '不得渲染为可点击外链'
          }
        ]
      }
    ];

    view.rerender(<ChatMessageList messages={streamingAnswerMessages} loading={false} />);

    const collapsedToggle = screen.getByRole('button', { name: /已深度思考/ });
    expect(collapsedToggle).toHaveAttribute('aria-expanded', 'false');

    // Manual toggle re-opens the trace panel.
    fireEvent.click(collapsedToggle);
    expect(collapsedToggle).toHaveAttribute('aria-expanded', 'true');
    expect(screen.getByText('已拆解为 2 个研究子问题')).toBeInTheDocument();

    // Valid http/https citation renders target="_blank" rel="noopener noreferrer", while javascript: never renders href.
    const validBadge = screen.getByRole('link', { name: '引用 1：紫云山全支线攻略' });
    expect(validBadge).toHaveAttribute('href', 'https://www.gamersky.com/ziyun');
    expect(validBadge).toHaveAttribute('target', '_blank');
    expect(validBadge).toHaveAttribute('rel', 'noopener noreferrer');

    expect(screen.queryByRole('link', { name: '引用 2：不安全协议来源' })).toBeNull();
    expect(screen.getByLabelText('引用 2：不安全协议来源')).toBeInTheDocument();

    // Bottom citation sources bar defaults collapsed and expands on click.
    const sourcesToggle = screen.getByRole('button', { name: /参考来源（2）/ });
    expect(sourcesToggle).toHaveAttribute('aria-expanded', 'false');
    fireEvent.click(sourcesToggle);
    expect(sourcesToggle).toHaveAttribute('aria-expanded', 'true');
  });

  it('normalizes glued asterisk bullets and 4-space indented sub-bullets without leaking raw cite links into code blocks', () => {
    const messages: ConversationMessage[] = [
      {
        id: 'a-fmt',
        role: 'assistant',
        content:
          '3. 排位赛与计分系统* 段位结构：排位赛共分为6个大段 [1]。\n    * 比赛早期的击杀比晚期更有价值 [1]。 * 仅靠缩圈苟到前5名获得的RP极少 [1]。',
        citations: [
          {
            index: 1,
            id: 'ev_1',
            source: 'web',
            title: 'Apex 核心机制',
            url: 'https://sovisgames.com/zh/posts/apex-legends-core-mechanics/',
            domain: 'sovisgames.com'
          }
        ]
      }
    ];

    const { container } = render(<ChatMessageList messages={messages} loading={false} />);
    expect(container.textContent).not.toContain('#xlh-cite-');
    expect(container.querySelector('pre')).toBeNull();
    expect(screen.getAllByRole('link', { name: '引用 1：Apex 核心机制' })).toHaveLength(3);
  });

  it('hides inline citations and source bar while streaming and reveals them once complete', () => {
    const messages: ConversationMessage[] = [
      {
        id: 'a-stream',
        role: 'assistant',
        content: 'Apex Legends 支持三人小队大逃杀 [1]，包含 Mixtape 混战模式 [2]。',
        citations: [
          { index: 1, id: 'ev_1', source: 'web', title: 'EA Official', url: 'https://help.ea.com/apex', domain: 'help.ea.com' },
          { index: 2, id: 'ev_2', source: 'web', title: 'Apex Wiki', url: 'https://apexlegends.wiki.gg', domain: 'apexlegends.wiki.gg' }
        ]
      }
    ];

    const { rerender, container } = render(<ChatMessageList messages={messages} loading={true} />);
    expect(container.textContent).not.toContain('[1]');
    expect(container.textContent).not.toContain('[2]');
    expect(screen.queryByRole('link', { name: /引用 1/ })).toBeNull();
    expect(screen.queryByRole('button', { name: /参考来源/ })).toBeNull();

    rerender(<ChatMessageList messages={messages} loading={false} />);
    expect(screen.getByRole('link', { name: '引用 1：EA Official' })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: '引用 2：Apex Wiki' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /参考来源（2）/ })).toBeInTheDocument();
  });

  it('supports thumbs-up, thumbs-down, and dislike reason feedback after streaming finishes', () => {
    const calls: Array<{ id: string; rating: string; reason?: string }> = [];
    const onFeedback = (id: string, rating: 'up' | 'down' | 'none', reason?: string) => {
      calls.push({ id, rating, reason });
    };
    const baseMsg: ConversationMessage = {
      id: 'a-fb',
      role: 'assistant',
      content: 'Apex Legends 是免费大逃杀射击游戏。'
    };

    // Hidden while streaming
    const { rerender } = render(<ChatMessageList messages={[baseMsg]} loading={true} onFeedback={onFeedback} />);
    expect(screen.queryByRole('button', { name: '赞同该回答' })).toBeNull();

    // Visible once complete; clicking again cancels
    rerender(<ChatMessageList messages={[baseMsg]} loading={false} onFeedback={onFeedback} />);
    fireEvent.click(screen.getByRole('button', { name: '赞同该回答' }));
    expect(calls[0]).toEqual({ id: 'a-fb', rating: 'up', reason: '' });

    rerender(
      <ChatMessageList
        messages={[{ ...baseMsg, feedback: { rating: 'up' } }]}
        loading={false}
        onFeedback={onFeedback}
      />
    );
    fireEvent.click(screen.getByRole('button', { name: '赞同该回答' }));
    expect(calls[1]).toEqual({ id: 'a-fb', rating: 'none', reason: '' });

    // Clicking dislike reveals reason chips
    fireEvent.click(screen.getByRole('button', { name: '点踩该回答' }));
    rerender(
      <ChatMessageList
        messages={[{ ...baseMsg, feedback: { rating: 'down' } }]}
        loading={false}
        onFeedback={onFeedback}
      />
    );
    fireEvent.click(screen.getByRole('button', { name: '信息不准确' }));
    expect(calls[calls.length - 1]).toEqual({ id: 'a-fb', rating: 'down', reason: 'inaccurate' });
  });

  it('distinguishes T4 deep search from T2/T1 normal retrieval across retrieving, streaming, completed, and undefined deepSearch states', () => {
    // 1. T4 deepSearch=true: retrieving -> streaming -> completed with step.count aggregation (ignoring degraded/count:0)
    const t4Steps = [
      { stepId: 'd1', phase: 'decompose', status: 'done', round: 0, title: '已拆解为 2 个子问题' },
      { stepId: 'd2', phase: 'read_page', status: 'done', round: 1, count: 2, title: '批量精读 2 篇网页' },
      { stepId: 'd3', phase: 'read_page', status: 'done', round: 2, title: '单篇精读网页' },
      { stepId: 'd4', phase: 'read_page', status: 'degraded', round: 2, count: 0, title: '网页正文受限' }
    ];
    const t4View = render(
      <ChatMessageList
        messages={[{ id: 't4-a', role: 'assistant', content: '', deepSearch: true, progress: t4Steps }]}
        loading={true}
      />
    );
    expect(screen.getByLabelText('深度思考过程')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /正在深度思考…/ })).toHaveAttribute('aria-expanded', 'true');

    // T4 streaming (loading=true with non-empty content) auto-collapses with 已深度思考
    t4View.rerender(
      <ChatMessageList
        messages={[{ id: 't4-a', role: 'assistant', content: '流式输出中…', deepSearch: true, progress: t4Steps }]}
        loading={true}
      />
    );
    expect(screen.getByRole('button', { name: /^✦?\s*已深度思考\s*▸?$/ })).toHaveAttribute('aria-expanded', 'false');

    // T4 completed aggregates count: 2 + 1 = 3 (degraded/count:0 excluded)
    t4View.rerender(
      <ChatMessageList
        messages={[{ id: 't4-a', role: 'assistant', content: '最终深度分析', deepSearch: true, progress: t4Steps }]}
        loading={false}
      />
    );
    expect(screen.getByRole('button', { name: /已深度思考 · 查阅 3 篇网页/ })).toBeInTheDocument();
    t4View.unmount();

    // 2. T2 normal mode (deepSearch=false AND deepSearch=undefined): batch read_page count:2 + degraded excluded
    for (const deepFlag of [false, undefined] as const) {
      const t2BatchSteps = [
        { stepId: 'r1-plan', phase: 'decompose', status: 'done', round: 1, title: '已完成意图识别与检索规划（2 条子查询）' },
        { stepId: 'r1-search', phase: 'search', status: 'done', round: 1, count: 8, title: '多源并行检索完成（命中 8 条资料）' },
        { stepId: 'r1-fast-read', phase: 'read_page', status: 'done', round: 1, count: 2, title: '高权威网页快速精读完成（成功 2/2 篇）' },
        { stepId: 'r1-bad', phase: 'read_page', status: 'degraded', round: 1, count: 0, title: '高权威网页正文受限，已保留搜索摘要' }
      ];
      const v = render(
        <ChatMessageList
          messages={[{ id: 't2-batch', role: 'assistant', content: '', deepSearch: deepFlag, progress: t2BatchSteps }]}
          loading={true}
        />
      );
      expect(screen.getByLabelText('资料检索过程')).toBeInTheDocument();
      expect(screen.queryByLabelText('深度思考过程')).toBeNull();
      expect(screen.getByRole('button', { name: /正在检索资料…/ })).toHaveAttribute('aria-expanded', 'true');

      v.rerender(
        <ChatMessageList
          messages={[{ id: 't2-batch', role: 'assistant', content: '正在流式撰写…', deepSearch: deepFlag, progress: t2BatchSteps }]}
          loading={true}
        />
      );
      expect(screen.getByRole('button', { name: /已联网检索/ })).toHaveAttribute('aria-expanded', 'false');

      v.rerender(
        <ChatMessageList
          messages={[{ id: 't2-batch', role: 'assistant', content: '完整回答', deepSearch: deepFlag, progress: t2BatchSteps }]}
          loading={false}
        />
      );
      expect(screen.getByRole('button', { name: /已联网检索 · 查阅 2 篇网页/ })).toBeInTheDocument();
      v.unmount();
    }

    // 3. T2 raw_content happy path (no read_page step, web citation present) -> 已联网检索
    const t2RawSteps = [
      { stepId: 'r1-plan', phase: 'decompose', status: 'done', round: 1, title: '已完成意图识别与检索规划（2 条子查询）' },
      { stepId: 'r1-search', phase: 'search', status: 'done', round: 1, count: 8, title: '多源并行检索完成（命中 8 条资料）' }
    ];
    const t2RawView = render(
      <ChatMessageList
        messages={[
          {
            id: 't2-raw',
            role: 'assistant',
            content: '基于官网正文整理 [1]。',
            deepSearch: false,
            progress: t2RawSteps,
            citations: [
              { index: 1, id: 'ev_1', source: 'web', title: 'EA Official', url: 'https://www.ea.com/news', domain: 'ea.com' }
            ]
          }
        ]}
        loading={false}
      />
    );
    expect(screen.getByRole('button', { name: /已联网检索/ })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /查阅/ })).toBeNull();
    t2RawView.unmount();

    // 4. T1 pure local catalog (t1-catalog, no web citations) -> streaming AND completed both show 已完成资料检索 (no flicker)
    const t1Steps = [
      { stepId: 't1-catalog', phase: 'search', status: 'done', round: 1, count: 1, title: '游戏目录与价格核查完成（命中 1 条资料）' }
    ];
    const t1View = render(
      <ChatMessageList
        messages={[{ id: 't1-a', role: 'assistant', content: '国区现价 268 元…', deepSearch: false, progress: t1Steps }]}
        loading={true}
      />
    );
    expect(screen.getByLabelText('资料检索过程')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /已完成资料检索/ })).toHaveAttribute('aria-expanded', 'false');

    t1View.rerender(
      <ChatMessageList
        messages={[{ id: 't1-a', role: 'assistant', content: '国区现价 268 元。', deepSearch: false, progress: t1Steps }]}
        loading={false}
      />
    );
    expect(screen.getByRole('button', { name: /已完成资料检索/ })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /已联网检索/ })).toBeNull();
  });
});
