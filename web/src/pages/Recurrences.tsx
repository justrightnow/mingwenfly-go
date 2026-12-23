import { useCallback, useEffect, useMemo, useState, type FormEvent } from 'react';
import { api, ApiError, type Account, type Category, type Recurrence, type TransactionType } from '../api';
import { errorMessage, flowAccounts, formatDate, formatMoney, toDateInput, transactionTypeLabels } from '../format';
import { Button, EmptyState, Field, Input, LoadingRows, Modal, Notice, PageHeader, Select, TextArea } from '../components/ui';
import { usePageStatus } from '../features/usePageStatus';

const txTypes: TransactionType[] = ['withdrawal', 'deposit', 'transfer', 'opening_balance', 'reconciliation'];

const repeatLabels: Record<string, string> = {
  daily: '每天',
  weekly: '每周',
  monthly: '每月',
  yearly: '每年',
  n_days: '按天数间隔',
};

interface RecurrenceForm {
  name: string;
  type: TransactionType;
  source_id: string;
  target_id: string;
  amount: string;
  currency: string;
  description: string;
  category_id: string;
  start_date: string;
  repeat_type: string;
  repeat_every: number;
  repeat_until: string;
  remaining_repetitions: number;
  active: boolean;
}

function emptyForm(): RecurrenceForm {
  return {
    name: '',
    type: 'withdrawal',
    source_id: '',
    target_id: '',
    amount: '',
    currency: 'CNY',
    description: '',
    category_id: '',
    start_date: toDateInput(new Date()),
    repeat_type: 'monthly',
    repeat_every: 1,
    repeat_until: '',
    remaining_repetitions: 0,
    active: true,
  };
}

export function RecurrencesPage() {
  const [recurrences, setRecurrences] = useState<Recurrence[]>([]);
  const [accounts, setAccounts] = useState<Account[]>([]);
  const [categories, setCategories] = useState<Category[]>([]);
  const [loading, setLoading] = useState(true);
  const { error, setError, notice, setNotice } = usePageStatus();

  const [formOpen, setFormOpen] = useState(false);
  const [editing, setEditing] = useState<Recurrence | null>(null);
  const [form, setForm] = useState<RecurrenceForm>(emptyForm);
  const [formError, setFormError] = useState('');
  const [saving, setSaving] = useState(false);

  const [deleting, setDeleting] = useState<Recurrence | null>(null);
  const [deleteBusy, setDeleteBusy] = useState(false);
  const [deleteError, setDeleteError] = useState('');
  const [runningId, setRunningId] = useState('');
  const [dueBusy, setDueBusy] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const [recs, acc, cats] = await Promise.all([api.recurrences(), api.accounts(), api.categories()]);
      setRecurrences(recs);
      setAccounts(acc);
      setCategories(cats);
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
  const currencies = useMemo(() => Array.from(new Set(accounts.map((a) => a.currency))).sort(), [accounts]);

  function openCreate() {
    setEditing(null);
    const base = emptyForm();
    base.currency = accounts[0]?.currency ?? 'CNY';
    setForm(base);
    setFormError('');
    setFormOpen(true);
  }

  function openEdit(rec: Recurrence) {
    setEditing(rec);
    setForm({
      name: rec.name,
      type: rec.type,
      source_id: rec.source_id,
      target_id: rec.target_id,
      amount: rec.amount,
      currency: rec.currency,
      description: rec.description,
      category_id: rec.category_id ?? '',
      start_date: rec.start_date.slice(0, 10),
      repeat_type: rec.repeat_type || 'n_days',
      repeat_every: rec.repeat_every || 1,
      repeat_until: rec.repeat_until ? rec.repeat_until.slice(0, 10) : '',
      remaining_repetitions: rec.remaining_repetitions || 0,
      active: rec.active,
    });
    setFormError('');
    setFormOpen(true);
  }

  async function submitForm(event: FormEvent) {
    event.preventDefault();
    setFormError('');
    if (!form.name.trim()) {
      setFormError('请填写周期交易名称');
      return;
    }
    if (!form.source_id || !form.target_id) {
      setFormError('请选择来源账户与目标账户');
      return;
    }
    if (form.source_id === form.target_id) {
      setFormError('来源账户与目标账户不能相同');
      return;
    }
    if (Number.isNaN(Number(form.amount)) || Number(form.amount) <= 0) {
      setFormError('金额必须是大于 0 的数字');
      return;
    }
    if (!form.start_date) {
      setFormError('请选择开始日期');
      return;
    }
    const payload = {
      name: form.name.trim(),
      type: form.type,
      source_id: form.source_id,
      target_id: form.target_id,
      amount: form.amount.trim(),
      currency: form.currency.trim().toUpperCase(),
      description: form.description.trim(),
      category_id: form.category_id,
      start_date: `${form.start_date}T00:00:00Z`,
      repeat_type: form.repeat_type,
      repeat_every: Math.max(1, Number(form.repeat_every) || 1),
      repeat_until: form.repeat_until ? `${form.repeat_until}T23:59:59Z` : '',
      remaining_repetitions: Math.max(0, Number(form.remaining_repetitions) || 0),
      active: form.active,
    };
    setSaving(true);
    try {
      if (editing) {
        await api.updateRecurrence(editing.id, payload);
        setNotice(`周期交易「${payload.name}」已更新`);
      } else {
        await api.createRecurrence(payload);
        setNotice(`周期交易「${payload.name}」已创建`);
      }
      setFormOpen(false);
      await load();
    } catch (err) {
      setFormError(err instanceof ApiError ? err.message : errorMessage(err));
    } finally {
      setSaving(false);
    }
  }

  async function runOne(rec: Recurrence) {
    setRunningId(rec.id);
    setError('');
    try {
      const result = await api.runRecurrence(rec.id);
      setNotice(`已执行「${rec.name}」，下次日期 ${formatDate(result.next_date)}`);
      await load();
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setRunningId('');
    }
  }

  async function runDue() {
    setDueBusy(true);
    setError('');
    try {
      const result = await api.runDueRecurrences();
      setNotice(`已执行 ${result.executed} 笔到期周期交易`);
      await load();
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setDueBusy(false);
    }
  }

  async function confirmDelete() {
    if (!deleting) return;
    setDeleteBusy(true);
    setDeleteError('');
    try {
      await api.deleteRecurrence(deleting.id);
      setRecurrences((prev) => prev.filter((r) => r.id !== deleting.id));
      setNotice(`周期交易「${deleting.name}」已删除`);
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
        index="06"
        eyebrow="RECURRENCES / 周期交易"
        title="周期交易"
        description="管理房租、订阅与工资等固定收支，按日、周、月、年自动生成交易；后台会定期执行到期记录并发出通知。"
        actions={
          <>
            <Button variant="secondary" loading={dueBusy} onClick={() => void runDue()}>
              执行到期
            </Button>
            <Button onClick={openCreate}>
              <span className="btn__plus">+</span> 新建周期
            </Button>
          </>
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

      <section className="sheet reveal" style={{ animationDelay: '100ms' }}>
        {loading ? (
          <LoadingRows rows={5} />
        ) : recurrences.length === 0 ? (
          <EmptyState
            title="还没有周期交易"
            description="创建一条每月房租或订阅支出，系统会在到期时自动记账并提醒你。"
            action={
              <Button onClick={openCreate}>
                <span className="btn__plus">+</span> 新建周期
              </Button>
            }
          />
        ) : (
          <div className="table-wrap">
            <table className="ledger-table">
              <thead>
                <tr>
                  <th>名称</th>
                  <th>类型</th>
                  <th>账户流</th>
                  <th className="num">金额</th>
                  <th>下次日期</th>
                  <th>重复规则</th>
                  <th>状态</th>
                  <th className="actions-col">操作</th>
                </tr>
              </thead>
              <tbody>
                {recurrences.map((rec, idx) => {
                  const flow = flowAccounts(rec);
                  return (
                    <tr key={rec.id} className="row-in" style={{ animationDelay: `${idx * 28}ms` }}>
                      <td>
                        <span className="cell-strong">{rec.name}</span>
                        <span className="cell-sub">
                          {rec.description || '—'}
                          {rec.category_id ? ` · ${categoryMap.get(rec.category_id) ?? '分类'}` : ''}
                        </span>
                      </td>
                      <td>
                        <span className={`badge badge--tx-${rec.type}`}>{transactionTypeLabels[rec.type]}</span>
                      </td>
                      <td>
                        <span className="cell-sub">
                          {accountName(flow.from)} → {accountName(flow.to)}
                        </span>
                      </td>
                      <td className="num mono">{formatMoney(rec.amount, rec.currency)}</td>
                      <td className="mono">{formatDate(rec.next_date)}</td>
                      <td>
                        <span className="cell-sub">
                          {repeatLabels[rec.repeat_type] ?? rec.repeat_type}
                          {rec.repeat_every > 1 ? ` × ${rec.repeat_every}` : ''}
                          {rec.repeat_until ? ` · 至 ${formatDate(rec.repeat_until)}` : ''}
                          {rec.remaining_repetitions > 0 ? ` · 剩余 ${rec.remaining_repetitions} 次` : ''}
                        </span>
                      </td>
                      <td>
                        <span className={`badge${rec.active ? ' badge--asset' : ''}`}>
                          {rec.active ? '启用中' : '已结束'}
                        </span>
                      </td>
                      <td className="actions-col">
                        <div className="row-actions">
                          <button
                            className="text-btn"
                            disabled={!rec.active || runningId === rec.id}
                            onClick={() => void runOne(rec)}
                          >
                            {runningId === rec.id ? '执行中…' : '执行'}
                          </button>
                          <button className="text-btn" onClick={() => openEdit(rec)}>
                            编辑
                          </button>
                          <button
                            className="text-btn text-btn--danger"
                            onClick={() => {
                              setDeleting(rec);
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
        eyebrow={editing ? 'EDIT RECURRENCE' : 'NEW RECURRENCE'}
        title={editing ? `编辑周期交易 · ${editing.name}` : '新建周期交易'}
        size="lg"
        footer={
          <>
            <Button variant="quiet" type="button" onClick={() => setFormOpen(false)}>
              取消
            </Button>
            <Button type="submit" form="recurrence-form" loading={saving}>
              {editing ? '保存修改' : '创建周期交易'}
            </Button>
          </>
        }
      >
        <form id="recurrence-form" className="form-grid" onSubmit={submitForm}>
          {formError ? <Notice tone="error">{formError}</Notice> : null}
          <Field label="名称" className="span-2">
            <Input
              value={form.name}
              onChange={(e) => setForm({ ...form, name: e.target.value })}
              placeholder="例如：每月房租"
              autoFocus
            />
          </Field>
          <Field label="交易类型">
            <Select
              value={form.type}
              onChange={(e) => setForm({ ...form, type: e.target.value as TransactionType })}
            >
              {txTypes.map((t) => (
                <option key={t} value={t}>
                  {transactionTypeLabels[t]} · {t}
                </option>
              ))}
            </Select>
          </Field>
          <Field label="金额">
            <Input
              inputMode="decimal"
              value={form.amount}
              onChange={(e) => setForm({ ...form, amount: e.target.value })}
              placeholder="3000.00"
            />
          </Field>
          <Field label="来源账户">
            <Select value={form.source_id} onChange={(e) => setForm({ ...form, source_id: e.target.value })}>
              <option value="">请选择</option>
              {accounts.map((a) => (
                <option key={a.id} value={a.id}>
                  {a.name} · {a.currency}
                </option>
              ))}
            </Select>
          </Field>
          <Field label="目标账户">
            <Select value={form.target_id} onChange={(e) => setForm({ ...form, target_id: e.target.value })}>
              <option value="">请选择</option>
              {accounts.map((a) => (
                <option key={a.id} value={a.id}>
                  {a.name} · {a.currency}
                </option>
              ))}
            </Select>
          </Field>
          <Field label="币种">
            <Select value={form.currency} onChange={(e) => setForm({ ...form, currency: e.target.value })}>
              {(currencies.length > 0 ? currencies : ['CNY']).map((c) => (
                <option key={c} value={c}>
                  {c}
                </option>
              ))}
            </Select>
          </Field>
          <Field label="分类">
            <Select value={form.category_id} onChange={(e) => setForm({ ...form, category_id: e.target.value })}>
              <option value="">未分类</option>
              {categories.map((c) => (
                <option key={c.id} value={c.id}>
                  {c.name}
                </option>
              ))}
            </Select>
          </Field>
          <Field label="描述" className="span-2">
            <TextArea
              rows={2}
              value={form.description}
              onChange={(e) => setForm({ ...form, description: e.target.value })}
              placeholder="将写入生成的交易描述"
            />
          </Field>
          <Field label="开始日期">
            <Input
              type="date"
              value={form.start_date}
              onChange={(e) => setForm({ ...form, start_date: e.target.value })}
            />
          </Field>
          <Field label="重复方式">
            <Select
              value={form.repeat_type}
              onChange={(e) => setForm({ ...form, repeat_type: e.target.value })}
            >
              {Object.entries(repeatLabels).map(([value, label]) => (
                <option key={value} value={value}>
                  {label}
                </option>
              ))}
            </Select>
          </Field>
          <Field label="重复间隔">
            <Input
              type="number"
              min={1}
              value={form.repeat_every}
              onChange={(e) => setForm({ ...form, repeat_every: Number(e.target.value) })}
            />
          </Field>
          <Field label="重复截止日期" hint="留空表示不限日期">
            <Input
              type="date"
              value={form.repeat_until}
              onChange={(e) => setForm({ ...form, repeat_until: e.target.value })}
            />
          </Field>
          <Field label="剩余次数" hint="0 表示无限重复">
            <Input
              type="number"
              min={0}
              value={form.remaining_repetitions}
              onChange={(e) => setForm({ ...form, remaining_repetitions: Number(e.target.value) })}
            />
          </Field>
          <div className="check-group">
            <label className="check">
              <input
                type="checkbox"
                checked={form.active}
                onChange={(e) => setForm({ ...form, active: e.target.checked })}
              />
              <span>启用</span>
            </label>
          </div>
        </form>
      </Modal>

      <Modal
        open={Boolean(deleting)}
        onClose={() => setDeleting(null)}
        eyebrow="DELETE RECURRENCE"
        title="删除周期交易"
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
        <p className="confirm-text">确定删除周期交易「{deleting?.name}」吗？已生成的交易不会被删除。</p>
      </Modal>
    </div>
  );
}
