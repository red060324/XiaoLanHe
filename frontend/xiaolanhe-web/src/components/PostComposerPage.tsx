import { FormEvent, KeyboardEvent, useState } from 'react';
import { CommunityPost, Game, User, createCommunityPost } from '../lib/api';
import { IconArrowLeft } from './ui/primitives';

export const PRESET_TOPICS = ['攻略心得', '评测避坑', '版本讨论', '求助问答', '组队交友'] as const;
const MAX_TOPICS = 5;

type Props = {
  user: User | null;
  games: Game[];
  initialGameId?: string;
  onRequireLogin: () => void;
  onCancel: () => void;
  onPublished: (post: CommunityPost) => void;
};

function normalizeTopicInput(raw: string): string {
  return raw.trim().replace(/^[#＃]+/, '').trim().slice(0, 24);
}

export default function PostComposerPage({
  user,
  games,
  initialGameId = '',
  onRequireLogin,
  onCancel,
  onPublished
}: Props) {
  const [gameId, setGameId] = useState(initialGameId);
  const [title, setTitle] = useState('');
  const [content, setContent] = useState('');
  const [topics, setTopics] = useState<string[]>([]);
  const [customTopic, setCustomTopic] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  function addTopic(raw: string) {
    const clean = normalizeTopicInput(raw);
    if (!clean) return;
    setTopics((current) => {
      if (current.some((item) => item.toLowerCase() === clean.toLowerCase())) return current;
      if (current.length >= MAX_TOPICS) return current;
      return [...current, clean];
    });
  }

  function togglePresetTopic(topic: string) {
    setTopics((current) => {
      if (current.some((item) => item.toLowerCase() === topic.toLowerCase())) {
        return current.filter((item) => item.toLowerCase() !== topic.toLowerCase());
      }
      if (current.length >= MAX_TOPICS) return current;
      return [...current, topic];
    });
  }

  function removeTopic(topic: string) {
    setTopics((current) => current.filter((item) => item !== topic));
  }

  function handleCustomTopicKeyDown(event: KeyboardEvent<HTMLInputElement>) {
    if (event.key === 'Enter' || event.key === ',') {
      event.preventDefault();
      if (customTopic.trim()) {
        addTopic(customTopic);
        setCustomTopic('');
      }
    }
  }

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!user) {
      onRequireLogin();
      return;
    }
    const finalTopics = [...topics];
    const pendingCustom = normalizeTopicInput(customTopic);
    if (pendingCustom && !finalTopics.some((t) => t.toLowerCase() === pendingCustom.toLowerCase()) && finalTopics.length < MAX_TOPICS) {
      finalTopics.push(pendingCustom);
    }
    setSubmitting(true);
    setError(null);
    try {
      const created = await createCommunityPost({
        gameId: gameId || undefined,
        title: title.trim(),
        content: content.trim(),
        topics: finalTopics
      });
      onPublished(created);
    } catch (requestError) {
      setError(requestError instanceof Error ? requestError.message : '发布失败，请稍后重试');
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <section className="page-stage composer-page-stage" aria-label="创作中心">
      <div className="composer-page-header">
        <button className="xlh-back-link" type="button" onClick={onCancel}>
          <IconArrowLeft />
          <span>返回社区</span>
        </button>
        <div>
          <h1>发布新帖</h1>
          <p>分享游戏攻略、版本心得或避坑评测，带上话题更容易被同好看到。</p>
        </div>
      </div>

      {!user ? (
        <div className="composer-login-prompt">
          <p>登录后即可发布帖子并参与社区讨论。</p>
          <button className="primary-cta" type="button" onClick={onRequireLogin}>
            前往登录 / 注册
          </button>
        </div>
      ) : null}

      <form className="composer-studio-card" onSubmit={handleSubmit}>
        <div className="composer-field-row">
          <label className="composer-field">
            <span>关联游戏</span>
            <select value={gameId} onChange={(event) => setGameId(event.target.value)}>
              <option value="">综合讨论</option>
              {games.map((game) => (
                <option key={game.id} value={game.id}>
                  {game.name}
                </option>
              ))}
            </select>
          </label>
        </div>

        <label className="composer-field">
          <span>帖子标题</span>
          <input
            value={title}
            onChange={(event) => setTitle(event.target.value)}
            maxLength={160}
            placeholder="例如：《黑神话：悟空》第三回隐藏支线完整流程"
            required
          />
        </label>

        <div className="composer-field">
          <div className="composer-field-label-row">
            <span>选择话题（最多 {MAX_TOPICS} 个）</span>
            <small>{topics.length}/{MAX_TOPICS}</small>
          </div>
          <div className="topic-picker-presets" aria-label="热门话题">
            {PRESET_TOPICS.map((topic) => {
              const selected = topics.some((t) => t.toLowerCase() === topic.toLowerCase());
              return (
                <button
                  key={topic}
                  type="button"
                  className={`topic-chip ${selected ? 'active' : ''}`}
                  aria-pressed={selected}
                  disabled={!selected && topics.length >= MAX_TOPICS}
                  onClick={() => togglePresetTopic(topic)}
                >
                  #{topic}
                </button>
              );
            })}
          </div>
          <div className="topic-custom-input-row">
            <input
              type="text"
              aria-label="自定义话题"
              value={customTopic}
              maxLength={25}
              disabled={topics.length >= MAX_TOPICS}
              onChange={(event) => setCustomTopic(event.target.value)}
              onKeyDown={handleCustomTopicKeyDown}
              placeholder="输入自定义话题后按回车，例如：新手开荒"
            />
            <button
              type="button"
              className="secondary-btn"
              disabled={!customTopic.trim() || topics.length >= MAX_TOPICS}
              onClick={() => {
                addTopic(customTopic);
                setCustomTopic('');
              }}
            >
              添加话题
            </button>
          </div>
          {topics.length > 0 ? (
            <div className="selected-topics-row" aria-label="已选话题">
              {topics.map((topic) => (
                <span key={topic} className="selected-topic-pill">
                  #{topic}
                  <button
                    type="button"
                    aria-label={`移除话题 ${topic}`}
                    onClick={() => removeTopic(topic)}
                  >
                    ×
                  </button>
                </span>
              ))}
            </div>
          ) : null}
        </div>

        <label className="composer-field">
          <div className="composer-field-label-row">
            <span>正文内容</span>
            <small>{content.length} / 10000</small>
          </div>
          <textarea
            value={content}
            onChange={(event) => setContent(event.target.value)}
            maxLength={10000}
            rows={10}
            placeholder="写下你的攻略步骤、游玩体验或提问细节…"
            required
          />
        </label>

        {error ? (
          <div className="error-banner" role="alert">
            {error}
          </div>
        ) : null}

        <div className="composer-studio-footer">
          <button type="button" className="secondary-btn" onClick={onCancel} disabled={submitting}>
            取消
          </button>
          {user ? (
            <button type="submit" className="primary-cta" disabled={submitting || !title.trim() || !content.trim()}>
              {submitting ? '发布中…' : '发布帖子'}
            </button>
          ) : (
            <button type="button" className="primary-cta" onClick={onRequireLogin}>
              登录后发布
            </button>
          )}
        </div>
      </form>
    </section>
  );
}
