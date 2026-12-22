import { NavLink, Outlet } from 'react-router-dom';
import { getToken, setToken } from '../api';

const navItems = [
  { to: '/accounts', index: '01', label: '账户', sub: 'Accounts' },
  { to: '/transactions', index: '02', label: '交易', sub: 'Transactions' },
  { to: '/reports', index: '03', label: '报表', sub: 'Reports' },
  { to: '/budgets', index: '04', label: '预算', sub: 'Budgets' },
  { to: '/rules', index: '05', label: '规则', sub: 'Rules' },
  { to: '/recurrences', index: '06', label: '周期交易', sub: 'Recurrences' },
  { to: '/webhooks', index: '07', label: 'Webhook', sub: 'Webhooks' },
  { to: '/notifications', index: '08', label: '通知', sub: 'Notifications' },
  { to: '/imports', index: '11', label: '导入', sub: 'Imports' },
  { to: '/mail', index: '12', label: '邮箱', sub: 'Mail' },
];

export function Layout({ onLogout }: { onLogout: () => void }) {
  const hasToken = Boolean(getToken());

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
          <p className="nav__label">账簿 / BOOKS</p>
          {navItems.map((item) => (
            <NavLink
              key={item.to}
              to={item.to}
              className={({ isActive }) => `nav__item${isActive ? ' nav__item--active' : ''}`}
            >
              <span className="nav__index">{item.index}</span>
              <span className="nav__text">
                <span className="nav__zh">{item.label}</span>
                <span className="nav__en">{item.sub}</span>
              </span>
            </NavLink>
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
