import { FormEvent, useEffect, useState } from 'react';
import { checkUsernameAvailable } from '../lib/api';

type AuthMode = 'login' | 'register';

type Props = {
  authMode: AuthMode;
  authBusy: boolean;
  username: string;
  displayName: string;
  password: string;
  error: string | null;
  onUsernameChange: (value: string) => void;
  onDisplayNameChange: (value: string) => void;
  onPasswordChange: (value: string) => void;
  onToggleMode: () => void;
  onSubmit: (event: FormEvent<HTMLFormElement>) => void;
};

function evaluatePasswordStrength(pw: string): { level: 'weak' | 'medium' | 'strong'; label: string } {
  if (pw.length < 8) return { level: 'weak', label: '长度不足 8 位' };
  let classes = 0;
  if (/[a-z]/.test(pw)) classes++;
  if (/[A-Z]/.test(pw)) classes++;
  if (/[0-9]/.test(pw)) classes++;
  if (/[^a-zA-Z0-9]/.test(pw)) classes++;
  if (pw.length >= 12 && classes >= 3) return { level: 'strong', label: '强' };
  if (pw.length >= 10 || classes >= 2) return { level: 'medium', label: '中' };
  return { level: 'weak', label: '偏弱（建议更长或混合字符）' };
}

export default function AuthCard({
  authMode,
  authBusy,
  username,
  displayName,
  password,
  error,
  onUsernameChange,
  onDisplayNameChange,
  onPasswordChange,
  onToggleMode,
  onSubmit
}: Props) {
  const [showPassword, setShowPassword] = useState(false);
  const [usernameStatus, setUsernameStatus] = useState<{ state: 'idle' | 'checking' | 'ok' | 'taken'; text: string }>({
    state: 'idle',
    text: ''
  });

  useEffect(() => {
    if (authMode !== 'register') {
      setUsernameStatus({ state: 'idle', text: '' });
      return;
    }
    const trimmed = username.trim().toLowerCase();
    if (!trimmed) {
      setUsernameStatus({ state: 'idle', text: '' });
      return;
    }
    if (!/^[a-z0-9_]{3,32}$/.test(trimmed)) {
      setUsernameStatus({ state: 'taken', text: '需为 3-32 位小写字母、数字或下划线' });
      return;
    }
    const controller = new AbortController();
    setUsernameStatus({ state: 'checking', text: '正在检查用户名…' });
    const timer = window.setTimeout(() => {
      checkUsernameAvailable(trimmed, controller.signal)
        .then((res) => {
          if (controller.signal.aborted) return;
          if (res.available) {
            setUsernameStatus({ state: 'ok', text: '用户名可用' });
          } else {
            setUsernameStatus({ state: 'taken', text: res.reason || '该用户名已被占用' });
          }
        })
        .catch(() => {
          if (!controller.signal.aborted) setUsernameStatus({ state: 'idle', text: '' });
        });
    }, 320);
    return () => {
      window.clearTimeout(timer);
      controller.abort();
    };
  }, [authMode, username]);

  const strength = password ? evaluatePasswordStrength(password) : null;

  return (
    <form className="auth-card xlh-auth-card-v2" aria-busy={authBusy} onSubmit={onSubmit}>
      <div className="xlh-auth-head">
        <span className="portal-mark" aria-hidden="true" />
        <div>
          <h1>{authMode === 'login' ? '登录小蓝盒' : '注册小蓝盒'}</h1>
          <p className="xlh-auth-sub">
            {authMode === 'login' ? '欢迎回来，继续探索游戏社区与 AI 助手' : '创建你的玩家账号，参与攻略讨论与收藏'}
          </p>
        </div>
      </div>

      <label className="xlh-auth-field">
        <span>用户名</span>
        <input
          autoComplete="username"
          value={username}
          onChange={(event) => onUsernameChange(event.target.value)}
          placeholder="3-32 位小写字母、数字或下划线"
          required
        />
        {authMode === 'register' && usernameStatus.state !== 'idle' ? (
          <small className={`xlh-auth-hint ${usernameStatus.state}`}>{usernameStatus.text}</small>
        ) : null}
      </label>

      {authMode === 'register' ? (
        <label className="xlh-auth-field">
          <span>显示名称</span>
          <input
            value={displayName}
            maxLength={32}
            onChange={(event) => onDisplayNameChange(event.target.value)}
            placeholder="社区展示昵称"
            required
          />
        </label>
      ) : null}

      <div className="xlh-auth-field">
        <div className="xlh-auth-field-row">
          <label htmlFor="xlh-auth-password">密码</label>
          <button
            type="button"
            className="xlh-pw-toggle"
            onClick={() => setShowPassword((prev) => !prev)}
          >
            {showPassword ? '隐藏密码' : '显示密码'}
          </button>
        </div>
        <input
          id="xlh-auth-password"
          type={showPassword ? 'text' : 'password'}
          autoComplete={authMode === 'login' ? 'current-password' : 'new-password'}
          minLength={8}
          maxLength={64}
          value={password}
          onChange={(event) => onPasswordChange(event.target.value)}
          placeholder="请输入 8-64 位密码"
          required
        />
        {authMode === 'register' && strength ? (
          <div className={`xlh-pw-strength ${strength.level}`}>
            <span className="xlh-pw-bar" />
            <small>密码强度：{strength.label}（{password.length}/64）</small>
          </div>
        ) : null}
      </div>

      <button type="submit" className="xlh-auth-submit" disabled={authBusy || (authMode === 'register' && usernameStatus.state === 'taken')}>
        {authMode === 'login' ? '登录' : '创建账号'}
      </button>

      <button className="text-button" type="button" disabled={authBusy} onClick={onToggleMode}>
        {authMode === 'login' ? '没有账号？立即注册' : '已有账号？返回登录'}
      </button>

      {error ? <div className="error-banner" role="alert">{error}</div> : null}
    </form>
  );
}
