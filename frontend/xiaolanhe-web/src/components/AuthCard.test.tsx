import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import AuthCard from './AuthCard';

const api = vi.hoisted(() => ({
  checkUsernameAvailable: vi.fn()
}));
vi.mock('../lib/api', () => api);

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  vi.useRealTimers();
});

describe('AuthCard', () => {
  it('toggles password visibility', () => {
    render(
      <AuthCard
        authMode="login"
        authBusy={false}
        username="red"
        displayName=""
        password="secretpassword"
        error={null}
        onUsernameChange={vi.fn()}
        onDisplayNameChange={vi.fn()}
        onPasswordChange={vi.fn()}
        onToggleMode={vi.fn()}
        onSubmit={vi.fn()}
      />
    );
    const input = screen.getByPlaceholderText('请输入 8-64 位密码');
    expect(input).toHaveAttribute('type', 'password');
    fireEvent.click(screen.getByRole('button', { name: '显示密码' }));
    expect(input).toHaveAttribute('type', 'text');
    fireEvent.click(screen.getByRole('button', { name: '隐藏密码' }));
    expect(input).toHaveAttribute('type', 'password');
  });

  it('checks username availability in register mode and blocks submit when taken', async () => {
    vi.useFakeTimers();
    api.checkUsernameAvailable.mockResolvedValueOnce({ available: false, reason: '该用户名已被占用' });

    render(
      <AuthCard
        authMode="register"
        authBusy={false}
        username="taken_user"
        displayName="Taken"
        password="12345678"
        error={null}
        onUsernameChange={vi.fn()}
        onDisplayNameChange={vi.fn()}
        onPasswordChange={vi.fn()}
        onToggleMode={vi.fn()}
        onSubmit={vi.fn()}
      />
    );

    await act(async () => {
      vi.advanceTimersByTime(350);
      await Promise.resolve();
    });

    expect(api.checkUsernameAvailable).toHaveBeenCalledWith('taken_user', expect.any(AbortSignal));
    expect(screen.getByText('该用户名已被占用')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: '创建账号' })).toBeDisabled();
  });

  it('shows non-blocking password strength indicator and allows 8-char numeric password', async () => {
    vi.useFakeTimers();
    api.checkUsernameAvailable.mockResolvedValueOnce({ available: true });

    render(
      <AuthCard
        authMode="register"
        authBusy={false}
        username="fresh_user"
        displayName="Fresh"
        password="12345678"
        error={null}
        onUsernameChange={vi.fn()}
        onDisplayNameChange={vi.fn()}
        onPasswordChange={vi.fn()}
        onToggleMode={vi.fn()}
        onSubmit={vi.fn()}
      />
    );

    await act(async () => {
      vi.advanceTimersByTime(350);
      await Promise.resolve();
    });

    expect(screen.getByText('用户名可用')).toBeInTheDocument();
    expect(screen.getByText(/密码强度：偏弱.*（8\/64）/)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: '创建账号' })).not.toBeDisabled();
  });
});
