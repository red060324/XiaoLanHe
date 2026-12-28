import KnowledgeAdmin from './KnowledgeAdmin';
import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import AccountSettings from './AccountSettings';

const api = vi.hoisted(() => ({
  activateAdminFlashSale: vi.fn(),
  cancelAdminFlashSale: vi.fn(),
  changeAccountPassword: vi.fn(),
  clearAssistantProfile: vi.fn(),
  clearInferredPreferences: vi.fn(),
  createAdminFlashSale: vi.fn(),
  createKnowledgeDocument: vi.fn(),
  deleteKnowledgeDocument: vi.fn(),
  getAdminFlashSale: vi.fn(),
  getAssistantProfile: vi.fn(),
  getKnowledgeTrack: vi.fn(),
  listAccountSessions: vi.fn(),
  listAdminFlashSales: vi.fn(),
  listKnowledgeDocuments: vi.fn(),
  replaceAssistantProfile: vi.fn(),
  revokeAccountSession: vi.fn(),
  revokeOtherAccountSessions: vi.fn(),
  updateAccountProfile: vi.fn(),
  updateAdminFlashSale: vi.fn()
}));
vi.mock('../lib/api', () => api);

beforeEach(() => {
  api.getAssistantProfile.mockResolvedValue({ favoriteGenres: ['rpg'], preferredPlatforms: ['pc'], defaultRegion: 'CN', preferredLanguages: ['zh-CN'], maxPriceMinor: 30000, currency: 'CNY' });
  api.listAccountSessions.mockResolvedValue([]);
  api.listAdminFlashSales.mockResolvedValue({ items: [] });
  api.listKnowledgeDocuments.mockResolvedValue({ items: [], page: 1, pageSize: 20, totalCount: 0, totalPages: 0 });
});
afterEach(() => { cleanup(); vi.clearAllMocks(); vi.useRealTimers(); });

describe('AccountSettings', () => {
  it('loads and replaces the authenticated user profile', async () => {
    api.replaceAssistantProfile.mockImplementation(async (profile) => profile);
    render(<AccountSettings user={{ id: '7', username: 'player', displayName: 'Player', role: 'user' }} authBusy={false} onSignOut={vi.fn()} />);
    expect(await screen.findByDisplayValue('rpg')).toBeInTheDocument();
    fireEvent.change(screen.getByLabelText('喜欢的类型'), { target: { value: 'rpg, strategy' } });
    fireEvent.click(screen.getByRole('button', { name: '保存偏好' }));
    await waitFor(() => expect(api.replaceAssistantProfile).toHaveBeenCalledWith(expect.objectContaining({ favoriteGenres: ['rpg', 'strategy'], defaultRegion: 'CN' })));
    expect(await screen.findByText('助手偏好已保存。')).toBeInTheDocument();
    expect(api.listKnowledgeDocuments).not.toHaveBeenCalled();
    expect(api.listAdminFlashSales).not.toHaveBeenCalled();
  });

  it('clears only the assistant profile', async () => {
    api.clearAssistantProfile.mockResolvedValue(undefined);
    render(<AccountSettings user={{ id: '7', username: 'player', displayName: 'Player', role: 'user' }} authBusy={false} onSignOut={vi.fn()} />);
    await screen.findByDisplayValue('rpg');
    fireEvent.click(screen.getByRole('button', { name: '清空偏好' }));
    await waitFor(() => expect(api.clearAssistantProfile).toHaveBeenCalledOnce());
    expect(screen.getByLabelText('喜欢的类型')).toHaveValue('');
  });

  it('defaults auto-memory off, shows frozen inferred preferences, and clears inferred independently', async () => {
    api.getAssistantProfile.mockResolvedValueOnce({
      favoriteGenres: ['rpg'],
      preferredPlatforms: ['pc'],
      defaultRegion: 'CN',
      preferredLanguages: ['zh-CN'],
      autoMemoryEnabled: false,
      inferredPreferences: { favoriteGenres: ['roguelike'], preferredPlatforms: ['switch'], dislikedTags: ['horror'] }
    });
    api.replaceAssistantProfile.mockImplementation(async (profile) => profile);
    api.clearInferredPreferences.mockResolvedValue(undefined);

    render(<AccountSettings user={{ id: '7', username: 'player', displayName: 'Player', role: 'user' }} authBusy={false} onSignOut={vi.fn()} />);
    const toggle = await screen.findByLabelText('允许从历史对话自动学习偏好');
    expect(toggle).not.toBeChecked();
    expect(screen.getByText(/自动记忆已暂停/)).toBeInTheDocument();
    expect(screen.getByText(/roguelike/)).toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: '清空自动记忆' }));
    await waitFor(() => expect(api.clearInferredPreferences).toHaveBeenCalledOnce());
    expect(await screen.findByText('自动记忆已清空。')).toBeInTheDocument();
    expect(screen.getByLabelText('喜欢的类型')).toHaveValue('rpg');

    fireEvent.click(toggle);
    fireEvent.click(screen.getByRole('button', { name: '保存偏好' }));
    await waitFor(() => expect(api.replaceAssistantProfile).toHaveBeenCalledWith(expect.objectContaining({ autoMemoryEnabled: true })));
  });

  it('does not mount admin tools or prefetch documents for admins', async () => {
    render(<AccountSettings user={{ id: '1', username: 'admin', displayName: 'Admin', role: 'admin' }} authBusy={false} onSignOut={vi.fn()} />);
    await waitFor(() => expect(api.listAccountSessions).toHaveBeenCalled());
    expect(api.listKnowledgeDocuments).not.toHaveBeenCalled();
    expect(api.listAdminFlashSales).not.toHaveBeenCalled();
    expect(screen.queryByText('社区分区与推荐话题')).not.toBeInTheDocument();
  });

  it('submits and tracks documents in the knowledge tool', async () => {
    api.createKnowledgeDocument.mockResolvedValue({ trackId: 'track-1', sourceKey: 'xlh-source.txt', status: 'accepted' });
    api.getKnowledgeTrack.mockResolvedValue({ trackId: 'track-1', documents: [{ documentId: 'doc-1', sourceKey: 'xlh-source.txt', status: 'PROCESSED', contentLength: 4, chunksCount: 1 }], totalCount: 1, statusCounts: { PROCESSED: 1 } });
    api.listKnowledgeDocuments.mockResolvedValue({ items: [{ documentId: 'doc-1', sourceKey: 'xlh-source.txt', status: 'PROCESSED', contentLength: 4, chunksCount: 1 }], page: 1, pageSize: 20, totalCount: 1, totalPages: 1 });
    render(<KnowledgeAdmin />);
    expect(await screen.findByText('知识库管理')).toBeInTheDocument();
    expect(screen.queryByText(/LightRAG/i)).not.toBeInTheDocument();
    fireEvent.change(screen.getByLabelText('知识标题'), { target: { value: 'Guide' } });
    fireEvent.change(screen.getByLabelText('知识正文'), { target: { value: 'body' } });
    fireEvent.click(screen.getByRole('button', { name: '提交并跟踪索引' }));
    await act(async () => { await Promise.resolve(); });
    await waitFor(() => expect(api.createKnowledgeDocument).toHaveBeenCalledOnce());
    expect(api.getKnowledgeTrack).toHaveBeenCalledWith('track-1', expect.any(AbortSignal));
    await waitFor(() => expect(screen.getByText('知识文档索引完成。')).toBeInTheDocument());
  });

  it('paginates managed LightRAG documents', async () => {
    api.listKnowledgeDocuments
      .mockResolvedValueOnce({ items: [{ documentId: 'doc-1', sourceKey: 'xlh-one.txt', status: 'PROCESSED', contentLength: 4, chunksCount: 1 }], page: 1, pageSize: 20, totalCount: 21, totalPages: 2 })
      .mockResolvedValueOnce({ items: [{ documentId: 'doc-2', sourceKey: 'xlh-two.txt', status: 'PROCESSED', contentLength: 5, chunksCount: 1 }], page: 2, pageSize: 20, totalCount: 21, totalPages: 2 });
    render(<KnowledgeAdmin />);
    expect(await screen.findByText('xlh-one.txt')).toBeInTheDocument();
    expect(screen.getByText('第 1 / 2 页，共 21 份')).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: '下一页' }));
    expect(await screen.findByText('xlh-two.txt')).toBeInTheDocument();
    expect(api.listKnowledgeDocuments).toHaveBeenLastCalledWith(2);
    expect(screen.getByRole('button', { name: '下一页' })).toBeDisabled();
  });

  it('explains when advanced knowledge routes are disabled', async () => {
    api.listKnowledgeDocuments.mockRejectedValue({ status: 404 });
    render(<KnowledgeAdmin />);
    expect(await screen.findByText('当前部署未启用高级 AI / 知识库功能，知识管理功能不可用。')).toBeInTheDocument();
    expect(screen.queryByText(/LightRAG/i)).not.toBeInTheDocument();
    expect(screen.queryByLabelText('知识标题')).not.toBeInTheDocument();
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });

  it('updates account display name and bio and notifies parent', async () => {
    const onUserUpdated = vi.fn();
    api.updateAccountProfile.mockResolvedValue({
      id: '7',
      username: 'player',
      displayName: 'New Name',
      bio: 'PC roguelike player',
      role: 'user'
    });
    render(
      <AccountSettings
        user={{ id: '7', username: 'player', displayName: 'Player', bio: '', role: 'user' }}
        authBusy={false}
        onUserUpdated={onUserUpdated}
        onSignOut={vi.fn()}
      />
    );
    await screen.findByDisplayValue('rpg');
    fireEvent.change(screen.getByLabelText('个人显示名称'), { target: { value: 'New Name' } });
    fireEvent.change(screen.getByLabelText('个人简介'), { target: { value: 'PC roguelike player' } });
    fireEvent.click(screen.getByRole('button', { name: '保存资料' }));
    await waitFor(() => expect(api.updateAccountProfile).toHaveBeenCalledWith({ displayName: 'New Name', bio: 'PC roguelike player' }));
    expect(onUserUpdated).toHaveBeenCalledWith(expect.objectContaining({ displayName: 'New Name', bio: 'PC roguelike player' }));
    expect(await screen.findByText('个人资料已保存。')).toBeInTheDocument();
  });

  it('validates password length and mismatch and changes password', async () => {
    api.changeAccountPassword.mockResolvedValue(undefined);
    api.listAccountSessions.mockResolvedValue([
      { id: 'sess-1', userAgent: 'Chrome', clientIp: '127.0.0.1', createdAt: '2026-12-18T00:00:00Z', lastSeenAt: '2026-12-18T01:00:00Z', expiresAt: '2026-12-25T00:00:00Z', isCurrent: true }
    ]);
    render(<AccountSettings user={{ id: '7', username: 'player', displayName: 'Player', role: 'user' }} authBusy={false} onSignOut={vi.fn()} />);
    await screen.findByDisplayValue('rpg');

    fireEvent.change(screen.getByLabelText('当前密码'), { target: { value: 'oldpass123' } });
    fireEvent.change(screen.getByLabelText('新密码'), { target: { value: '12345678' } });
    fireEvent.change(screen.getByLabelText('确认新密码'), { target: { value: '87654321' } });
    fireEvent.click(screen.getByRole('button', { name: '更新密码' }));
    expect(await screen.findByText('两次输入的新密码不一致。')).toBeInTheDocument();
    expect(api.changeAccountPassword).not.toHaveBeenCalled();

    fireEvent.change(screen.getByLabelText('确认新密码'), { target: { value: '12345678' } });
    fireEvent.click(screen.getByRole('button', { name: '更新密码' }));
    await waitFor(() => expect(api.changeAccountPassword).toHaveBeenCalledWith({ currentPassword: 'oldpass123', newPassword: '12345678' }));
    expect(await screen.findByText('密码已修改，其他登录设备已自动下线。')).toBeInTheDocument();
  });

  it('lists active sessions and revokes single or all other devices', async () => {
    api.listAccountSessions.mockResolvedValue([
      { id: 'sess-cur', userAgent: 'Mac Chrome', clientIp: '10.0.0.1', createdAt: '2026-12-18T00:00:00Z', lastSeenAt: '2026-12-18T01:00:00Z', expiresAt: '2026-12-25T00:00:00Z', isCurrent: true },
      { id: 'sess-2', userAgent: 'iPhone Safari', clientIp: '10.0.0.2', createdAt: '2026-12-18T00:00:00Z', lastSeenAt: '2026-12-18T01:00:00Z', expiresAt: '2026-12-25T00:00:00Z', isCurrent: false },
      { id: 'sess-3', userAgent: 'Windows Edge', clientIp: '10.0.0.3', createdAt: '2026-12-18T00:00:00Z', lastSeenAt: '2026-12-18T01:00:00Z', expiresAt: '2026-12-25T00:00:00Z', isCurrent: false }
    ]);
    api.revokeAccountSession.mockResolvedValue(undefined);
    api.revokeOtherAccountSessions.mockResolvedValue(undefined);

    render(<AccountSettings user={{ id: '7', username: 'player', displayName: 'Player', role: 'user' }} authBusy={false} onSignOut={vi.fn()} />);
    expect(await screen.findByText('共 3 台活跃设备。')).toBeInTheDocument();
    expect(screen.getByText('iPhone Safari')).toBeInTheDocument();

    const revokeButtons = screen.getAllByRole('button', { name: '下线' });
    fireEvent.click(revokeButtons[0]);
    await waitFor(() => expect(api.revokeAccountSession).toHaveBeenCalledWith('sess-2'));
    expect(await screen.findByText('已下线该设备。')).toBeInTheDocument();
    expect(screen.queryByText('iPhone Safari')).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: '退出所有其他设备' }));
    await waitFor(() => expect(api.revokeOtherAccountSessions).toHaveBeenCalledOnce());
    expect(await screen.findByText('已退出所有其他设备。')).toBeInTheDocument();
    expect(screen.queryByText('Windows Edge')).not.toBeInTheDocument();
    expect(screen.getByText('Mac Chrome')).toBeInTheDocument();
  });
});
