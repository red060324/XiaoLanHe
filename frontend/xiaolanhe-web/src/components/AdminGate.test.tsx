// components/AdminGate.test.tsx
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import AdminGate from './AdminGate';
import { getMe, watchAdminDenials } from '../lib/api';

vi.mock('../lib/api', () => ({
  getMe: vi.fn(),
  watchAdminDenials: vi.fn(),
}));

const adminUser = {
  id: '1',
  displayName: '用户',
  username: 'user',
  role: 'admin' as const,
};

const normalUser = {
  id: '1',
  displayName: '用户',
  username: 'user',
  role: 'user' as const,
};

let currentOnDenied: (() => void) | null = null;

function renderGate(overrides?: {
  onIdentity?: (user: import("../lib/api").User | null) => void;
  onExit?: () => void;
  onLogin?: () => void;
}) {
  const onIdentity = overrides?.onIdentity ?? vi.fn();
  const onExit = overrides?.onExit ?? vi.fn();
  const onLogin = overrides?.onLogin ?? vi.fn();

  render(
    <AdminGate onIdentity={onIdentity} onExit={onExit} onLogin={onLogin}>
      {(user) => <div data-testid="admin-content">管理面板-{user.displayName}</div>}
    </AdminGate>,
  );

  return { onIdentity, onExit, onLogin };
}

beforeEach(() => {
  currentOnDenied = null;
  vi.mocked(watchAdminDenials).mockImplementation((onDenied: () => void) => {
    currentOnDenied = onDenied;
    return () => {
      if (currentOnDenied === onDenied) {
        currentOnDenied = null;
      }
    };
  });
});

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe('AdminGate', () => {
  it('getMe pending 时不展示 children，游客返回 null 后展示“前往登录”按钮', async () => {
    let resolveMe!: (value: typeof adminUser | null) => void;
    vi.mocked(getMe).mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          resolveMe = resolve;
        }),
    );

    const { onLogin } = renderGate();
    expect(screen.queryByTestId('admin-content')).toBeNull();

    await act(async () => {
      resolveMe(null);
    });

    const loginBtn = await screen.findByRole('button', { name: /前往登录/ });
    expect(screen.queryByTestId('admin-content')).toBeNull();

    fireEvent.click(loginBtn);
    expect(onLogin).toHaveBeenCalledTimes(1);
  });

  it('普通用户显示“无权限”且不展示 children', async () => {
    vi.mocked(getMe).mockResolvedValueOnce(normalUser);

    const { onIdentity } = renderGate();

    expect(await screen.findByText(/无权限/)).toBeTruthy();
    expect(screen.queryByTestId('admin-content')).toBeNull();
    expect(onIdentity).toHaveBeenCalledWith(normalUser);
  });

  it('断网失败时可点击“重试”，恢复后展示 children', async () => {
    vi.mocked(getMe)
      .mockRejectedValueOnce(new Error('Network Error'))
      .mockResolvedValueOnce(adminUser);

    renderGate();

    const retryBtn = await screen.findByRole('button', { name: /重试/ });
    expect(screen.queryByTestId('admin-content')).toBeNull();

    fireEvent.click(retryBtn);

    expect(await screen.findByTestId('admin-content')).toBeTruthy();
    expect(getMe).toHaveBeenCalledTimes(2);
  });

  it('拒绝回调触发后旧 children 立刻卸载，复核仍为 admin 也必须点击“重试”才恢复', async () => {
    vi.mocked(getMe).mockResolvedValue(adminUser);

    renderGate();
    expect(await screen.findByTestId('admin-content')).toBeTruthy();
    expect(currentOnDenied).not.toBeNull();

    act(() => {
      currentOnDenied?.();
    });
    expect(screen.queryByTestId('admin-content')).toBeNull();

    const retryBtn = await screen.findByRole('button', { name: /重试/ });
    expect(screen.queryByTestId('admin-content')).toBeNull();

    fireEvent.click(retryBtn);
    expect(await screen.findByTestId('admin-content')).toBeTruthy();
  });

  it('拒绝回调触发后复核变为普通用户时显示“无权限”且无旧 children 残留', async () => {
    vi.mocked(getMe).mockResolvedValueOnce(adminUser).mockResolvedValue(normalUser);

    renderGate();
    expect(await screen.findByTestId('admin-content')).toBeTruthy();

    act(() => {
      currentOnDenied?.();
    });
    expect(screen.queryByTestId('admin-content')).toBeNull();

    const retryBtn = screen.queryByRole('button', { name: /重试/ });
    if (retryBtn) {
      fireEvent.click(retryBtn);
    }

    expect(await screen.findByText(/无权限/)).toBeTruthy();
    expect(screen.queryByTestId('admin-content')).toBeNull();
  });
});
