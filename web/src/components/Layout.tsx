import { useEffect, useState } from 'react';
import { NavLink, Outlet } from 'react-router-dom';
import { api, getToken, NOTIFICATIONS_CHANGED_EVENT, setToken } from '../api';

interface NavItem {
  to: string;
  index: string;
  label: string;
  sub: string;
  badge?: 'notifications';
}

const navGroups: Array<{ label: string; items: NavItem[] }> = [
  {
    label: '总览 / OVERVIEW',
    items: [
      { to: '/', index: '00', label: '首页', sub: 'Dashboard' },
      { to: '/accounts', index: '01', label: '账户', sub: 'Accounts' },
      { to: '/transactions', index: '02', label: '交易', sub: 'Transactions' },
      { to: '/reports', index: '03', label: '报表', sub: 'Reports' },
    ],
  },
  {
    label: '规划 / PLAN',
    items: [
      { to: '/budgets', index: '04', label: '预算', sub: 'Budgets' },
      { to: '/recurrences', index: '06', label: '周期交易', sub: 'Recurrences' },
      { to: '/rules', index: '05', label: '规则', sub: 'Rules' },
    ],
  },
  {
    label: '数据 / DATA',
    items: [
      { to: '/imports', index: '11', label: '导入', sub: 'Imports' },
      { to: '/mail', index: '12', label: '邮箱', sub: 'Mail' },
    ],
  },
  {
    label: '资产与连接 / ASSETS',
    items: [
      { to: '/webhooks', index: '07', label: 'Webhook', sub: 'Webhooks' },
      { to: '/notifications', index: '08', label: '通知', sub: 'Notifications', badge: 'notifications' },
    ],
  },
];

export function Layout({ onLogout }: { onLogout: () => void }) {
  const hasToken = Boolean(getToken());
  const [unreadCount, setUnreadCount] = useState(0);

  useEffect(() => {
    let cancelled = false;

    async function refresh() {
      try {
        const notes = await api.notifications(true);
        if (!cancelled) setUnreadCount(notes.length);
      } catch {
        // Badge polling is best-effort; page-level requests surface real errors.
      }
    }

    void refresh();
    const timer = window.setInterval(() => void refresh(), 30000);
    const onChanged = () => void refresh();
    const onVisible = () => {
      if (document.visibilityState === 'visible') void refresh();
    };
    window.addEventListener(NOTIFICATIONS_CHANGED_EVENT, onChanged);
    document.addEventListener('visibilitychange', onVisible);
    return () => {
      cancelled = true;
      window.clearInterval(timer);
      window.removeEventListener(NOTIFICATIONS_CHANGED_EVENT, onChanged);
      document.removeEventListener('visibilitychange', onVisible);
    };
  }, []);

  return (
    <div className="shell">
      <aside className="sidebar">
        <div className="brand">
          <span className="brand__seal" aria-hidden="true">
            明
          </span>
          <div>
            <p className="brand__name">Mingwen</p>
            <p className="brand__sub">LEDGER · 账本</p>
          </div>
        </div>

        <nav className="nav" aria-label="主导航">
          {navGroups.map((group) => (
            <div className="nav-group" key={group.label}>
              <p className="nav__label">{group.label}</p>
              {group.items.map((item) => (
                <NavLink
                  key={item.to}
                  to={item.to}
                  end={item.to === '/'}
                  className={({ isActive }) => `nav__item${isActive ? ' nav__item--active' : ''}`}
                >
                  <span className="nav__index">{item.index}</span>
                  <span className="nav__text">
                    <span className="nav__zh">{item.label}</span>
                    <span className="nav__en">{item.sub}</span>
                  </span>
                  {item.badge === 'notifications' && unreadCount > 0 ? (
                    <span className="nav__badge" aria-label={`${unreadCount} 条未读通知`}>
                      {unreadCount > 99 ? '99+' : unreadCount}
                    </span>
                  ) : null}
                </NavLink>
              ))}
            </div>
          ))}
        </nav>

        <div className="sidebar__foot">
          <div className="sidebar__status">
            <span className="dot" aria-hidden="true" />
            <span>本地账本已连接</span>
          </div>
          <div className="sidebar__auth">
            <span className="mono">{hasToken ? '已登录' : '免登录模式'}</span>
            {hasToken ? (
              <button
                className="link-btn"
                onClick={() => {
                  setToken(null);
                  onLogout();
                }}
              >
                退出
              </button>
            ) : null}
          </div>
          <a className="sidebar__link" href="/openapi.json" target="_blank" rel="noreferrer">
            OpenAPI 文档 ↗
          </a>
        </div>
      </aside>

      <main className="main">
        <div className="main__inner">
          <Outlet />
        </div>
      </main>
    </div>
  );
}
