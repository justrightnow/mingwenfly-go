import { useCallback, useEffect, useMemo, useState, type FormEvent } from 'react';
import { useSearchParams } from 'react-router-dom';
import { api, ApiError, type Account, type AccountType } from '../api';
import {
  accountTypeLabels,
  accountTypeOrder,
  errorMessage,
  formatDate,
  formatMoney,
  formatNumber,
} from '../format';
import { usePageStatus } from '../features/usePageStatus';
import {
  Button,
  EmptyState,
  Field,
  Input,
  LoadingRows,
  Modal,
  Notice,
  PageHeader,
  Select,
} from '../components/ui';

const CURRENCIES = ['CNY', 'USD', 'EUR', 'GBP', 'JPY', 'HKD', 'SGD', 'AUD'];

interface AccountForm {
  name: string;
  type: AccountType;
  currency: string;
  initial_balance: string;
  include_net_worth: boolean;
  active: boolean;
}

const emptyForm: AccountForm = {
  name: '',
  type: 'asset',
  currency: 'CNY',
  initial_balance: '0.00',
  include_net_worth: true,
  active: true,
};

export function AccountsPage() {
  const [searchParams] = useSearchParams();
  const [accounts, setAccounts] = useState<Account[]>([]);
  const [loading, setLoading] = useState(true);
  const { error, setError, notice, setNotice } = usePageStatus();
  const [filter, setFilter] = useState<AccountType | 'all'>('all');

  const [formOpen, setFormOpen] = useState(() => searchParams.get('new') === '1');
  const [editing, setEditing] = useState<Account | null>(null);
  const [form, setForm] = useState<AccountForm>(emptyForm);
  const [formError, setFormError] = useState('');
  const [saving, setSaving] = useState(false);

  const [adjusting, setAdjusting] = useState<Account | null>(null);
  const [adjustAmount, setAdjustAmount] = useState('');
  const [adjustError, setAdjustError] = useState('');
  const [adjustingBusy, setAdjustingBusy] = useState(false);

  const [deleting, setDeleting] = useState<Account | null>(null);
  const [deleteError, setDeleteError] = useState('');
  const [deletingBusy, setDeletingBusy] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      setAccounts(await api.accounts());
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  const counts = useMemo(() => {
    const map: Record<string, number> = { all: accounts.length };
    for (const account of accounts) {
      map[account.type] = (map[account.type] ?? 0) + 1;
    }
    return map;
  }, [accounts]);

  const netWorthByCurrency = useMemo(() => {
    const totals = new Map<string, number>();
    for (const account of accounts) {
      if (!account.include_net_worth) continue;
      totals.set(account.currency, (totals.get(account.currency) ?? 0) + Number(account.balance));
    }
    return Array.from(totals.entries()).sort((a, b) => b[1] - a[1]);
  }, [accounts]);

  const activeCount = accounts.filter((a) => a.active).length;
  const filtered = filter === 'all' ? accounts : accounts.filter((a) => a.type === filter);

  function openCreate() {
    setEditing(null);
    setForm(emptyForm);
    setFormError('');
    setFormOpen(true);
  }

  function openEdit(account: Account) {
    setEditing(account);
    setForm({
      name: account.name,
      type: account.type,
      currency: account.currency,
      initial_balance: account.initial_balance,
      include_net_worth: account.include_net_worth,
      active: account.active,
    });
    setFormError('');
    setFormOpen(true);
  }

  async function submitForm(event: FormEvent) {
    event.preventDefault();
    setFormError('');
    if (!form.name.trim()) {
      setFormError('请填写账户名称');
      return;
    }
    if (!form.currency.trim()) {
      setFormError('请选择币种');
      return;
    }
    if (Number.isNaN(Number(form.initial_balance))) {
      setFormError('初始余额必须是数字');
      return;
    }
    setSaving(true);
    try {
      if (editing) {
        const updated = await api.updateAccount(editing.id, {
          ...form,
          name: form.name.trim(),
          currency: form.currency.trim().toUpperCase(),
        });
        setAccounts((prev) => prev.map((a) => (a.id === editing.id ? { ...a, ...updated } : a)));
        setNotice(`账户「${updated.name}」已更新`);
      } else {
        const created = await api.createAccount({
          ...form,
          name: form.name.trim(),
          currency: form.currency.trim().toUpperCase(),
        });
        setAccounts((prev) => [...prev, created].sort((a, b) => a.name.localeCompare(b.name)));
        setNotice(`账户「${created.name}」已创建`);
      }
      setFormOpen(false);
    } catch (err) {
      setFormError(err instanceof ApiError ? err.message : errorMessage(err));
    } finally {
      setSaving(false);
    }
  }

  async function submitAdjust(event: FormEvent) {
    event.preventDefault();
    if (!adjusting) return;
    setAdjustError('');
    if (!adjustAmount.trim() || Number.isNaN(Number(adjustAmount))) {
      setAdjustError('请输入有效的调整金额');
      return;
    }
    setAdjustingBusy(true);
    try {
      const updated = await api.adjustBalance(adjusting.id, adjustAmount.trim());
      setAccounts((prev) => prev.map((a) => (a.id === updated.id ? updated : a)));
      setNotice(`「${updated.name}」余额已调整为 ${formatMoney(updated.balance, updated.currency)}`);
      setAdjusting(null);
      setAdjustAmount('');
    } catch (err) {
      setAdjustError(errorMessage(err));
    } finally {
      setAdjustingBusy(false);
    }
  }

  async function confirmDelete() {
    if (!deleting) return;
    setDeleteError('');
    setDeletingBusy(true);
    try {
      await api.deleteAccount(deleting.id);
      setAccounts((prev) => prev.filter((a) => a.id !== deleting.id));
      setNotice(`账户「${deleting.name}」已删除`);
      setDeleting(null);
    } catch (err) {
      setDeleteError(errorMessage(err));
    } finally {
      setDeletingBusy(false);
    }
  }

  return (
    <div className="page">
      <PageHeader
        index="01"
        eyebrow="ACCOUNTS / 账户"
        title="账户"
        description="管理资产、现金、负债与收支分类账户。每一笔余额变动都在这里留下痕迹。"
        actions={
          <Button onClick={openCreate}>
            <span className="btn__plus">+</span> 新建账户
          </Button>
        }
      />

      {notice ? (
        <Notice tone="success">
          {notice}
          <button className="notice__dismiss" onClick={() => setNotice('')} aria-label="关闭提示">
            ×
          </button>
        </Notice>
      ) : null}
      {error ? <Notice tone="error">{error}</Notice> : null}

      <section className="ledger-band reveal" style={{ animationDelay: '60ms' }}>
        <div className="ledger-band__net">
          <p className="eyebrow">NET WORTH / 净资产</p>
          {netWorthByCurrency.length === 0 ? (
            <p className="big-number">—</p>
          ) : (
            netWorthByCurrency.map(([currency, value]) => (
              <p className="big-number" key={currency}>
                {formatMoney(value, currency)}
              </p>
            ))
          )}
          <p className="ledger-band__hint">仅统计计入净资产的账户</p>
        </div>
        <div className="ledger-band__stats">
          <div className="stat-tile">
            <span className="stat-tile__label">账户总数</span>
            <span className="stat-tile__value mono">{String(accounts.length).padStart(2, '0')}</span>
          </div>
          <div className="stat-tile">
            <span className="stat-tile__label">在用账户</span>
            <span className="stat-tile__value mono">{String(activeCount).padStart(2, '0')}</span>
          </div>
          <div className="stat-tile">
            <span className="stat-tile__label">币种</span>
            <span className="stat-tile__value mono">
              {String(new Set(accounts.map((a) => a.currency)).size).padStart(2, '0')}
            </span>
          </div>
        </div>
      </section>

      <div className="filter-row reveal" style={{ animationDelay: '120ms' }}>
        <button className={`chip${filter === 'all' ? ' chip--active' : ''}`} onClick={() => setFilter('all')}>
          全部 <span className="chip__count">{counts.all ?? 0}</span>
        </button>
        {accountTypeOrder.map((type) => (
          <button
            key={type}
            className={`chip${filter === type ? ' chip--active' : ''}`}
            onClick={() => setFilter(type)}
          >
            {accountTypeLabels[type]} <span className="chip__count">{counts[type] ?? 0}</span>
          </button>
        ))}
      </div>

      <section className="sheet reveal" style={{ animationDelay: '180ms' }}>
        {loading ? (
          <LoadingRows rows={5} />
        ) : filtered.length === 0 ? (
          <EmptyState
            title={accounts.length === 0 ? '还没有账户' : '这个分类下暂无账户'}
            description={
              accounts.length === 0
                ? '从钱包、银行卡或现金账户开始，建立你的第一本账簿。'
                : '换一个类型筛选，或者新建一个账户。'
            }
            action={
              accounts.length === 0 ? (
                <Button onClick={openCreate}>
                  <span className="btn__plus">+</span> 新建账户
                </Button>
              ) : undefined
            }
          />
        ) : (
          <div className="table-wrap">
            <table className="ledger-table">
              <thead>
                <tr>
                  <th>账户</th>
                  <th>类型</th>
                  <th>币种</th>
                  <th className="num">初始余额</th>
                  <th className="num">当前余额</th>
                  <th>净资产</th>
                  <th className="actions-col">操作</th>
                </tr>
              </thead>
              <tbody>
                {filtered.map((account, idx) => {
                  const negative = Number(account.balance) < 0;
                  return (
                    <tr key={account.id} style={{ animationDelay: `${idx * 28}ms` }} className="row-in">
                      <td>
                        <div className="cell-title">
                          <span className="account-glyph" data-type={account.type} aria-hidden="true" />
                          <div>
                            <span className="cell-strong">{account.name}</span>
                            <span className="cell-sub">
                              {formatDate(account.created_at)} 建立{account.active ? '' : ' · 已停用'}
                            </span>
                          </div>
                        </div>
                      </td>
                      <td>
                        <span className={`badge badge--${account.type}`}>{accountTypeLabels[account.type]}</span>
                      </td>
                      <td className="mono">{account.currency}</td>
                      <td className="num mono">{formatNumber(account.initial_balance)}</td>
                      <td className={`num mono balance ${negative ? 'balance--neg' : ''}`}>
                        {formatNumber(account.balance)}
                      </td>
                      <td>
                        <span className={`dot-flag${account.include_net_worth ? ' dot-flag--on' : ''}`}>
                          {account.include_net_worth ? '计入' : '不计入'}
                        </span>
                      </td>
                      <td className="actions-col">
                        <div className="row-actions">
                          <button
                            className="text-btn"
                            onClick={() => {
                              setAdjusting(account);
                              setAdjustAmount('');
                              setAdjustError('');
                            }}
                          >
                            调整
                          </button>
                          <button className="text-btn" onClick={() => openEdit(account)}>
                            编辑
                          </button>
                          <button
                            className="text-btn text-btn--danger"
                            onClick={() => {
                              setDeleting(account);
                              setDeleteError('');
                            }}
                          >
                            删除
                          </button>
                        </div>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        )}
      </section>

      <Modal
        open={formOpen}
        onClose={() => setFormOpen(false)}
        eyebrow={editing ? 'EDIT ACCOUNT' : 'NEW ACCOUNT'}
        title={editing ? `编辑账户 · ${editing.name}` : '新建账户'}
        footer={
          <>
            <Button variant="quiet" type="button" onClick={() => setFormOpen(false)}>
              取消
            </Button>
            <Button type="submit" form="account-form" loading={saving}>
              {editing ? '保存修改' : '创建账户'}
            </Button>
          </>
        }
      >
        <form id="account-form" className="form-grid" onSubmit={submitForm}>
          {formError ? <Notice tone="error">{formError}</Notice> : null}
          <Field label="账户名称" className="span-2">
            <Input
              value={form.name}
              onChange={(e) => setForm({ ...form, name: e.target.value })}
              placeholder="例如：招商银行储蓄卡"
              autoFocus
            />
          </Field>
          <Field label="账户类型">
            <Select
              value={form.type}
              onChange={(e) => {
                const type = e.target.value as AccountType;
                setForm({
                  ...form,
                  type,
                  include_net_worth: type === 'expense' || type === 'revenue' ? false : form.include_net_worth,
                });
              }}
            >
              {accountTypeOrder.map((type) => (
                <option key={type} value={type}>
                  {accountTypeLabels[type]} · {type}
                </option>
              ))}
            </Select>
          </Field>
          <Field label="币种">
            <Input
              list="currency-options"
              value={form.currency}
              onChange={(e) => setForm({ ...form, currency: e.target.value.toUpperCase() })}
              placeholder="CNY"
            />
            <datalist id="currency-options">
              {CURRENCIES.map((c) => (
                <option key={c} value={c} />
              ))}
            </datalist>
          </Field>
          <Field label="初始余额" hint="创建后如需变动请使用「调整」">
            <Input
              inputMode="decimal"
              value={form.initial_balance}
              onChange={(e) => setForm({ ...form, initial_balance: e.target.value })}
              placeholder="0.00"
            />
          </Field>
          <div className="field">
            <span className="field__label">选项</span>
            <div className="check-group">
              <label className="check">
                <input
                  type="checkbox"
                  checked={form.include_net_worth}
                  onChange={(e) => setForm({ ...form, include_net_worth: e.target.checked })}
                />
                <span>计入净资产</span>
              </label>
              {editing ? (
                <label className="check">
                  <input
                    type="checkbox"
                    checked={form.active}
                    onChange={(e) => setForm({ ...form, active: e.target.checked })}
                  />
                  <span>账户在用</span>
                </label>
              ) : null}
            </div>
          </div>
        </form>
      </Modal>

      <Modal
        open={Boolean(adjusting)}
        onClose={() => setAdjusting(null)}
        eyebrow="BALANCE ADJUSTMENT"
        title={adjusting ? `调整余额 · ${adjusting.name}` : '调整余额'}
        size="sm"
        footer={
          <>
            <Button variant="quiet" onClick={() => setAdjusting(null)}>
              取消
            </Button>
            <Button type="submit" form="adjust-form" loading={adjustingBusy}>
              确认调整
            </Button>
          </>
        }
      >
        {adjusting ? (
          <form id="adjust-form" className="form-grid form-grid--single" onSubmit={submitAdjust}>
            {adjustError ? <Notice tone="error">{adjustError}</Notice> : null}
            <div className="balance-preview">
              <span>当前余额</span>
              <strong className="mono">{formatMoney(adjusting.balance, adjusting.currency)}</strong>
            </div>
            <Field label="调整金额" hint="正数增加余额，负数减少余额（直接调整，不生成交易记录）">
              <Input
                inputMode="decimal"
                value={adjustAmount}
                onChange={(e) => setAdjustAmount(e.target.value)}
                placeholder="例如 100 或 -50.5"
                autoFocus
              />
            </Field>
          </form>
        ) : null}
      </Modal>

      <Modal
        open={Boolean(deleting)}
        onClose={() => setDeleting(null)}
        eyebrow="DELETE ACCOUNT"
        title={deleting ? `删除账户 · ${deleting.name}` : '删除账户'}
        size="sm"
        footer={
          <>
            <Button variant="quiet" onClick={() => setDeleting(null)}>
              取消
            </Button>
            <Button variant="danger" onClick={confirmDelete} loading={deletingBusy}>
              确认删除
            </Button>
          </>
        }
      >
        {deleteError ? <Notice tone="error">{deleteError}</Notice> : null}
        <p className="confirm-text">
          删除后该账户将从账户列表中移除，且无法恢复。历史交易记录仍会保留在账簿中，但可能无法正确显示账户名称。
        </p>
      </Modal>
    </div>
  );
}
