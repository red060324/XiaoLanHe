import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import App from './App';
import { ChatAdmissionError } from './lib/api';

const api = vi.hoisted(() => ({
  listChannels:vi.fn().mockResolvedValue({items:[]}),
  listTopics:vi.fn().mockResolvedValue({items:[{name:'攻略心得',official:true,count:1}]}),
  getMe: vi.fn(),
  listGames: vi.fn(),
  getGame: vi.fn(),
  login: vi.fn(),
  logout: vi.fn(),
  register: vi.fn(),
  streamChatMessage: vi.fn(),
  submitChatFeedback: vi.fn(),
  generateChatTitle: vi.fn(),
  claimCoupon: vi.fn(),
  createOrder: vi.fn(),
  listDeals: vi.fn(),
  listFlashSales: vi.fn(),
  listCouponClaims: vi.fn(),
  listOrders: vi.fn(),
  payOrder: vi.fn(),
  createCommunityComment: vi.fn(),
  createCommunityPost: vi.fn(),
  deleteCommunityComment: vi.fn(),
  deleteCommunityPost: vi.fn(),
  getCommunityPost: vi.fn(),
  listCommunityComments: vi.fn(),
  recordCommunityPostView: vi.fn().mockResolvedValue(undefined),
  listCommunityPosts: vi.fn(),
  setCommunityReaction: vi.fn(),
  updateCommunityComment: vi.fn(),
  updateCommunityPost: vi.fn(),
  getAssistantProfile: vi.fn().mockResolvedValue({
    favoriteGenres: [],
    preferredPlatforms: [],
    defaultRegion: '',
    preferredLanguages: [],
    autoMemoryEnabled: false
  }),
  listAccountSessions: vi.fn().mockResolvedValue({ items: [] }),
  watchAdminDenials: vi.fn(() => () => {}),
  getAdminOpsOverview: vi.fn().mockResolvedValue({
    window: '7d',
    timezone: 'Asia/Shanghai',
    rangeStart: '2026-12-18',
    rangeEnd: '2026-12-24',
    generatedAt: '2026-12-24T00:00:00+08:00',
    summary: {
      newUsers: 1,
      postsCreated: 1,
      uniquePostAuthors: 1,
      commentsCreated: 0,
      assistant: {
        totalAnswers: 0,
        trackedAnswers: 0,
        untrackedAnswers: 0,
        degradedAnswers: 0,
        degradedRate: null,
        coverage: 'empty'
      }
    },
    stock: {
      publishedPosts: 1,
      publishedComments: 0
    },
    days: []
  })
}));

vi.mock('./lib/api', async (importOriginal) => ({ ...await importOriginal<typeof import('./lib/api')>(), ...api }));

beforeEach(() => {
  window.localStorage.clear();
  api.getMe.mockResolvedValue(null);
  api.listGames.mockResolvedValue([]);
  api.listCommunityPosts.mockResolvedValue({ items: [] });
  api.listDeals.mockResolvedValue({ items: [] });
  api.listFlashSales.mockResolvedValue({ items: [] });
  api.listCouponClaims.mockResolvedValue({ items: [] });
  api.listOrders.mockResolvedValue({ items: [] });
  api.streamChatMessage.mockResolvedValue(undefined);
  api.submitChatFeedback.mockResolvedValue(undefined);
  api.generateChatTitle.mockResolvedValue('智能总结标题');
});

afterEach(() => {
  cleanup();
  history.replaceState(null, '', '/');
  vi.clearAllMocks();
});

function renderAssistant() {
  render(<App />);
  fireEvent.click(screen.getByRole('button', { name: '游戏助手' }));
}

describe('App', () => {
  it('opens on community homepage by default and navigates to game library', async () => {
    render(<App />);
    expect(screen.getByRole('heading', { name: '玩家社区' })).toBeInTheDocument();
    expect(api.listCommunityPosts).toHaveBeenCalledWith('', '', '', 'recommend','',false,false);

    fireEvent.click(screen.getByRole('button', { name: '游戏库' }));
    expect(screen.getByRole('heading', { name: '游戏库' })).toBeInTheDocument();
    expect(screen.getByRole('searchbox', { name: '搜索游戏' })).toBeInTheDocument();
    expect(await screen.findByText('没有找到游戏。')).toBeInTheDocument();
  });

  it('exposes streamlined primary navigation without duplicate account tab or commerce entries', () => {
    render(<App />);

    const navigation = screen.getByRole('navigation', { name: '主要导航' });
    for (const name of ['社区', '游戏库', '游戏助手']) {
      expect(within(navigation).getByRole('button', { name })).toBeInTheDocument();
    }
    for (const hidden of ['优惠商店', '我的订单', '账号']) {
      expect(within(navigation).queryByRole('button', { name: hidden })).not.toBeInTheDocument();
    }
    expect(screen.getByRole('button', { name: '发布帖子' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: '登录 / 注册' })).toBeInTheDocument();
  });

  it('shows the catalog empty state', async () => {
    render(<App />);
    fireEvent.click(screen.getByRole('button', { name: '游戏库' }));
    expect(await screen.findByText('没有找到游戏。')).toBeInTheDocument();
  });

  it('removes the assistant while creating and previewing a post, then restores the launcher', async () => {
    render(<App />);
    fireEvent.click(await screen.findByLabelText('打开游戏助手'));
    fireEvent.click(screen.getByLabelText('发布帖子'));
    expect(screen.queryByLabelText('游戏助手侧边抽屉')).not.toBeInTheDocument();
    expect(screen.queryByLabelText('打开游戏助手')).not.toBeInTheDocument();
    fireEvent.click(screen.getByRole('tab', { name: '预览效果' }));
    expect(screen.queryByLabelText('打开游戏助手')).not.toBeInTheDocument();
    fireEvent.click(screen.getByText('返回社区'));
    expect(screen.getByLabelText('打开游戏助手')).toBeInTheDocument();
  });

  it('closes the drawer on post edit and restores only its launcher on cancel, save or navigation', async () => {
    const user = { id: '7', username: 'player', displayName: 'Player', role: 'user' };
    const post = {
      id: '9', title: '开荒手记', content: '第一章', author: user, status: 'published',
      createdAt: '2026-12-18T00:00:00Z', commentCount: 0, reactionCounts: {}, viewerReactions: []
    };
    api.getMe.mockResolvedValue(user);
    api.listCommunityPosts.mockResolvedValue({ items: [post] });
    api.getCommunityPost.mockResolvedValue(post);
    api.listCommunityComments.mockResolvedValue({ items: [] });
    api.updateCommunityPost.mockResolvedValue(post);
    render(<App />);
    fireEvent.click(await screen.findByText(post.title));
    const edit = await screen.findByRole('button', { name: '编辑' });
    fireEvent.click(screen.getByLabelText('打开游戏助手'));
    fireEvent.click(edit);
    expect(screen.queryByLabelText('游戏助手侧边抽屉')).not.toBeInTheDocument();
    expect(screen.queryByLabelText('打开游戏助手')).not.toBeInTheDocument();
    fireEvent.click(screen.getByRole('tab', { name: '预览效果' }));
    expect(screen.queryByLabelText('打开游戏助手')).not.toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: '取消' }));
    expect(screen.getByLabelText('打开游戏助手')).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: '编辑' }));
    fireEvent.click(screen.getByRole('button', { name: '保存' }));
    expect(await screen.findByLabelText('打开游戏助手')).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: '编辑' }));
    fireEvent.click(screen.getByLabelText('游戏库'));
    expect(screen.getByLabelText('打开游戏助手')).toBeInTheDocument();
    fireEvent.click(screen.getByLabelText('社区'));
    expect(screen.getByLabelText('打开游戏助手')).toBeInTheDocument();
  });

  it('opens floating Copilot drawer on community and expands to full-screen assistant', async () => {
    render(<App />);
    fireEvent.click(screen.getByRole('button', { name: '打开游戏助手' }));
    expect(screen.getByRole('complementary', { name: '游戏助手侧边抽屉' })).toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: '展开到全屏助手' }));
    expect(screen.queryByRole('complementary', { name: '游戏助手侧边抽屉' })).not.toBeInTheDocument();
    expect(screen.getByRole('textbox', { name: '向游戏助手提问' })).toBeInTheDocument();
  });

  it('auto-summarizes the first-turn conversation title and supports sidebar rename and delete', async () => {
    api.streamChatMessage.mockImplementation(async (_payload, onChunk) => {
      onChunk('两者都是大逃杀射击游戏。');
      return { conversationId: 'srv-session-1' };
    });
    api.generateChatTitle.mockResolvedValue('Apex 与 PUBG 玩法对比');

    renderAssistant();
    fireEvent.change(screen.getByPlaceholderText('问攻略、版本或社区内容'), { target: { value: '请问一下 apex 和 pubg 比较' } });
    fireEvent.click(screen.getByRole('button', { name: '发送' }));

    await waitFor(() => expect(api.generateChatTitle).toHaveBeenCalledOnce());
    expect(await screen.findByText('Apex 与 PUBG 玩法对比')).toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: '重命名 Apex 与 PUBG 玩法对比' }));
    const renameInput = screen.getByRole('textbox', { name: '重命名对话' });
    fireEvent.change(renameInput, { target: { value: '我的对比笔记' } });
    fireEvent.submit(renameInput.closest('form')!);
    expect(screen.getByText('我的对比笔记')).toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: '删除 我的对比笔记' }));
    expect(screen.queryByText('我的对比笔记')).not.toBeInTheDocument();
    expect(screen.getByText('新对话')).toBeInTheDocument();
  });

  it('puts an editable suggested question in the composer without sending it', () => {
    renderAssistant();
    fireEvent.click(screen.getByRole('button', { name: '新手攻略' }));
    const composer = screen.getByRole('textbox', { name: '向游戏助手提问' });
    expect(composer).toHaveValue('我刚开始玩《游戏名》，前几小时应该做什么？');
    expect(composer).toHaveFocus();
    expect(api.streamChatMessage).not.toHaveBeenCalled();

    fireEvent.keyDown(composer, { key: 'Enter', isComposing: true });
    fireEvent.keyDown(composer, { key: 'Enter', shiftKey: true });
    expect(api.streamChatMessage).not.toHaveBeenCalled();
    fireEvent.keyDown(composer, { key: 'Enter' });
    expect(api.streamChatMessage).toHaveBeenCalledOnce();
  });

  it('cancels the active stream before starting a new chat', async () => {
    let signal: AbortSignal | undefined;
    api.streamChatMessage.mockImplementation((_payload, _onChunk, requestSignal: AbortSignal) => {
      signal = requestSignal;
      return new Promise<void>((_resolve, reject) => requestSignal.addEventListener('abort', () => reject(new DOMException('aborted', 'AbortError'))));
    });
    renderAssistant();
    fireEvent.change(screen.getByPlaceholderText('问攻略、版本或社区内容'), { target: { value: '攻略' } });
    fireEvent.click(screen.getByRole('button', { name: '发送' }));
    await waitFor(() => expect(api.streamChatMessage).toHaveBeenCalledOnce());
    fireEvent.click(screen.getByRole('button', { name: '新建对话' }));
    expect(signal?.aborted).toBe(true);
  });

  it('keeps a newer stream cancellable after an earlier stream finishes', async () => {
    let rejectFirst!: (reason?: unknown) => void;
    let secondSignal: AbortSignal | undefined;
    api.streamChatMessage
      .mockImplementationOnce(() => new Promise<void>((_resolve, reject) => { rejectFirst = reject; }))
      .mockImplementationOnce((_payload, _onChunk, requestSignal: AbortSignal) => {
        secondSignal = requestSignal;
        return new Promise<void>((_resolve, reject) => requestSignal.addEventListener('abort', () => reject(new DOMException('aborted', 'AbortError'))));
      });
    renderAssistant();

    fireEvent.change(screen.getByPlaceholderText('问攻略、版本或社区内容'), { target: { value: '第一个问题' } });
    fireEvent.click(screen.getByRole('button', { name: '发送' }));
    await waitFor(() => expect(api.streamChatMessage).toHaveBeenCalledOnce());
    fireEvent.click(screen.getByRole('button', { name: '新建对话' }));
    fireEvent.change(screen.getByPlaceholderText('问攻略、版本或社区内容'), { target: { value: '第二个问题' } });
    fireEvent.click(screen.getByRole('button', { name: '发送' }));
    await waitFor(() => expect(api.streamChatMessage).toHaveBeenCalledTimes(2));

    await act(async () => rejectFirst(new DOMException('aborted', 'AbortError')));

    fireEvent.click(screen.getByRole('button', { name: '停止' }));
    expect(secondSignal?.aborted).toBe(true);
    expect(await screen.findByText('已停止生成。')).toBeInTheDocument();
  });

  it('cancels the active stream and releases loading when history changes', async () => {
    const now = '2026-09-02T00:00:00.000Z';
    window.localStorage.setItem('xiaolanhe_local_conversations:guest', JSON.stringify([
      { id: 'f47ac10b-58cc-4372-a567-0e02b2c3d479', title: '第一段对话', messages: [], createdAt: now, updatedAt: now },
      { id: '110ec58a-a0f2-4ac4-8393-c866d813b8d1', title: '第二段对话', messages: [], createdAt: now, updatedAt: now }
    ]));
    let resolveMe!: (value: null) => void;
    api.getMe.mockReturnValue(new Promise<null>((resolve) => { resolveMe = resolve; }));
    let signal!: AbortSignal;
    api.streamChatMessage.mockImplementation((_payload, _onChunk, requestSignal: AbortSignal) => {
      signal = requestSignal;
      return new Promise<void>((_resolve, reject) => {
        requestSignal.addEventListener('abort', () => reject(new DOMException('aborted', 'AbortError')));
      });
    });

    renderAssistant();
    await act(async () => resolveMe(null));
    fireEvent.change(screen.getByPlaceholderText('问攻略、版本或社区内容'), { target: { value: '仍在生成的问题' } });
    fireEvent.click(screen.getByRole('button', { name: '发送' }));
    await waitFor(() => expect(api.streamChatMessage).toHaveBeenCalledOnce());

    fireEvent.click(screen.getByRole('button', { name: '第二段对话' }));

    await waitFor(() => expect(signal.aborted).toBe(true));
    await waitFor(() => expect(screen.queryByRole('button', { name: '停止' })).not.toBeInTheDocument());
    expect(screen.getByRole('button', { name: '发送' })).toBeInTheDocument();
  });


  it.each(['在侧边助手提问', '向游戏助手提问'])('restores rejected question, retries once, preserves history in %s', async (name) => {
    render(<App />);
    fireEvent.click(screen.getByRole('button', { name: name.startsWith('在') ? '打开游戏助手' : '游戏助手' }));
    const field = screen.getByRole('textbox', { name });
    api.streamChatMessage.mockRejectedValueOnce(new ChatAdmissionError(429, 'ai_rate_limited', 'minute', 4));
    fireEvent.change(field, { target: { value: '  保存进度  ' } });
    const send = screen.getByRole('button', { name: '发送' });
    send.focus();
    fireEvent.click(send);
    expect(await screen.findByRole('alert')).toHaveTextContent('提问太快，请在 4 秒后重试');
    expect(field).toHaveFocus();
    expect(field).toHaveValue('  保存进度  ');
    expect(screen.queryByText('生成失败，请重试。')).toBeNull();
    expect(api.streamChatMessage).toHaveBeenCalledOnce();
    expect(api.generateChatTitle).not.toHaveBeenCalled();
    api.streamChatMessage.mockImplementationOnce(async (_, onChunk) => {
      onChunk('已成功回答');
      return { conversationId: 'existing' };
    });
    api.generateChatTitle.mockRejectedValueOnce(new ChatAdmissionError(429, 'ai_rate_limited', 'day', 70));
    fireEvent.keyDown(field, { key: 'Enter' });
    await waitFor(() => expect(api.generateChatTitle).toHaveBeenCalledOnce());
    expect(api.streamChatMessage).toHaveBeenCalledTimes(2);
    expect(api.streamChatMessage.mock.calls[1][0]).toEqual(api.streamChatMessage.mock.calls[0][0]);
    expect(screen.queryByRole('alert')).toBeNull();
    api.streamChatMessage.mockRejectedValueOnce(new ChatAdmissionError(503, 'ai_quota_unavailable', undefined, 1));
    fireEvent.change(field, { target: { value: '让我追问' } });
    fireEvent.keyDown(field, { key: 'Enter' });
    expect(await screen.findByRole('alert')).toHaveTextContent('服务暂时不可用');
    expect(field).toHaveValue('让我追问');
    expect(api.streamChatMessage.mock.calls[2][0]).toMatchObject({ sessionId: 'existing' });
    expect(await screen.findByText('已成功回答')).toBeVisible();
    expect(screen.queryByText('让我追问', { selector: 'p' })).toBeNull();
    expect(api.generateChatTitle).toHaveBeenCalledOnce();
  });

  it('keeps typed text and a manual rename when admission fails, ignores stale failures', async () => {
    renderAssistant();
    const field = screen.getByLabelText('向游戏助手提问');
    const refused = new ChatAdmissionError(429, 'ai_rate_limited', 'concurrency', 1);
    let reject!: (error: Error) => void;
    const pending = () => new Promise((_, fail) => { reject = fail; });
    api.streamChatMessage.mockImplementationOnce(pending);
    fireEvent.change(field, { target: { value: '保存进度' } });
    fireEvent.keyDown(field, { key: 'Enter' });
    fireEvent.click(screen.getByRole('button', { name: /重命名 保存进度/ }));
    const name = screen.getByRole('textbox', { name: '重命名对话' });
    fireEvent.change(name, { target: { value: '我的新标题' } });
    fireEvent.submit(name.closest('form')!);
    fireEvent.change(field, { target: { value: '新输入' } });
    await act(async () => reject(refused));
    expect(screen.getByText('我的新标题')).toBeVisible();
    expect(field).toHaveValue('新输入');
    api.streamChatMessage.mockImplementationOnce(pending);
    fireEvent.keyDown(field, { key: 'Enter' });
    fireEvent.click(screen.getByRole('button', { name: '新建对话' }));
    fireEvent.change(field, { target: { value: '新会话' } });
    await act(async () => reject(refused));
    expect(field).toHaveValue('新会话');
    expect(screen.queryByRole('alert')).toBeNull();
  });

  it('prefers an unsent draft when a drawer suggestion is refused', async () => {
    render(<App />);
    fireEvent.click(screen.getByRole('button', { name: '打开游戏助手' }));
    const field = screen.getByLabelText('在侧边助手提问');
    fireEvent.change(field, { target: { value: '已有的文字' } });
    api.streamChatMessage.mockRejectedValueOnce(new ChatAdmissionError(429, 'ai_rate_limited', 'capacity', 7));
    fireEvent.click(screen.getByRole('button', { name: /Apex/ }));
    expect(await screen.findByRole('alert')).toHaveTextContent('服务繁忙，请在 7 秒后重试');
    expect(field).toHaveValue('已有的文字');
  });

  it('shows a failure message when the stream fails before replying', async () => {
    api.streamChatMessage.mockRejectedValue(new Error('assistant unavailable'));
    renderAssistant();

    fireEvent.change(screen.getByPlaceholderText('问攻略、版本或社区内容'), { target: { value: '攻略' } });
    fireEvent.click(screen.getByRole('button', { name: '发送' }));

    expect(await screen.findByText('生成失败，请重试。')).toBeInTheDocument();
    expect(screen.getByRole('alert')).toHaveTextContent('请求失败：assistant unavailable');
  });

  it('preserves assistant content that legitimately starts with data:', async () => {
    api.streamChatMessage.mockImplementation(async (_payload, onChunk: (chunk: string) => void) => {
      onChunk('data: value');
      return {};
    });
    renderAssistant();

    fireEvent.change(screen.getByPlaceholderText('问攻略、版本或社区内容'), { target: { value: 'show a data example' } });
    fireEvent.click(screen.getByRole('button', { name: '发送' }));

    await screen.findByRole('button', { name: '发送' });
    expect(await screen.findByText('data: value')).toBeInTheDocument();
  });

  it('clears an assistant failure when navigating to the catalog', async () => {
    api.streamChatMessage.mockRejectedValue(new Error('assistant unavailable'));
    renderAssistant();

    fireEvent.change(screen.getByPlaceholderText('问攻略、版本或社区内容'), { target: { value: '攻略' } });
    fireEvent.click(screen.getByRole('button', { name: '发送' }));
    expect(await screen.findByText('请求失败：assistant unavailable')).toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: '游戏库' }));

    expect(await screen.findByText('没有找到游戏。')).toBeInTheDocument();
    expect(screen.queryByText('assistant unavailable')).not.toBeInTheDocument();
  });

  it('isolates local conversations when another account signs in', async () => {
    api.getMe.mockResolvedValue({ id: '1', username: 'alice', displayName: 'Alice', role: 'user' });
    api.login.mockResolvedValue({ id: '2', username: 'bob', displayName: 'Bob', role: 'user' });
    api.logout.mockResolvedValue(undefined);
    renderAssistant();

    expect(await screen.findByRole('button', { name: 'Alice' })).toBeInTheDocument();
    fireEvent.change(screen.getByPlaceholderText('问攻略、版本或社区内容'), { target: { value: 'Alice 的私人攻略' } });
    fireEvent.click(screen.getByRole('button', { name: '发送' }));
    await waitFor(() => expect(api.streamChatMessage).toHaveBeenCalledOnce());
    const aliceSessionId = api.streamChatMessage.mock.calls[0][0].sessionId;

    fireEvent.click(screen.getByRole('button', { name: '退出登录' }));
    await waitFor(() => expect(api.logout).toHaveBeenCalledOnce());
    fireEvent.click(screen.getByRole('button', { name: '登录 / 注册' }));
    fireEvent.change(screen.getByLabelText('用户名'), { target: { value: 'bob' } });
    fireEvent.change(screen.getByLabelText('密码'), { target: { value: 'password123' } });
    fireEvent.submit(screen.getByLabelText('用户名').closest('form')!);
    expect(await screen.findByRole('button', { name: 'Bob' })).toBeInTheDocument();

    expect(screen.queryAllByText('Alice 的私人攻略')).toHaveLength(0);
    fireEvent.change(screen.getByPlaceholderText('问攻略、版本或社区内容'), { target: { value: 'Bob 的问题' } });
    fireEvent.click(screen.getByRole('button', { name: '发送' }));
    await waitFor(() => expect(api.streamChatMessage).toHaveBeenCalledTimes(2));
    expect(api.streamChatMessage.mock.calls[1][0].sessionId).not.toBe(aliceSessionId);
  });

  it('keeps a completed login when the initial identity lookup finishes later', async () => {
    let resolveMe!: (value: null) => void;
    api.getMe.mockReturnValue(new Promise<null>((resolve) => { resolveMe = resolve; }));
    api.login.mockResolvedValue({ id: '2', username: 'bob', displayName: 'Bob', role: 'user' });
    renderAssistant();

    fireEvent.click(screen.getByRole('button', { name: '登录 / 注册' }));
    fireEvent.change(screen.getByLabelText('用户名'), { target: { value: 'bob' } });
    fireEvent.change(screen.getByLabelText('密码'), { target: { value: 'password123' } });
    fireEvent.submit(screen.getByLabelText('用户名').closest('form')!);
    expect(await screen.findByRole('button', { name: 'Bob' })).toBeInTheDocument();

    await act(async () => resolveMe(null));

    expect(screen.getByRole('button', { name: 'Bob' })).toBeInTheDocument();
  });

  it('prevents repeated logout while the first request is pending', async () => {
    let resolveLogout!: () => void;
    const pendingLogout = new Promise<void>((resolve) => { resolveLogout = resolve; });
    api.getMe.mockResolvedValue({ id: '7', username: 'player', displayName: 'Player', role: 'user' });
    api.logout.mockReturnValue(pendingLogout);
    renderAssistant();

    await screen.findByRole('button', { name: 'Player' });
    const logoutButton = screen.getByRole('button', { name: '退出登录' });
    fireEvent.click(logoutButton);
    fireEvent.click(logoutButton);

    expect(api.logout).toHaveBeenCalledOnce();
    expect(logoutButton).toBeDisabled();

    await act(async () => resolveLogout());
  });

  it('serializes cookie-mutating authentication requests', async () => {
    let resolveLogin!: (value: { id: string; username: string; displayName: string; role: string }) => void;
    api.login.mockReturnValue(new Promise((resolve) => { resolveLogin = resolve; }));
    renderAssistant();

    fireEvent.click(screen.getByRole('button', { name: '登录 / 注册' }));
    fireEvent.change(screen.getByLabelText('用户名'), { target: { value: 'alice' } });
    fireEvent.change(screen.getByLabelText('密码'), { target: { value: 'password123' } });
    const form = screen.getByLabelText('用户名').closest('form')!;
    fireEvent.submit(form);
    fireEvent.change(screen.getByLabelText('用户名'), { target: { value: 'bob' } });
    fireEvent.submit(form);

    expect(api.login).toHaveBeenCalledOnce();
    expect(screen.getByRole('button', { name: '登录' })).toBeDisabled();

    await act(async () => resolveLogin({ id: '1', username: 'alice', displayName: 'Alice', role: 'user' }));
    expect(await screen.findByRole('button', { name: 'Alice' })).toBeInTheDocument();
  });

  it('keeps the latest catalog search when the initial load finishes later', async () => {
    let resolveInitial!: (value: unknown[]) => void;
    let resolveSearch!: (value: unknown[]) => void;
    api.listGames
      .mockReturnValueOnce(new Promise((resolve) => { resolveInitial = resolve; }))
      .mockReturnValueOnce(new Promise((resolve) => { resolveSearch = resolve; }));
    render(<App />);

    fireEvent.click(screen.getByRole('button', { name: '游戏库' }));
    fireEvent.change(screen.getByLabelText('搜索游戏'), { target: { value: 'new' } });
    fireEvent.click(screen.getByRole('button', { name: '搜索' }));
    await waitFor(() => expect(api.listGames).toHaveBeenCalledTimes(2));

    await act(async () => resolveSearch([{ id: '2', slug: 'new', name: 'New Game', summary: '', owned: false }]));
    expect(await screen.findByText('New Game')).toBeInTheDocument();

    await act(async () => resolveInitial([{ id: '1', slug: 'old', name: 'Old Game', summary: '', owned: false }]));
    expect(screen.getByText('New Game')).toBeInTheDocument();
    expect(screen.queryByText('Old Game')).not.toBeInTheDocument();
  });

  it('does not restore an abandoned game detail after returning to the catalog', async () => {
    const game = { id: '1', slug: 'old', name: 'Old Game', summary: 'Old summary', owned: false };
    let resolveGame!: (value: unknown) => void;
    api.listGames.mockResolvedValue([game]);
    api.getGame.mockReturnValue(new Promise((resolve) => { resolveGame = resolve; }));
    render(<App />);

    fireEvent.click(screen.getByRole('button', { name: '游戏库' }));
    fireEvent.click(await screen.findByRole('button', { name: /Old Game/ }));
    fireEvent.click(screen.getByRole('button', { name: '游戏助手' }));
    await act(async () => resolveGame({ ...game, description: 'Loaded detail' }));

    fireEvent.click(screen.getByRole('button', { name: '游戏库' }));
    expect(await screen.findByRole('button', { name: /Old Game/ })).toBeInTheDocument();
    expect(screen.queryByRole('heading', { name: 'Old Game', level: 1 })).not.toBeInTheDocument();
  });

  it('toggles deepSearch in the composer and renders streamed progress and citations', async () => {
    api.streamChatMessage.mockImplementation(
      async (
        _payload: unknown,
        onChunk: (chunk: string) => void,
        _signal?: AbortSignal,
        callbacks?: {
          onProgress?: (ev: { stepId: string; phase: string; status: string; round: number; title: string; domain?: string }) => void;
          onCitations?: (items: Array<{ index: number; id: string; source: string; title: string; url?: string; domain?: string }>) => void;
        }
      ) => {
        callbacks?.onProgress?.({
          stepId: 's1',
          phase: 'read_page',
          status: 'done',
          round: 1,
          domain: 'gamersky.com',
          title: '精读网页正文：紫云山支线'
        });
        onChunk('进入紫云山需要先击败黑手道人 [1]。');
        callbacks?.onCitations?.([
          {
            index: 1,
            id: 'ev_1',
            source: 'web',
            title: '紫云山支线攻略',
            url: 'https://www.gamersky.com/ziyun',
            domain: 'gamersky.com'
          }
        ]);
        return {};
      }
    );

    renderAssistant();
    const toggle = screen.getByRole('button', { name: '深度搜索' });
    expect(toggle).toHaveAttribute('aria-pressed', 'false');
    fireEvent.click(toggle);
    expect(toggle).toHaveAttribute('aria-pressed', 'true');

    fireEvent.change(screen.getByRole('textbox', { name: '向游戏助手提问' }), {
      target: { value: '黑神话紫云山怎么进' }
    });
    fireEvent.click(screen.getByRole('button', { name: '发送' }));

    await waitFor(() => expect(api.streamChatMessage).toHaveBeenCalledOnce());
    expect(api.streamChatMessage.mock.calls[0][0]).toMatchObject({
      message: '黑神话紫云山怎么进',
      deepSearch: true
    });

    expect(await screen.findByText('参考来源（1）')).toBeInTheDocument();
    const link = screen.getByRole('link', { name: '引用 1：紫云山支线攻略' });
    expect(link).toHaveAttribute('href', 'https://www.gamersky.com/ziyun');
  });

  it('renders single ICP filing footer on regular views and hides it on immersive, edit, and admin views', async () => {
    const adminUser = { id: '1', username: 'admin', displayName: '管理员', role: 'admin' as const };
    const post = {
      id: '99',
      title: '管理员评测帖',
      content: '正文内容',
      author: adminUser,
      status: 'published',
      createdAt: '2026-12-24T00:00:00Z',
      commentCount: 0,
      reactionCounts: {},
      viewerReactions: []
    };
    api.getMe.mockResolvedValue(adminUser);
    api.listCommunityPosts.mockResolvedValue({ items: [post] });
    api.getCommunityPost.mockResolvedValue(post);
    api.listCommunityComments.mockResolvedValue({ items: [] });

    function expectSingleIcpFooter() {
      const footers = screen.getAllByRole('contentinfo', { name: '网站备案信息' });
      expect(footers).toHaveLength(1);
      const icpLink = within(footers[0]).getByRole('link', { name: '皖ICP备2026048849号-1' });
      expect(icpLink).toHaveAttribute('href', 'https://beian.miit.gov.cn/');
      expect(icpLink).toHaveAttribute('target', '_blank');
      expect(icpLink).toHaveAttribute('rel', 'noopener noreferrer');
    }

    function expectNoIcpFooter() {
      expect(screen.queryByRole('contentinfo', { name: '网站备案信息' })).not.toBeInTheDocument();
    }

    render(<App />);
    // Community list view
    expect(await screen.findByText(post.title)).toBeInTheDocument();
    expectSingleIcpFooter();

    // Game discovery view
    fireEvent.click(screen.getByRole('button', { name: '游戏库' }));
    expect(screen.getByRole('heading', { name: '游戏库' })).toBeInTheDocument();
    expectSingleIcpFooter();

    // Account view (authenticated via account menu -> 个人中心)
    fireEvent.click(screen.getByRole('button', { name: '个人中心', hidden: true }));
    expectSingleIcpFooter();

    // Full-screen assistant view -> hidden
    fireEvent.click(screen.getByRole('button', { name: '游戏助手' }));
    expectNoIcpFooter();

    // Create-post view -> hidden
    fireEvent.click(screen.getByRole('button', { name: '发布帖子' }));
    expectNoIcpFooter();

    // Back to community -> open post detail (footer visible) -> inline edit (footer hidden)
    fireEvent.click(screen.getByRole('button', { name: '社区' }));
    fireEvent.click(await screen.findByText(post.title));
    const editBtn = await screen.findByRole('button', { name: '编辑' });
    expectSingleIcpFooter();

    fireEvent.click(editBtn);
    expectNoIcpFooter();

    // Enter /admin while in inline edit mode -> footer hidden in AdminWorkspace
    fireEvent.click(screen.getByRole('button', { name: '管理后台', hidden: true }));
    expect(await screen.findByRole('heading', { name: '管理后台' })).toBeInTheDocument();
    expectNoIcpFooter();

    // Exit /admin back to community -> editingCommunityPost must be reset so footer & FAB recover
    fireEvent.click(screen.getAllByRole('button', { name: '返回小蓝盒' })[0]);
    expect(await screen.findByRole('heading', { name: '玩家社区' })).toBeInTheDocument();
    expectSingleIcpFooter();
    expect(screen.getByLabelText('打开游戏助手')).toBeInTheDocument();
  });
});
