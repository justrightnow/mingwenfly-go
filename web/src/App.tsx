import { useCallback, useEffect, useState } from 'react';
import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom';
import { api, ApiError, UNAUTHORIZED_EVENT } from './api';
import { Layout } from './components/Layout';
import { LoginPage } from './pages/Login';
import { DashboardPage } from './pages/Dashboard';
import { AccountsPage } from './pages/Accounts';
import { TransactionsPage } from './pages/Transactions';
import { ReportsPage } from './pages/Reports';
import { BudgetsPage } from './pages/Budgets';
import { RulesPage } from './pages/Rules';
import { RecurrencesPage } from './pages/Recurrences';
import { WebhooksPage } from './pages/Webhooks';
import { NotificationsPage } from './pages/Notifications';
import { ImportPage } from './pages/Import';
import { MailPage } from './pages/Mail';

type AuthState = 'checking' | 'ready' | 'login';

export default function App() {
  const [authState, setAuthState] = useState<AuthState>('checking');

  const probe = useCallback(async () => {
    try {
      await api.probe();
      setAuthState('ready');
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        setAuthState('login');
      } else {
        // Server unreachable or other error: let pages surface the message.
        setAuthState('ready');
      }
    }
  }, []);

  useEffect(() => {
    void probe();
  }, [probe]);

  useEffect(() => {
    const onUnauthorized = () => setAuthState('login');
    window.addEventListener(UNAUTHORIZED_EVENT, onUnauthorized);
    return () => window.removeEventListener(UNAUTHORIZED_EVENT, onUnauthorized);
  }, []);

  if (authState === 'checking') {
    return (
      <div className="splash">
        <span className="splash__seal">明</span>
        <p className="splash__text mono">OPENING LEDGER…</p>
      </div>
    );
  }

  if (authState === 'login') {
    return <LoginPage onSuccess={() => setAuthState('ready')} />;
  }

  return (
    <BrowserRouter>
      <Routes>
        <Route element={<Layout onLogout={() => void probe()} />}>
          <Route path="/" element={<DashboardPage />} />
          <Route path="/accounts" element={<AccountsPage />} />
          <Route path="/transactions" element={<TransactionsPage />} />
          <Route path="/reports" element={<ReportsPage />} />
          <Route path="/budgets" element={<BudgetsPage />} />
          <Route path="/rules" element={<RulesPage />} />
          <Route path="/recurrences" element={<RecurrencesPage />} />
          <Route path="/webhooks" element={<WebhooksPage />} />
          <Route path="/notifications" element={<NotificationsPage />} />
          <Route path="/imports" element={<ImportPage />} />
          <Route path="/mail" element={<MailPage />} />
          <Route path="*" element={<Navigate to="/" replace />} />
        </Route>
      </Routes>
    </BrowserRouter>
  );
}
