import { useCallback, useEffect, useMemo, useState, type FormEvent } from 'react';
import { api, ApiError, type BudgetUsage } from '../api';
import { errorMessage, formatDate, formatMoney, formatNumber, toDateInput } from '../format';
import { Button, EmptyState, Field, Input, LoadingRows, Modal, Notice, PageHeader, Select, TextArea } from '../components/ui';
import { usePageStatus } from '../features/usePageStatus';

const CURRENCIES = ['CNY', 'USD', 'EUR', 'GBP', 'JPY', 'HKD', 'SGD', 'AUD'];

interface BudgetForm {
  name: string;
  amount: string;
  currency: string;
  start_date: string;
  end_date: string;
  active: boolean;
  notes: string;
  auto_budget_type: string;
  auto_budget_amount: string;
  auto_budget_period: string;
}

function monthRange(): { start: string; end: string } {
  const now = new Date();
  const start = new Date(now.getFullYear(), now.getMonth(), 1);
  const end = new Date(now.getFullYear(), now.getMonth() + 1, 0);
  return { start: toDateInput(start), end: toDateInput(end) };
}

function emptyForm(): BudgetForm {
  const range = monthRange();
  return {
    name: '',
    amount: '',
    currency: 'CNY',
    start_date: range.start,
    end_date: range.end,
    active: true,
    notes: '',
    auto_budget_type: 'none',
    auto_budget_amount: '',
    auto_budget_period: 'monthly',
  };
}

export function BudgetsPage() {
  const [budgets, setBudgets] = useState<BudgetUsage[]>([]);
  const [loading, setLoading] = useState(true);
  const { error, setError, notice, setNotice } = usePageStatus();

  const [formOpen, setFormOpen] = useState(false);
  const [editing, setEditing] = useState<BudgetUsage | null>(null);
  const [form, setForm] = useState<BudgetForm>(emptyForm);
  const [formError, setFormError] = useState('');
  const [saving, setSaving] = useState(false);

  const [deleting, setDeleting] = useState<BudgetUsage | null>(null);
  const [deleteBusy, setDeleteBusy] = useState(false);
  const [deleteError, setDeleteError] = useState('');

  const load = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      setBudgets(await api.budgets());
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  const stats = useMemo(() => {
    const active = budgets.filter((b) => b.active).length;
    const over = budgets.filter((b) => b.over_budget).length;
    const totals = new Map<string, number>();
    for (const b of budgets) {
      if (!b.active) continue;
      totals.set(b.currency, (totals.get(b.currency) ?? 0) + Number(b.amount));
    }
    return { active, over, totals: Array.from(totals.entries()) };
  }, [budgets]);

  function openCreate() {
    setEditing(null);
    setForm(emptyForm());
    setFormError('');
    setFormOpen(true);
  }

  function openEdit(budget: BudgetUsage) {
    setEditing(budget);
    setForm({
      name: budget.name,
      amount: budget.amount,
      currency: budget.currency,
      start_date: budget.start_date.slice(0, 10),
      end_date: budget.end_date.slice(0, 10),
      active: budget.active,
      notes: budget.notes ?? '',
      auto_budget_type: budget.auto_budget_type || 'none',
      auto_budget_amount: budget.auto_budget_amount ?? '',
      auto_budget_period: budget.auto_budget_period || 'monthly',
    });
    setFormError('');
    setFormOpen(true);
  }

  async function submitForm(event: FormEvent) {
    event.preventDefault();
    setFormError('');
    if (!form.name.trim()) {
      setFormError('请填写预算名称');
      return;
    }
    if (Number.isNaN(Number(form.amount)) || Number(form.amount) <= 0) {
      setFormError('预算金额必须是大于 0 的数字');
      return;
    }
    if (!form.start_date || !form.end_date) {
      setFormError('请选择预算起止日期');
      return;
    }
    if (form.end_date < form.start_date) {
      setFormError('结束日期不能早于开始日期');
      return;
    }
    const payload = {
      name: form.name.trim(),
      amount: form.amount.trim(),
      currency: form.currency.trim().toUpperCase(),
      start_date: `${form.start_date}T00:00:00Z`,
      end_date: `${form.end_date}T23:59:59Z`,
      active: form.active,
      notes: form.notes.trim(),
      auto_budget_type: form.auto_budget_type,
      auto_budget_amount: form.auto_budget_type === 'reset' ? form.auto_budget_amount.trim() : '',
      auto_budget_period: form.auto_budget_type === 'reset' ? form.auto_budget_period : '',
    };
    setSaving(true);
    try {
      if (editing) {
        await api.updateBudget(editing.id, payload);
        setNotice(`预算「${payload.name}」已更新`);
      } else {
        await api.createBudget(payload);
        setNotice(`预算「${payload.name}」已创建`);
      }
      setFormOpen(false);
      await load();
    } catch (err) {
      setFormError(err instanceof ApiError ? err.message : errorMessage(err));
    } finally {
      setSaving(false);
    }
  }

  async function confirmDelete() {
    if (!deleting) return;
    setDeleteBusy(true);
    setDeleteError('');
    try {
      await api.deleteBudget(deleting.id);
      setBudgets((prev) => prev.filter((b) => b.id !== deleting.id));
      setNotice(`预算「${deleting.name}」已删除`);
      setDeleting(null);
    } catch (err) {
      setDeleteError(errorMessage(err));
    } finally {
      setDeleteBusy(false);
    }
  }

  return (
    <div className="page">
      <PageHeader
        index="04"
        eyebrow="BUDGETS / 预算"
        title="预算"
        description="为每个周期设定支出上限，实时查看已用额度、剩余金额与超支预警。"
        actions={
          <Button onClick={openCreate}>
            <span className="btn__plus">+</span> 新建预算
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
          <p className="eyebrow">TOTAL BUDGET / 预算总额</p>
          {stats.totals.length === 0 ? (
            <p className="big-number">—</p>
          ) : (
            stats.totals.map(([currency, value]) => (
              <p className="big-number" key={currency}>
                {formatMoney(value, currency)}
              </p>
            ))
          )}
          <p className="ledger-band__hint">仅统计已启用的预算周期</p>
        </div>
        <div className="ledger-band__stats">
          <div className="stat-tile">
            <span className="stat-tile__label">预算数量</span>
            <span className="stat-tile__value mono">{String(budgets.length).padStart(2, '0')}</span>
          </div>
          <div className="stat-tile">
            <span className="stat-tile__label">启用中</span>
            <span className="stat-tile__value mono">{String(stats.active).padStart(2, '0')}</span>
          </div>
          <div className="stat-tile">
            <span className="stat-tile__label">已超支</span>
            <span className="stat-tile__value mono">{String(stats.over).padStart(2, '0')}</span>
          </div>
        </div>
      </section>

      <section className="sheet reveal" style={{ animationDelay: '140ms' }}>
        {loading ? (
          <LoadingRows rows={5} />
        ) : budgets.length === 0 ? (
          <EmptyState
            title="还没有预算"
            description="从餐饮、交通或购物开始，为每月的支出设置一个上限。"
            action={
              <Button onClick={openCreate}>
                <span className="btn__plus">+</span> 新建预算
              </Button>
            }
          />
        ) : (
          <div className="table-wrap">
            <table className="ledger-table">
              <thead>
                <tr>
                  <th>预算</th>
                  <th>周期</th>
                  <th>使用情况</th>
                  <th className="num">已用</th>
                  <th className="num">剩余</th>
                  <th className="num">使用率</th>
                  <th>状态</th>
                  <th className="actions-col">操作</th>
                </tr>
              </thead>
              <tbody>
                {budgets.map((budget, idx) => {
                  const width = Math.min(100, Math.max(0, budget.percent));
                  return (
                    <tr key={budget.id} className="row-in" style={{ animationDelay: `${idx * 28}ms` }}>
                      <td>
                        <div className="cell-title">
                          <div>
                            <span className="cell-strong">{budget.name}</span>
                            <span className="cell-sub">
                              {formatMoney(budget.amount, budget.currency)}
                              {budget.notes ? ` · ${budget.notes}` : ''}
                            </span>
                          </div>
                        </div>
                      </td>
                      <td>
                        <span className="cell-sub">
                          {formatDate(budget.start_date)} — {formatDate(budget.end_date)}
                        </span>
                      </td>
                      <td>
                        <div className="progress" aria-hidden="true">
                          <span
                            className={`progress__bar${budget.over_budget ? ' progress__bar--over' : ''}`}
                            style={{ width: `${width}%` }}
                          />
                        </div>
                        <span className="cell-sub">{budget.transaction_count} 笔支出</span>
                      </td>
                      <td className="num mono">{formatNumber(budget.spent)}</td>
                      <td className={`num mono${Number(budget.remaining) < 0 ? ' balance--neg' : ''}`}>
                        {formatNumber(budget.remaining)}
                      </td>
                      <td className="num mono">{budget.percent.toFixed(1)}%</td>
                      <td>
                        <span className={`badge${budget.over_budget ? ' badge--expense' : budget.active ? ' badge--asset' : ''}`}>
                          {budget.over_budget ? '已超支' : budget.active ? '进行中' : '已停用'}
                        </span>
                      </td>
                      <td className="actions-col">
                        <div className="row-actions">
                          <button className="text-btn" onClick={() => openEdit(budget)}>
                            编辑
                          </button>
                          <button
                            className="text-btn text-btn--danger"
                            onClick={() => {
                              setDeleting(budget);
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
        eyebrow={editing ? 'EDIT BUDGET' : 'NEW BUDGET'}
        title={editing ? `编辑预算 · ${editing.name}` : '新建预算'}
        footer={
          <>
            <Button variant="quiet" type="button" onClick={() => setFormOpen(false)}>
              取消
            </Button>
            <Button type="submit" form="budget-form" loading={saving}>
              {editing ? '保存修改' : '创建预算'}
            </Button>
          </>
        }
      >
        <form id="budget-form" className="form-grid" onSubmit={submitForm}>
          {formError ? <Notice tone="error">{formError}</Notice> : null}
          <Field label="预算名称" className="span-2">
            <Input
              value={form.name}
              onChange={(e) => setForm({ ...form, name: e.target.value })}
              placeholder="例如：餐饮预算"
              autoFocus
            />
          </Field>
          <Field label="预算金额">
            <Input
              inputMode="decimal"
              value={form.amount}
              onChange={(e) => setForm({ ...form, amount: e.target.value })}
              placeholder="2000.00"
            />
          </Field>
          <Field label="币种">
            <Select value={form.currency} onChange={(e) => setForm({ ...form, currency: e.target.value })}>
              {CURRENCIES.map((c) => (
                <option key={c} value={c}>
                  {c}
                </option>
              ))}
            </Select>
          </Field>
          <Field label="开始日期">
            <Input
              type="date"
              value={form.start_date}
              onChange={(e) => setForm({ ...form, start_date: e.target.value })}
            />
          </Field>
          <Field label="结束日期">
            <Input
              type="date"
              value={form.end_date}
              onChange={(e) => setForm({ ...form, end_date: e.target.value })}
            />
          </Field>
          <Field label="自动预算">
            <Select
              value={form.auto_budget_type}
              onChange={(e) => setForm({ ...form, auto_budget_type: e.target.value })}
            >
              <option value="none">不自动重置</option>
              <option value="reset">周期结束后自动重置</option>
            </Select>
          </Field>
          {form.auto_budget_type === 'reset' ? (
            <>
              <Field label="每周期金额" hint="留空则沿用当前预算金额">
                <Input
                  inputMode="decimal"
                  value={form.auto_budget_amount}
                  onChange={(e) => setForm({ ...form, auto_budget_amount: e.target.value })}
                  placeholder={form.amount || '2000.00'}
                />
              </Field>
              <Field label="自动周期">
                <Select
                  value={form.auto_budget_period}
                  onChange={(e) => setForm({ ...form, auto_budget_period: e.target.value })}
                >
                  <option value="daily">每天</option>
                  <option value="weekly">每周</option>
                  <option value="monthly">每月</option>
                  <option value="quarterly">每季度</option>
                  <option value="yearly">每年</option>
                </Select>
              </Field>
            </>
          ) : null}
          <Field label="备注" className="span-2">
            <TextArea
              rows={3}
              value={form.notes}
              onChange={(e) => setForm({ ...form, notes: e.target.value })}
              placeholder="可选说明"
            />
          </Field>
          <label className="check span-2">
            <input
              type="checkbox"
              checked={form.active}
              onChange={(e) => setForm({ ...form, active: e.target.checked })}
            />
            <span>启用此预算</span>
          </label>
        </form>
      </Modal>

      <Modal
        open={Boolean(deleting)}
        onClose={() => setDeleting(null)}
        eyebrow="DELETE BUDGET"
        title="删除预算"
        size="sm"
        footer={
          <>
            <Button variant="quiet" type="button" onClick={() => setDeleting(null)}>
              取消
            </Button>
            <Button variant="danger" type="button" loading={deleteBusy} onClick={() => void confirmDelete()}>
              确认删除
            </Button>
          </>
        }
      >
        {deleteError ? <Notice tone="error">{deleteError}</Notice> : null}
        <p className="confirm-text">确定删除预算「{deleting?.name}」吗？关联交易不会被删除。</p>
      </Modal>
    </div>
  );
}
