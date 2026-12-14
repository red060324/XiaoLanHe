import { FormEvent, KeyboardEvent, lazy, Suspense, useEffect, useRef } from 'react';
import type { ChatFeedbackRating, ChatFeedbackReason } from '../lib/api';
import type { ConversationRecord } from '../lib/conversationStore';
import { IconClose, IconMaximize, IconPlus, IconSparkles } from './ui/primitives';

const ChatMessageList = lazy(() => import('./ChatMessageList'));

export type CopilotContextHint = {
  kind: 'game' | 'post';
  title: string;
  suggestions: Array<{ label: string; prompt: string }>;
};

type Props = {
  open: boolean;
  conversation: ConversationRecord | undefined;
  input: string;
  deepSearch: boolean;
  loading: boolean;
  error: string | null;
  contextHint: CopilotContextHint | null;
  onOpen: () => void;
  onClose: () => void;
  onExpandFullScreen: () => void;
  onNewChat: () => void;
  onInputChange: (value: string) => void;
  onToggleDeepSearch: () => void;
  onSubmit: (promptOverride?: string) => void;
  onStop: () => void;
  onFeedback: (messageId: string, rating: ChatFeedbackRating, reason?: ChatFeedbackReason) => void;
};

export default function AssistantDrawer({
  open,
  conversation,
  input,
  deepSearch,
  loading,
  error,
  contextHint,
  onOpen,
  onClose,
  onExpandFullScreen,
  onNewChat,
  onInputChange,
  onToggleDeepSearch,
  onSubmit,
  onStop,
  onFeedback
}: Props) {
  const scrollRef = useRef<HTMLDivElement | null>(null);
  const inputRef = useRef<HTMLTextAreaElement | null>(null);
  const messages = conversation?.messages ?? [];
  const lastContent = messages[messages.length - 1]?.content ?? '';

  useEffect(() => {
    if (!open || !scrollRef.current) return;
    const container = scrollRef.current;
    const frame = window.requestAnimationFrame(() => {
      container.scrollTo({ top: container.scrollHeight, behavior: 'auto' });
    });
    return () => window.cancelAnimationFrame(frame);
  }, [open, messages.length, lastContent, loading]);

  useEffect(() => {
    if (!open) return;
    function onKeyDown(event: globalThis.KeyboardEvent) {
      if (event.key === 'Escape') onClose();
    }
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [open, onClose]);

  function handleFormSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!input.trim() || loading) return;
    onSubmit();
  }

  function handleKeyDown(event: KeyboardEvent<HTMLTextAreaElement>) {
    if (event.key === 'Enter' && !event.shiftKey && !event.nativeEvent.isComposing && event.keyCode !== 229) {
      event.preventDefault();
      if (!input.trim() || loading) return;
      onSubmit();
    }
  }

  return (
    <>
      {!open ? (
        <button
          type="button"
          className="copilot-fab"
          aria-label="打开游戏助手"
          onClick={onOpen}
        >
          <IconSparkles className="copilot-fab-svg" />
          <span>问小蓝盒</span>
          {loading ? <span className="copilot-fab-pulse" aria-label="正在生成中" /> : null}
        </button>
      ) : null}

      {open ? (
        <aside className="copilot-drawer" aria-label="游戏助手侧边抽屉">
          <header className="copilot-drawer-header">
            <div className="copilot-drawer-title">
              <span className="copilot-drawer-logo" aria-hidden="true">
                <IconSparkles />
              </span>
              <div>
                <strong>小蓝盒助手</strong>
                <small>{conversation?.title || '新对话'}</small>
              </div>
            </div>
            <div className="copilot-drawer-actions">
              <button type="button" className="drawer-icon-btn" title="新建对话" aria-label="抽屉内新建对话" onClick={onNewChat}>
                <IconPlus />
                <span>新对话</span>
              </button>
              <button type="button" className="drawer-icon-btn" title="展开到全屏助手" aria-label="展开到全屏助手" onClick={onExpandFullScreen}>
                <IconMaximize />
                <span>全屏</span>
              </button>
              <button type="button" className="drawer-icon-btn close" title="收起" aria-label="关闭助手抽屉" onClick={onClose}>
                <IconClose />
              </button>
            </div>
          </header>

          {contextHint ? (
            <div className="copilot-context-bar" aria-label="当前页面上下文">
              <div className="copilot-context-label">
                <span>{contextHint.kind === 'game' ? '当前游戏' : '当前帖子'}</span>
                <strong>{contextHint.title}</strong>
              </div>
              <div className="copilot-context-chips">
                {contextHint.suggestions.map((item) => (
                  <button
                    key={item.label}
                    type="button"
                    disabled={loading}
                    onClick={() => onSubmit(item.prompt)}
                  >
                    {item.label}
                  </button>
                ))}
              </div>
            </div>
          ) : null}

          <div className="copilot-drawer-body" ref={scrollRef}>
            {messages.length === 0 ? (
              <div className="copilot-drawer-empty">
                <p>随时问我攻略、版本区别、同类游戏推荐或实时联网资讯。</p>
                {!contextHint ? (
                  <div className="copilot-empty-prompts">
                    <button type="button" onClick={() => onSubmit('Apex 和 PUBG 核心玩法对比')}>
                      Apex 和 PUBG 玩法对比
                    </button>
                    <button type="button" onClick={() => onSubmit('最近有哪些口碑好的肉鸽动作游戏？')}>
                      近期口碑肉鸽游戏推荐
                    </button>
                  </div>
                ) : null}
              </div>
            ) : (
              <Suspense fallback={<div className="message-render-loading" role="status">正在加载对话…</div>}>
                <ChatMessageList messages={messages} loading={loading} onFeedback={onFeedback} />
              </Suspense>
            )}
          </div>

          <div className="copilot-drawer-footer">
            {error ? (
              <div className="error-banner compact" role="alert">
                请求失败：{error}
              </div>
            ) : null}
            <form className="composer-card drawer-composer" onSubmit={handleFormSubmit}>
              <textarea
                ref={inputRef}
                aria-label="在侧边助手提问"
                value={input}
                onChange={(event) => onInputChange(event.target.value)}
                onKeyDown={handleKeyDown}
                placeholder={deepSearch ? '深度搜索已开启，输入复杂攻略或对比问题…' : '边逛边问攻略、配置或版本…'}
                rows={2}
              />
              <div className="composer-actions-bar">
                <button
                  type="button"
                  className={`deep-search-toggle ${deepSearch ? 'active' : ''}`}
                  aria-pressed={deepSearch}
                  onClick={onToggleDeepSearch}
                >
                  <span className="deep-search-icon" aria-hidden="true">✦</span>
                  <span>深度搜索</span>
                </button>
                {loading ? (
                  <button className="composer-send" type="button" onClick={onStop}>
                    停止
                  </button>
                ) : (
                  <button className="composer-send" type="submit" disabled={!input.trim()}>
                    发送
                  </button>
                )}
              </div>
            </form>
          </div>
        </aside>
      ) : null}
    </>
  );
}
