import { useCallback, useEffect, useMemo, useState } from 'react';
import { Link } from 'react-router-dom';
import {
  api,
  type Account,
  type BudgetUsage,
  type Category,
  type Notification,
  type Recurrence,
  type Rule,
  type Summary,
  type Transaction,
} from '../api';
import {
  errorMessage,
  flowAccounts,
  formatDate,
  formatDateTime,
  formatMoney,
  signedAmount,
  toDateInput,
  transactionTypeLabels,
} from '../format';
import { Button, LoadingRows, Notice, PageHeader } from '../components/ui';

const ONBOARDING_DISMISSED_KEY = 'mingwenfly.onboarding.dismissed';

function monthRange(): { date_from: string; date_to: string } {
  const now = new Date();
  const first = new Date(now.getFullYear(), now.getMonth(), 1);
  const last = new Date(now.getFullYear(), now.getMonth() + 1, 0);
  return { date_from: toDateInput(first), date_to: toDateInput(last) };
}

export function DashboardPage() {
  const [summary, setSummary] = useState<Summary | null>(null);
  const [accounts, setAccounts] = useState<Account[]>([]);
  const [categories, setCategories] = useState<Category[]>([]);
  const [budgets, setBudgets] = useState<BudgetUsage[]>([]);
  const [transactions, setTransactions] = useState<Transaction[]>([]);
  const [recurrences, setRecurrences] = useState<Recurrence[]>([]);
  const [rules, setRules] = useState<Rule[]>([]);
  const [unread, setUnread] = useState<Notification[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [onboardingDismissed, setOnboardingDismissed] = useState(
    () => localStorage.getItem(ONBOARDING_DISMISSED_KEY) === '1',
  );

  const load = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const range = monthRange();
      const [sum, acc, cats, budgetList, txs, recs, ruleList, notes] = await Promise.all([
        api.summary(undefined, range),
        api.accounts(),
        api.categories(),
        api.budgets(),
        api.transactions(),
        api.recurrences(),
        api.rules(),
        api.notifications(true),
      ]);
      setSummary(sum);
      setAccounts(acc);
      setCategories(cats);
      setBudgets(budgetList);
      setTransactions(txs);
      setRecurrences(recs);
      setRules(ruleList);
      setUnread(notes);
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  const accountMap = useMemo(() => new Map(accounts.map((a) => [a.id, a])), [accounts]);
  const categoryMap = useMemo(() => new Map(categories.map((c) => [c.id, c.name])), [categories]);
  const accountName = (id: string) => accountMap.get(id)?.name ?? '未知账户';

  const currency = summary?.display_currency || accounts[0]?.currency || 'CNY';

  const recentTransactions = useMemo(
    () =>
      [...transactions]
        .sort((a, b) => b.date.localeCompare(a.date) || b.created_at.localeCompare(a.created_at))
        .slice(0, 6),
    [transactions],
  );

  const upcomingRecurrences = useMemo(
    () =>
      [...recurrences]
        .filter((r) => r.active)
        .sort((a, b) => a.next_date.localeCompare(b.next_date))
        .slice(0, 5),
    [recurrences],
  );

  const activeBudgets = useMemo(
    () => budgets.filter((b) => b.active).sort((a, b) => b.percent - a.percent).slice(0, 4),
    [budgets],
  );

  const onboardingSteps = useMemo(
    () => [
      {
        key: 'account',
        title: '创建账户',
        sub: '添加银行、现金或信用卡账户',
        to: '/accounts?new=1',
        done: accounts.length > 0,
      },
      {
        key: 'transaction',
        title: '记下第一笔',
        sub: '记录一笔收入或支出',
        to: '/transactions?new=1',
        done: (summary?.transaction_count ?? 0) > 0 || transactions.length > 0,
      },
      {
        key: 'budget',
        title: '设置预算',
        sub: '给常用分类设一个上限',
        to: '/budgets',
        done: budgets.length > 0,
      },
      {
        key: 'recurrence',
        title: '周期交易',
        sub: '房租、订阅等自动入账',
        to: '/recurrences',
        done: recurrences.length > 0,
      },
      {
        key: 'rule',
        title: '自动化规则',
        sub: '按关键词自动分类、打标签',
        to: '/rules',
        done: rules.length > 0,
      },
    ],
    [accounts.length, budgets.length, recurrences.length, rules.length, summary?.transaction_count, transactions.length],
  );

  const completedSteps = onboardingSteps.filter((step) => step.done).length;
  const showOnboarding = !onboardingDismissed && completedSteps < onboardingSteps.length;

  function dismissOnboarding() {
    localStorage.setItem(ONBOARDING_DISMISSED_KEY, '1');
    setOnboardingDismissed(true);
  }

  const income = Number(summary?.income ?? 0);
  const expense = Number(summary?.expense ?? 0);
  const net = Number(summary?.net ?? 0);
  const netWorth = Number(summary?.net_worth ?? 0);

  return (
    <div className="page">
      <PageHeader
        index="00"
        eyebrow="DASHBOARD / 首页"
        title="账本总览"
        description="本月收支、预算进度、周期交易与待处理通知，一屏看清账本的当前状态。"
        actions={
          <>
            <Button variant="secondary" onClick={() => void load()} loading={loading}>
              刷新
            </Button>
            <Link className="btn btn--primary" to="/transactions?new=1">
              记一笔
            </Link>
          </>
        }
      />

      {error ? <Notice tone="error">{error}</Notice> : null}

      {loading && !summary ? (
        <section className="sheet">
          <LoadingRows rows={6} />
        </section>
      ) : (
        <>
          {showOnboarding ? (
            <section className="onboard reveal" style={{ animationDelay: '60ms' }}>
              <div className="onboard__head">
                <div>
                  <h2>首次使用引导</h2>
                  <p>
                    完成 {completedSteps} / {onboardingSteps.length} 步，账本会越来越顺手。
                  </p>
                </div>
                <Button variant="quiet" className="onboard__dismiss" onClick={dismissOnboarding}>
                  不再提示
                </Button>
              </div>
              <div className="onboard__progress" aria-hidden="true">
                <span
                  className="onboard__progress-fill"
                  style={{ width: `${(completedSteps / onboardingSteps.length) * 100}%` }}
                />
              </div>
              <div className="onboard__steps">
                {onboardingSteps.map((step, index) => (
                  <Link
                    key={step.key}
                    to={step.to}
                    className={`onboard__step${step.done ? ' onboard__step--done' : ''}`}
                  >
                    <span className="onboard__step-mark">
                      {step.done ? '✓ 已完成' : `${String(index + 1).padStart(2, '0')} / 待开始`}
                    </span>
                    <span className="onboard__step-title">{step.title}</span>
                    <span className="onboard__step-sub">{step.sub}</span>
                  </Link>
                ))}
              </div>
            </section>
          ) : null}

          <section className="dash-stats reveal" style={{ animationDelay: '100ms' }}>
            <div className="dash-stat">
              <span className="dash-stat__label">净资产 / NET WORTH</span>
              <strong className="dash-stat__value">{formatMoney(netWorth, currency)}</strong>
              <span className="dash-stat__hint">{accounts.length} 个账户</span>
            </div>
            <div className="dash-stat">
              <span className="dash-stat__label">本月收入 / INCOME</span>
              <strong className="dash-stat__value dash-stat__value--in">
                {formatMoney(income, currency, { sign: true })}
              </strong>
              <span className="dash-stat__hint">当前自然月</span>
            </div>
            <div className="dash-stat">
              <span className="dash-stat__label">本月支出 / EXPENSE</span>
              <strong className="dash-stat__value dash-stat__value--out">
                {formatMoney(expense, currency)}
              </strong>
              <span className="dash-stat__hint">当前自然月</span>
            </div>
            <div className="dash-stat">
              <span className="dash-stat__label">本月净结余 / NET</span>
              <strong
                className={`dash-stat__value${net > 0 ? ' dash-stat__value--in' : net < 0 ? ' dash-stat__value--out' : ''}`}
              >
                {formatMoney(net, currency, { sign: true })}
              </strong>
              <span className="dash-stat__hint">收入 − 支出</span>
            </div>
          </section>

          <section className="dash-quick reveal" style={{ animationDelay: '140ms' }}>
            <Link className="dash-quick__item" to="/transactions?new=1">
              <span className="dash-quick__title">＋ 记一笔</span>
              <span className="dash-quick__sub">NEW TRANSACTION</span>
            </Link>
            <Link className="dash-quick__item" to="/imports">
              <span className="dash-quick__title">导入账单</span>
              <span className="dash-quick__sub">CSV / BANK EXPORT</span>
            </Link>
            <Link className="dash-quick__item" to="/mail">
              <span className="dash-quick__title">邮箱同步</span>
              <span className="dash-quick__sub">MAIL INBOX</span>
            </Link>
            <Link className="dash-quick__item" to="/reports">
              <span className="dash-quick__title">查看报表</span>
              <span className="dash-quick__sub">REPORTS & TRENDS</span>
            </Link>
          </section>

          <div className="dash-grid reveal" style={{ animationDelay: '180ms' }}>
            <div className="dash-col">
              <section className="dash-panel">
                <div className="dash-panel__head">
                  <h2>预算进度</h2>
                  <Link to="/budgets">管理预算 →</Link>
                </div>
                {activeBudgets.length === 0 ? (
                  <p className="dash-empty">还没有启用的预算。给常花钱的类别设一个上限试试。</p>
                ) : (
                  <div className="dash-panel__body">
                    {activeBudgets.map((budget) => {
                      const pct = Math.max(0, Math.min(100, budget.percent));
                      return (
                        <div className="budget-mini" key={budget.id}>
                          <div className="budget-mini__top">
                            <span className="budget-mini__name">{budget.name}</span>
                            <span className="budget-mini__nums">
                              {formatMoney(budget.spent, budget.currency)} /{' '}
                              {formatMoney(budget.amount, budget.currency)}
                              {budget.over_budget ? ' · 超支' : ` · ${budget.percent.toFixed(0)}%`}
                            </span>
                          </div>
                          <div className="budget-mini__bar">
                            <span
                              className={`budget-mini__fill${budget.over_budget ? ' budget-mini__fill--over' : ''}`}
                              style={{ width: `${Math.max(2, pct)}%` }}
                            />
                          </div>
                        </div>
                      );
                    })}
                  </div>
                )}
              </section>

              <section className="dash-panel">
                <div className="dash-panel__head">
                  <h2>最近交易</h2>
                  <Link to="/transactions">全部交易 →</Link>
                </div>
                {recentTransactions.length === 0 ? (
                  <p className="dash-empty">还没有交易记录。点右上角“记一笔”开始。</p>
                ) : (
                  <div className="dash-panel__body">
                    <ul className="dash-list">
                      {recentTransactions.map((tx) => {
                        const flow = flowAccounts(tx);
                        const signed = signedAmount(tx.type, tx.amount.amount);
                        return (
                          <li className="dash-list__item" key={tx.id}>
                            <div className="dash-list__main">
                              <span className="dash-list__title">{tx.description || '（无描述）'}</span>
                              <span className="dash-list__sub">
                                {formatDate(tx.date)} · {accountName(flow.from)} → {accountName(flow.to)}
                                {tx.category_id ? ` · ${categoryMap.get(tx.category_id) ?? '未分类'}` : ''}
                              </span>
                            </div>
                            <span
                              className={`dash-list__amount${signed < 0 ? ' dash-list__amount--out' : signed > 0 ? ' dash-list__amount--in' : ''}`}
                            >
                              {tx.type === 'transfer'
                                ? formatMoney(tx.amount.amount, tx.amount.currency)
                                : `${signed > 0 ? '+' : signed < 0 ? '−' : ''}${formatMoney(Math.abs(signed), tx.amount.currency)}`}
                            </span>
                          </li>
                        );
                      })}
                    </ul>
                  </div>
                )}
              </section>
            </div>

            <div className="dash-col">
              <section className="dash-panel">
                <div className="dash-panel__head">
                  <h2>即将执行的周期交易</h2>
                  <Link to="/recurrences">管理周期 →</Link>
                </div>
                {upcomingRecurrences.length === 0 ? (
                  <p className="dash-empty">没有启用的周期交易。房租、订阅可以交给它自动入账。</p>
                ) : (
                  <div className="dash-panel__body">
                    <ul className="dash-list">
                      {upcomingRecurrences.map((rec) => (
                        <li className="dash-list__item" key={rec.id}>
                          <div className="dash-list__main">
                            <span className="dash-list__title">{rec.name}</span>
                            <span className="dash-list__sub">
                              {formatDate(rec.next_date)} · {accountName(rec.source_id)} →{' '}
                              {accountName(rec.target_id)}
                            </span>
                          </div>
                          <span className="dash-list__amount">
                            {formatMoney(rec.amount, rec.currency)}
                          </span>
                        </li>
                      ))}
                    </ul>
                  </div>
                )}
              </section>

              <section className="dash-panel">
                <div className="dash-panel__head">
                  <h2>
                    未读通知
                    {unread.length > 0 ? <span className="tag-chip"> {unread.length}</span> : null}
                  </h2>
                  <Link to="/notifications">全部通知 →</Link>
                </div>
                {unread.length === 0 ? (
                  <p className="dash-empty">没有未读通知，账本一切安静。</p>
                ) : (
                  <div className="dash-panel__body">
                    {unread.slice(0, 5).map((item) => (
                      <div className="dash-notice" key={item.id}>
                        <span className="dash-notice__title">{item.title}</span>
                        <span className="dash-notice__msg">{item.message}</span>
                        <span className="dash-notice__time">{formatDateTime(item.created_at)}</span>
                      </div>
                    ))}
                  </div>
                )}
              </section>

              <section className="dash-panel">
                <div className="dash-panel__head">
                  <h2>本月交易构成</h2>
                  <Link to="/reports">打开报表 →</Link>
                </div>
                <div className="dash-panel__body">
                  <ul className="dash-list">
                    <li className="dash-list__item">
                      <span className="dash-list__title">交易笔数</span>
                      <span className="dash-list__amount">{summary?.transaction_count ?? 0}</span>
                    </li>
                    <li className="dash-list__item">
                      <span className="dash-list__title">账户数量</span>
                      <span className="dash-list__amount">{summary?.account_count ?? accounts.length}</span>
                    </li>
                    <li className="dash-list__item">
                      <span className="dash-list__title">分录行数</span>
                      <span className="dash-list__amount">{summary?.journal_lines ?? 0}</span>
                    </li>
                    <li className="dash-list__item">
                      <span className="dash-list__title">交易类型</span>
                      <span className="dash-list__amount">{transactionTypeLabels.withdrawal} / {transactionTypeLabels.deposit}</span>
                    </li>
                  </ul>
                </div>
              </section>
            </div>
          </div>
        </>
      )}
    </div>
  );
}
