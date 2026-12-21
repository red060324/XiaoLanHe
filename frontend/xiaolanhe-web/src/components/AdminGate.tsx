import { useCallback, useEffect, useRef, useState, type ReactNode } from 'react';
import { getMe, watchAdminDenials, type User } from '../lib/api';

type AdminGateProps = {
  onIdentity: (user: User | null) => void;
  onExit: () => void;
  onLogin: () => void;
  children: (user: User) => ReactNode;
};

type GateState =
  | { kind: 'checking' }
  | { kind: 'allowed'; user: User }
  | { kind: 'guest'; expired: boolean }
  | { kind: 'forbidden'; demoted: boolean }
  | { kind: 'denied' }
  | { kind: 'error' };

export default function AdminGate({ onIdentity, onExit, onLogin, children }: AdminGateProps) {
  const [state, setState] = useState<GateState>({ kind: 'checking' });
  const reqIdRef = useRef(0);
  const unwatchRef = useRef<(() => void) | null>(null);
  const onIdentityRef = useRef(onIdentity);
  onIdentityRef.current = onIdentity;

  const clearWatch = useCallback(() => {
    const unwatch = unwatchRef.current;
    unwatchRef.current = null;
    unwatch?.();
  }, []);

  const verify: (fromDenial: boolean) => Promise<void> = useCallback(
    async (fromDenial: boolean) => {
      clearWatch();
      const reqId = ++reqIdRef.current;
      setState({ kind: 'checking' });

      try {
        const user = await getMe();
        if (reqId !== reqIdRef.current) return;
        onIdentityRef.current(user);

        if (!user) {
          setState({ kind: 'guest', expired: fromDenial });
        } else if (user.role !== 'admin') {
          setState({ kind: 'forbidden', demoted: fromDenial });
        } else if (fromDenial) {
          setState({ kind: 'denied' });
        } else {
          unwatchRef.current = watchAdminDenials(() => {
            if (reqId !== reqIdRef.current) return;
            void verify(true);
          });
          setState({ kind: 'allowed', user });
        }
      } catch {
        if (reqId !== reqIdRef.current) return;
        onIdentityRef.current(null);
        setState({ kind: 'error' });
      }
    },
    [clearWatch],
  );

  useEffect(() => {
    void verify(false);
    const onPageShow = (event: PageTransitionEvent) => {
      if (event.persisted) void verify(false);
    };
    window.addEventListener('pageshow', onPageShow);
    return () => {
      window.removeEventListener('pageshow', onPageShow);
      reqIdRef.current += 1;
      clearWatch();
    };
  }, [clearWatch, verify]);

  if (state.kind === 'allowed') {
    return <>{children(state.user)}</>;
  }

  return (
    <section className="admin-gate">
      {state.kind === 'checking' && <p>正在验证管理员权限...</p>}
      {state.kind === 'guest' && (
        <>
          <p>{state.expired ? '会话已失效，请重新登录' : '请先登录后访问管理后台'}</p>
          <button type="button" onClick={onLogin}>
            前往登录
          </button>
          <button type="button" onClick={onExit}>
            返回小蓝盒
          </button>
        </>
      )}
      {state.kind === 'forbidden' && (
        <>
          <p>{state.demoted ? '管理员权限已变更，无权限访问管理后台' : '无权限访问管理后台'}</p>
          <button type="button" onClick={onExit}>
            返回小蓝盒
          </button>
        </>
      )}
      {(state.kind === 'denied' || state.kind === 'error') && (
        <>
          <p>{state.kind === 'denied' ? '管理员访问已被拒绝，请确认权限后重试' : '网络异常，权限验证失败'}</p>
          <button type="button" onClick={() => void verify(false)}>
            重试
          </button>
          <button type="button" onClick={onExit}>
            返回小蓝盒
          </button>
        </>
      )}
    </section>
  );
}
