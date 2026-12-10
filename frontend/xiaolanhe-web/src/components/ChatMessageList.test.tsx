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
    const toggleBtn = screen.getByRole('button', { name: /精读网页正文：紫云山全支线/ });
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

    const collapsedToggle = screen.getByRole('button', { name: /已完成深度检索/ });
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
    expect(screen.getByText('参考来源（2）')).toBeInTheDocument();
  });
});
