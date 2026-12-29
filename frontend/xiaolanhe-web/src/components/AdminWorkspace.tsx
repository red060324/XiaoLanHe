import { useEffect, useRef, useState, type ReactNode } from 'react';
import { adminTools, type AdminPage } from '../lib/adminRoute';
import './AdminWorkspace.css';

export interface AdminWorkspaceProps {
  page: AdminPage;
  name: string;
  homeOverview?: ReactNode;
  children: ReactNode;
  onNavigate: (page: AdminPage) => void;
  onExit: () => void;
  onSignOut: () => void;
}

type NavPage = Exclude<AdminPage, 'unknown'>;
const ICONS: Record<NavPage | 'menu' | 'close' | 'exit' | 'signout' | 'arrow', string> = {
  home: 'M3 10.5 12 3l9 7.5M5.5 9.5V20h13V9.5M9.5 20v-6h5v6',
  channels: 'M4 4h6.5v6.5H4zM13.5 4H20v6.5h-6.5zM4 13.5h6.5V20H4zM13.5 13.5H20V20h-6.5z',
  topics: 'M9 4 7 20M17 4l-2 16M4 9.5h16M3.5 14.5h16',
  posts: 'M6 4h12a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2ZM8 9h8M8 13h8M8 17h5',
  knowledge:
    'M5 4.5A2.5 2.5 0 0 1 7.5 2H19v18H7.5A2.5 2.5 0 0 0 5 22V4.5ZM5 18.5A2.5 2.5 0 0 1 7.5 16H19M9.5 7h5.5M9.5 11h4',
  graph:
    'M6 9.5a2.5 2.5 0 1 0 0 5 2.5 2.5 0 0 0 0-5ZM17.5 3.5a2.5 2.5 0 1 0 0 5 2.5 2.5 0 0 0 0-5ZM17.5 15.5a2.5 2.5 0 1 0 0 5 2.5 2.5 0 0 0 0-5ZM8.3 10.8 15.2 7.2M8.3 13.2 15.2 16.8',
  observability: 'M3 12h4l2.5-6 4 12 2.5-6H21',
  eval: 'M9 11l3 3L22 4M21 12v7a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11',
  menu: 'M4 7h16M4 12h16M4 17h16',
  close: 'M6 6 18 18M18 6 6 18',
  exit: 'M10 6 4 12l6 6M4 12h15',
  signout:
    'M14 7V5a2 2 0 0 0-2-2H6a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h6a2 2 0 0 0 2-2v-2M10 12h10M17 8.5 20.5 12 17 15.5',
  arrow: 'M5 12h14M13 6l6 6-6 6',
};
const Icon = ({ name }: { name: keyof typeof ICONS }) => (
  <svg className="xlh-admin-icon" viewBox="0 0 24 24" aria-hidden="true">
    <path d={ICONS[name]} />
  </svg>
);

export default function AdminWorkspace({
  page,
  name,
  homeOverview,
  children,
  onNavigate,
  onExit,
  onSignOut,
}: AdminWorkspaceProps) {
  const drawerRef = useRef<HTMLDialogElement>(null);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const [drawerOpen, setDrawerOpen] = useState(false);
  const isGraph = page === 'graph';
  const tool = adminTools.find((t) => t.key === page);
  const displayName = name.trim() || '管理员';
  const heading = page === 'home' ? '管理后台' : page === 'unknown' ? '页面不存在' : (tool?.title ?? '管理后台');
  const navItems: { key: NavPage; title: string }[] = [{ key: 'home', title: '首页' }, ...adminTools];

  const closeDrawer = () => {
    if (drawerRef.current?.open) drawerRef.current.close();
  };
  const openDrawer = () => {
    const d = drawerRef.current;
    if (!d || d.open) return;
    setDrawerOpen(true);
    d.showModal();
  };
  const onClose = () => {
    setDrawerOpen(false);
    if (!window.matchMedia?.('(min-width: 901px)').matches) triggerRef.current?.focus();
  };
  const go = (target: NavPage) => {
    closeDrawer();
    onNavigate(target);
  };

  useEffect(() => {
    const mq = window.matchMedia?.('(min-width: 901px)');
    if (!mq) return;
    const onChange = (e: MediaQueryListEvent) => {
      if (e.matches) closeDrawer();
    };
    mq.addEventListener('change', onChange);
    return () => mq.removeEventListener('change', onChange);
  }, []);

  const renderPanel = (inDrawer: boolean) => (
    <>
      <div className="xlh-admin-brand">
        <span className="xlh-admin-brand-mark" aria-hidden="true">
          蓝
        </span>
        <div className="xlh-admin-brand-text">
          <strong>管理后台</strong>
          <span>小蓝盒运营工作台</span>
        </div>
        {inDrawer && (
          <button type="button" className="xlh-admin-icon-btn" aria-label="关闭导航菜单" onClick={closeDrawer}>
            <Icon name="close" />
          </button>
        )}
      </div>
      <nav className="xlh-admin-nav" aria-label={inDrawer ? '移动端功能导航' : '功能导航'}>
        {navItems.map((item) => (
          <button
            key={item.key}
            type="button"
            className={`xlh-admin-nav-item${page === item.key ? ' is-active' : ''}`}
            aria-current={page === item.key ? 'page' : undefined}
            onClick={() => go(item.key)}
          >
            <Icon name={item.key} />
            <span>{item.title}</span>
          </button>
        ))}
      </nav>
      <div className="xlh-admin-footer">
        <div className="xlh-admin-user" title={displayName}>
          <span className="xlh-admin-user-dot" aria-hidden="true" />
          <span>{displayName}</span>
        </div>
        <button
          type="button"
          className="xlh-admin-ghost-btn"
          onClick={() => {
            closeDrawer();
            onExit();
          }}
        >
          <Icon name="exit" />
          <span>返回小蓝盒</span>
        </button>
        <button
          type="button"
          className="xlh-admin-ghost-btn is-muted"
          onClick={() => {
            closeDrawer();
            onSignOut();
          }}
        >
          <Icon name="signout" />
          <span>退出登录</span>
        </button>
      </div>
    </>
  );

  return (
    <div className={`xlh-admin${isGraph ? ' xlh-admin--graph' : ''}`}>
      <aside className="xlh-admin-sidebar" aria-label="管理后台导航">
        {renderPanel(false)}
      </aside>
      <div className="xlh-admin-shell">
        <header className="xlh-admin-topbar">
          <div className="xlh-admin-topbar-left">
            <button
              ref={triggerRef}
              type="button"
              className="xlh-admin-icon-btn"
              aria-label="打开导航菜单"
              aria-expanded={drawerOpen}
              aria-controls="xlh-admin-drawer"
              onClick={openDrawer}
            >
              <Icon name="menu" />
            </button>
            <span className="xlh-admin-topbar-title">{heading}</span>
          </div>
          <button type="button" className="xlh-admin-top-btn" onClick={onExit}>
            返回小蓝盒
          </button>
        </header>
        <main className={`xlh-admin-main${isGraph ? ' xlh-admin-main--graph' : ''}`}>
          {page === 'home' ? (
            <section className="xlh-admin-home" aria-labelledby="xlh-admin-title">
              <div className="xlh-admin-head">
                <h1 id="xlh-admin-title">管理后台</h1>
                <p>管理社区内容、知识库与系统观测。</p>
              </div>
              {homeOverview}
              <div className="xlh-admin-grid">
                {adminTools.map((t) => (
                  <button
                    key={t.key}
                    type="button"
                    className="xlh-admin-card"
                    aria-label={t.title}
                    onClick={() => onNavigate(t.key)}
                  >
                    <span className="xlh-admin-card-icon">
                      <Icon name={t.key} />
                    </span>
                    <span className="xlh-admin-card-body">
                      <span className="xlh-admin-card-title">{t.title}</span>
                      <span className="xlh-admin-card-desc">{t.description}</span>
                    </span>
                    <span className="xlh-admin-card-arrow" aria-hidden="true">
                      <Icon name="arrow" />
                    </span>
                  </button>
                ))}
              </div>
            </section>
          ) : page === 'unknown' ? (
            <section className="xlh-admin-unknown settings-card" aria-labelledby="xlh-admin-title">
              <h1 id="xlh-admin-title">未找到该管理页面</h1>
              <p>当前地址不对应已开放的管理工具，请返回管理后台首页重新选择。</p>
              <button type="button" className="xlh-admin-primary-btn" onClick={() => onNavigate('home')}>
                返回管理后台
              </button>
            </section>
          ) : isGraph ? (
            <section className="xlh-admin-graph-stage" aria-label={tool?.title ?? '知识图谱'}>
              <h1 className="xlh-admin-graph-title">{tool?.title ?? '知识图谱'}</h1>
              <div className="xlh-admin-graph-body">{children}</div>
            </section>
          ) : (
            <section className="xlh-admin-subpage" aria-labelledby="xlh-admin-title">
              <div className="xlh-admin-head">
                <h1 id="xlh-admin-title">{tool?.title}</h1>
                {tool?.description && <p>{tool.description}</p>}
              </div>
              <div className="xlh-admin-subpage-body">{children}</div>
            </section>
          )}
        </main>
      </div>
      <dialog
        id="xlh-admin-drawer"
        ref={drawerRef}
        className="xlh-admin-drawer"
        aria-label="管理后台导航菜单"
        onClose={onClose}
        onClick={(e) => {
          if (e.target === e.currentTarget) closeDrawer();
        }}
      >
        {drawerOpen && <div className="xlh-admin-drawer-panel">{renderPanel(true)}</div>}
      </dialog>
    </div>
  );
}
