import { useCallback, useEffect, useMemo, useState, type FormEvent } from 'react';
import { useSearchParams } from 'react-router-dom';
import {
  api,
  type Account,
  type BudgetUsage,
  type Category,
  type Tag,
  type Transaction,
  type TransactionType,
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
  TextArea,
} from '../components/ui';

interface TxGroup {
  id: string;
  primary: Transaction;
  lines: Transaction[];
}

function groupTransactions(list: Transaction[]): TxGroup[] {
  const map = new Map<string, TxGroup>();
  for (const tx of list) {
    const existing = map.get(tx.group_id);
    if (existing) {
      existing.lines.push(tx);
    } else {
      map.set(tx.group_id, { id: tx.group_id, primary: tx, lines: [tx] });
    }
  }
  return Array.from(map.values());
}

interface TxForm {
  type: TransactionType;
  currency: string;
  from_id: string;
  to_id: string;
  amount: string;
  date: string;
  description: string;
  category_id: string;
  budget_id: string;
  tag_ids: string[];
  notes: string;
  cleared: boolean;
  reconciled: boolean;
}

interface TxEditForm {
  description: string;
  category_id: string;
  budget_id: string;
  tag_ids: string[];
  notes: string;
  cleared: boolean;
  reconciled: boolean;
}

const txTypes: TransactionType[] = ['withdrawal', 'deposit', 'transfer', 'opening_balance', 'reconciliation'];

const typeHints: Record<TransactionType, string> = {
  withdrawal: '资金从付款账户流出，记入支出账户',
  deposit: '收入从收入账户流出，进入你的资金账户',
  transfer: '在两个资金账户之间划转',
  opening_balance: '记录账户的期初余额',
  reconciliation: '将账户余额对账到实际金额',
};

const fromLabels: Record<TransactionType, string> = {
  withdrawal: '付款账户（余额减少）',
  deposit: '收入来源账户（余额减少）',
  transfer: '转出账户（余额减少）',
  opening_balance: '对方账户（余额减少）',
  reconciliation: '付款账户（余额减少）',
};

const toLabels: Record<TransactionType, string> = {
  withdrawal: '支出账户（余额增加）',
  deposit: '入账账户（余额增加）',
  transfer: '转入账户（余额增加）',
  opening_balance: '入账账户（余额增加）',
  reconciliation: '入账账户（余额增加）',
};

export function TransactionsPage() {
  const [searchParams] = useSearchParams();
  const [accounts, setAccounts] = useState<Account[]>([]);
  const [categories, setCategories] = useState<Category[]>([]);
  const [budgets, setBudgets] = useState<BudgetUsage[]>([]);
  const [tags, setTags] = useState<Tag[]>([]);
  const [transactions, setTransactions] = useState<Transaction[]>([]);
  const [deleted, setDeleted] = useState<Transaction[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [tab, setTab] = useState<'active' | 'deleted'>('active');

  const [filters, setFilters] = useState(() => ({
    accountId: searchParams.get('account_id') ?? '',
    type: searchParams.get('type') ?? '',
    categoryId: searchParams.get('category_id') ?? '',
    tagId: searchParams.get('tag_id') ?? '',
    dateFrom: searchParams.get('date_from') ?? '',
    dateTo: searchParams.get('date_to') ?? '',
    search: searchParams.get('search') ?? '',
  }));

  const [createOpen, setCreateOpen] = useState(() => searchParams.get('new') === '1');
  const [form, setForm] = useState<TxForm>({
    type: 'withdrawal',
    currency: 'CNY',
    from_id: '',
    to_id: '',
    amount: '',
    date: toDateInput(new Date()),
    description: '',
    category_id: '',
    budget_id: '',
    tag_ids: [],
    notes: '',
    cleared: false,
    reconciled: false,
  });
  const [formError, setFormError] = useState('');
  const [saving, setSaving] = useState(false);
  const [newCategoryOpen, setNewCategoryOpen] = useState(false);
  const [newCategoryName, setNewCategoryName] = useState('');
  const [categoryBusy, setCategoryBusy] = useState(false);
  const [newTagOpen, setNewTagOpen] = useState(false);
  const [newTagName, setNewTagName] = useState('');
  const [tagBusy, setTagBusy] = useState(false);

  const [detail, setDetail] = useState<TxGroup | null>(null);
  const [editOpen, setEditOpen] = useState(false);
  const [editGroup, setEditGroup] = useState<TxGroup | null>(null);
  const [editForm, setEditForm] = useState<TxEditForm>({
    description: '',
    category_id: '',
    budget_id: '',
    tag_ids: [],
    notes: '',
    cleared: false,
    reconciled: false,
  });
  const [editError, setEditError] = useState('');
  const [editBusy, setEditBusy] = useState(false);
  const [reconcilingId, setReconcilingId] = useState('');
  const [deleting, setDeleting] = useState<TxGroup | null>(null);
  const [deleteError, setDeleteError] = useState('');
  const [deleteBusy, setDeleteBusy] = useState(false);
  const [restoringId, setRestoringId] = useState('');

  const load = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const [acc, cats, budgetList, tagList, txs, del] = await Promise.all([
        api.accounts(),
        api.categories(),
        api.budgets(),
        api.tags(),
        api.transactions(),
        api.deletedTransactions(),
      ]);
      setAccounts(acc);
      setCategories(cats);
      setBudgets(budgetList);
      setTags(tagList);
      setTransactions(txs);
      setDeleted(del);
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
  const budgetMap = useMemo(() => new Map(budgets.map((b) => [b.id, b.name])), [budgets]);
  const tagMap = useMemo(() => new Map(tags.map((t) => [t.id, t.name])), [tags]);
  const currencies = useMemo(
    () => Array.from(new Set(accounts.map((a) => a.currency))).sort(),
    [accounts],
  );

  const accountName = (id: string) => accountMap.get(id)?.name ?? '未知账户';
  const categoryName = (id?: string) => (id ? categoryMap.get(id) ?? '未分类' : '未分类');
  const budgetName = (id?: string) => (id ? budgetMap.get(id) ?? '未知预算' : '—');
  const tagNames = (ids?: string[]) => (ids ?? []).map((id) => tagMap.get(id) ?? '未知标签');

  const filtered = useMemo(() => {
    return transactions.filter((tx) => {
      if (filters.accountId && tx.source_id !== filters.accountId && tx.target_id !== filters.accountId) {
        return false;
      }
      if (filters.type && tx.type !== filters.type) return false;
      if (filters.categoryId && tx.category_id !== filters.categoryId) return false;
      if (filters.tagId && !(tx.tag_ids ?? []).includes(filters.tagId)) return false;
      const day = tx.date.slice(0, 10);
      if (filters.dateFrom && day < filters.dateFrom) return false;
      if (filters.dateTo && day > filters.dateTo) return false;
      if (filters.search) {
        const q = filters.search.toLowerCase();
        const haystack = [
          tx.description,
          tx.notes ?? '',
          tx.external_id ?? '',
          tx.amount.amount,
          accountName(tx.source_id),
          accountName(tx.target_id),
          categoryName(tx.category_id),
          budgetName(tx.budget_id),
          tagNames(tx.tag_ids).join(' '),
        ]
          .join(' ')
          .toLowerCase();
        if (!haystack.includes(q)) return false;
      }
      return true;
    });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [transactions, filters, accountMap, categoryMap]);

  const groups = useMemo(() => groupTransactions(filtered), [filtered]);
  const deletedGroups = useMemo(() => groupTransactions(deleted), [deleted]);

  const activeCounts = useMemo(() => {
    const counts: Record<TransactionType, number> & { total: number } = {
      total: groups.length,
      withdrawal: 0,
      deposit: 0,
      transfer: 0,
      opening_balance: 0,
      reconciliation: 0,
    };
    for (const group of groups) {
      counts[group.primary.type] += 1;
    }
    return counts;
  }, [groups]);

  const hasFilters = Boolean(
    filters.accountId ||
      filters.type ||
      filters.categoryId ||
      filters.tagId ||
      filters.dateFrom ||
      filters.dateTo ||
      filters.search,
  );

  function openCreate() {
    const firstCurrency = currencies[0] ?? 'CNY';
    setForm({
      type: 'withdrawal',
      currency: firstCurrency,
      from_id: '',
      to_id: '',
      amount: '',
      date: toDateInput(new Date()),
      description: '',
      category_id: '',
      budget_id: '',
      tag_ids: [],
      notes: '',
      cleared: false,
      reconciled: false,
    });
    setFormError('');
    setNewCategoryOpen(false);
    setNewCategoryName('');
    setNewTagOpen(false);
    setNewTagName('');
    setCreateOpen(true);
  }

  function toggleTag(selected: string[], tagId: string): string[] {
    return selected.includes(tagId) ? selected.filter((id) => id !== tagId) : [...selected, tagId];
  }

  function openEdit(group: TxGroup) {
    setEditGroup(group);
    setEditForm({
      description: group.primary.description,
      category_id: group.primary.category_id ?? '',
      budget_id: group.primary.budget_id ?? '',
      tag_ids: group.primary.tag_ids ?? [],
      notes: group.primary.notes ?? '',
      cleared: group.primary.cleared,
      reconciled: Boolean(group.primary.reconciled),
    });
    setEditError('');
    setEditOpen(true);
  }

  async function submitTransaction(event: FormEvent) {
    event.preventDefault();
    setFormError('');
    const amountNumber = Number(form.amount);
    if (!form.amount.trim() || Number.isNaN(amountNumber) || amountNumber <= 0) {
      setFormError('请输入大于 0 的金额');
      return;
    }
    if (!form.from_id || !form.to_id) {
      setFormError('请选择转出账户和转入账户');
      return;
    }
    if (form.from_id === form.to_id) {
      setFormError('转出账户和转入账户不能相同');
      return;
    }
    const from = accountMap.get(form.from_id);
    const to = accountMap.get(form.to_id);
    if (from && to && from.currency !== to.currency) {
      setFormError('转出账户与转入账户币种必须一致');
      return;
    }
    // Deposit-like types store the receiving account in source_id on the API.
    const depositLike = form.type === 'deposit' || form.type === 'opening_balance';
    const sourceId = depositLike ? form.to_id : form.from_id;
    const targetId = depositLike ? form.from_id : form.to_id;
    setSaving(true);
    try {
      await api.createTransaction({
        type: form.type,
        source_id: sourceId,
        target_id: targetId,
        amount: amountNumber.toFixed(2),
        currency: form.currency,
        description: form.description.trim(),
        date: `${form.date}T00:00:00Z`,
        category_id: form.category_id || undefined,
        budget_id: form.budget_id || undefined,
        tag_ids: form.tag_ids.length > 0 ? form.tag_ids : undefined,
        notes: form.notes.trim() || undefined,
        cleared: form.cleared || form.reconciled,
        reconciled: form.reconciled,
      });
      setCreateOpen(false);
      setNotice('交易已记录，账户余额已同步更新');
      await load();
    } catch (err) {
      setFormError(errorMessage(err));
    } finally {
      setSaving(false);
    }
  }

  async function createCategoryInline() {
    const name = newCategoryName.trim();
    if (!name) return;
    setCategoryBusy(true);
    setFormError('');
    try {
      const created = await api.createCategory(name);
      setCategories((prev) => [...prev, created]);
      setForm({ ...form, category_id: created.id });
      setNewCategoryOpen(false);
      setNewCategoryName('');
    } catch (err) {
      setFormError(errorMessage(err));
    } finally {
      setCategoryBusy(false);
    }
  }

  async function createTagInline() {
    const name = newTagName.trim();
    if (!name) return;
    setTagBusy(true);
    setFormError('');
    try {
      const created = await api.createTag(name);
      setTags((prev) => [...prev, created].sort((a, b) => a.name.localeCompare(b.name)));
      setForm((prev) => ({ ...prev, tag_ids: [...prev.tag_ids, created.id] }));
      setNewTagOpen(false);
      setNewTagName('');
    } catch (err) {
      setFormError(errorMessage(err));
    } finally {
      setTagBusy(false);
    }
  }

  async function submitEdit(event: FormEvent) {
    event.preventDefault();
    if (!editGroup) return;
    setEditError('');
    setEditBusy(true);
    try {
      const updated = await api.updateTransaction(editGroup.primary.id, {
        description: editForm.description.trim(),
        category_id: editForm.category_id,
        budget_id: editForm.budget_id,
        notes: editForm.notes.trim(),
        cleared: editForm.cleared || editForm.reconciled,
        reconciled: editForm.reconciled,
        tag_ids: editForm.tag_ids,
      });
      setEditOpen(false);
      setDetail((prev) =>
        prev
          ? {
              ...prev,
              primary: updated,
              lines: prev.lines.map((line) => (line.id === updated.id ? updated : line)),
            }
          : prev,
      );
      setNotice('交易已更新');
      await load();
    } catch (err) {
      setEditError(errorMessage(err));
    } finally {
      setEditBusy(false);
    }
  }

  async function toggleReconcile(group: TxGroup) {
    const target = !group.primary.reconciled;
    setReconcilingId(group.id);
    setError('');
    try {
      const updated = await api.reconcileTransaction(group.primary.id, {
        reconciled: target,
        cleared: target,
      });
      setNotice(target ? '交易已标记为已对账' : '已取消对账标记');
      setDetail((prev) =>
        prev && prev.id === group.id
          ? {
              ...prev,
              primary: updated,
              lines: prev.lines.map((line) => (line.id === updated.id ? updated : line)),
            }
          : prev,
      );
      await load();
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setReconcilingId('');
    }
  }

  async function confirmDelete() {
    if (!deleting) return;
    setDeleteError('');
    setDeleteBusy(true);
    try {
      await api.deleteTransaction(deleting.primary.id);
      setDeleting(null);
      setDetail(null);
      setNotice('交易已移入回收站，账户余额已回退');
      await load();
    } catch (err) {
      setDeleteError(errorMessage(err));
    } finally {
      setDeleteBusy(false);
    }
  }

  async function restore(group: TxGroup) {
    setRestoringId(group.id);
    setError('');
    try {
      await api.restoreTransaction(group.primary.id);
      setNotice('交易已恢复，账户余额已重新计入');
      await load();
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setRestoringId('');
    }
  }

  const fromOptions = accounts.filter((a) => a.currency === form.currency);
  const toOptions = accounts.filter((a) => a.currency === form.currency && a.id !== form.from_id);

  return (
    <div className="page">
      <PageHeader
        index="02"
        eyebrow="TRANSACTIONS / 交易"
        title="交易"
        description="复式记账的每一笔资金流动。筛选、记录、追溯，或从回收站恢复误删的记录。"
        actions={
          <Button onClick={openCreate}>
            <span className="btn__plus">+</span> 记一笔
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

      <section className="tx-stats reveal" style={{ animationDelay: '60ms' }}>
        <div className="stat-tile stat-tile--boxed">
          <span className="stat-tile__label">交易笔数</span>
          <span className="stat-tile__value mono">{String(activeCounts.total).padStart(2, '0')}</span>
        </div>
        <div className="stat-tile stat-tile--boxed">
          <span className="stat-tile__label">支出</span>
          <span className="stat-tile__value mono">{String(activeCounts.withdrawal).padStart(2, '0')}</span>
        </div>
        <div className="stat-tile stat-tile--boxed">
          <span className="stat-tile__label">收入</span>
          <span className="stat-tile__value mono">{String(activeCounts.deposit).padStart(2, '0')}</span>
        </div>
        <div className="stat-tile stat-tile--boxed">
          <span className="stat-tile__label">转账</span>
          <span className="stat-tile__value mono">{String(activeCounts.transfer).padStart(2, '0')}</span>
        </div>
      </section>

      <div className="tabs reveal" style={{ animationDelay: '100ms' }}>
        <button
          className={`tab${tab === 'active' ? ' tab--active' : ''}`}
          onClick={() => setTab('active')}
        >
          当前交易 <span className="tab__count">{groups.length}</span>
        </button>
        <button
          className={`tab${tab === 'deleted' ? ' tab--active' : ''}`}
          onClick={() => setTab('deleted')}
        >
          回收站 <span className="tab__count">{deletedGroups.length}</span>
        </button>
      </div>

      {tab === 'active' ? (
        <section className="filters reveal" style={{ animationDelay: '140ms' }}>
          <div className="filters__search">
            <Input
              value={filters.search}
              onChange={(e) => setFilters({ ...filters, search: e.target.value })}
              placeholder="搜索描述、备注、金额或账户…"
              aria-label="搜索交易"
            />
          </div>
          <Select
            value={filters.accountId}
            onChange={(e) => setFilters({ ...filters, accountId: e.target.value })}
            aria-label="按账户筛选"
          >
            <option value="">全部账户</option>
            {accounts.map((a) => (
              <option key={a.id} value={a.id}>
                {a.name}
              </option>
            ))}
          </Select>
          <Select
            value={filters.type}
            onChange={(e) => setFilters({ ...filters, type: e.target.value })}
            aria-label="按类型筛选"
          >
            <option value="">全部类型</option>
            {txTypes.map((type) => (
              <option key={type} value={type}>
                {transactionTypeLabels[type]}
              </option>
            ))}
          </Select>
          <Select
            value={filters.categoryId}
            onChange={(e) => setFilters({ ...filters, categoryId: e.target.value })}
            aria-label="按分类筛选"
          >
            <option value="">全部分类</option>
            {categories.map((c) => (
              <option key={c.id} value={c.id}>
                {c.name}
              </option>
            ))}
          </Select>
          <Select
            value={filters.tagId}
            onChange={(e) => setFilters({ ...filters, tagId: e.target.value })}
            aria-label="按标签筛选"
          >
            <option value="">全部标签</option>
            {tags.map((t) => (
              <option key={t.id} value={t.id}>
                #{t.name}
              </option>
            ))}
          </Select>
          <Input
            type="date"
            value={filters.dateFrom}
            onChange={(e) => setFilters({ ...filters, dateFrom: e.target.value })}
            aria-label="开始日期"
          />
          <span className="filters__dash">—</span>
          <Input
            type="date"
            value={filters.dateTo}
            onChange={(e) => setFilters({ ...filters, dateTo: e.target.value })}
            aria-label="结束日期"
          />
          {hasFilters ? (
            <Button
              variant="quiet"
              type="button"
              onClick={() =>
                setFilters({
                  accountId: '',
                  type: '',
                  categoryId: '',
                  tagId: '',
                  dateFrom: '',
                  dateTo: '',
                  search: '',
                })
              }
            >
              清除
            </Button>
          ) : null}
        </section>
      ) : null}

      <section className="sheet reveal" style={{ animationDelay: '180ms' }}>
        {loading ? (
          <LoadingRows rows={6} />
        ) : tab === 'active' ? (
          groups.length === 0 ? (
            <EmptyState
              title={transactions.length === 0 ? '还没有交易记录' : '没有符合条件的交易'}
              description={
                transactions.length === 0
                  ? '记下第一笔支出或收入，账户余额会随交易自动变化。'
                  : '调整筛选条件，或清除筛选查看全部记录。'
              }
              action={
                transactions.length === 0 ? (
                  <Button onClick={openCreate}>
                    <span className="btn__plus">+</span> 记一笔
                  </Button>
                ) : undefined
              }
            />
          ) : (
            <div className="table-wrap">
              <table className="ledger-table">
                <thead>
                  <tr>
                    <th>日期</th>
                    <th>交易</th>
                    <th>类型</th>
                    <th>流向</th>
                    <th>分类</th>
                    <th className="num">金额</th>
                    <th className="actions-col">操作</th>
                  </tr>
                </thead>
                <tbody>
                  {groups.map((group, idx) => {
                    const tx = group.primary;
                    const signed = signedAmount(tx.type, tx.amount.amount);
                    const flow = flowAccounts(tx);
                    return (
                      <tr key={group.id} className="row-in" style={{ animationDelay: `${idx * 22}ms` }}>
                        <td className="mono date-cell">{formatDate(tx.date)}</td>
                        <td>
                          <button className="link-title" onClick={() => setDetail(group)}>
                            {tx.description || '（无描述）'}
                          </button>
                          {tx.notes ? <span className="cell-sub clamp">{tx.notes}</span> : null}
                        </td>
                        <td>
                          <span className={`badge badge--tx-${tx.type}`}>{transactionTypeLabels[tx.type]}</span>
                        </td>
                        <td>
                          <span className="flow">
                            <span>{accountName(flow.from)}</span>
                            <span className="flow__arrow" aria-hidden="true">
                              →
                            </span>
                            <span>{accountName(flow.to)}</span>
                          </span>
                        </td>
                        <td>
                          <span className="category-tag">{categoryName(tx.category_id)}</span>
                          {tagNames(tx.tag_ids).length > 0 ? (
                            <span className="tx-tags">
                              {tagNames(tx.tag_ids).map((name) => (
                                <span className="tag-chip" key={name}>
                                  #{name}
                                </span>
                              ))}
                            </span>
                          ) : null}
                          {tx.reconciled ? <span className="reconciled-mark" title="已对账">✓ 对账</span> : null}
                        </td>
                        <td className={`num mono amount ${signed < 0 ? 'amount--out' : signed > 0 ? 'amount--in' : ''}`}>
                          {tx.type === 'transfer'
                            ? formatMoney(tx.amount.amount, tx.amount.currency)
                            : `${signed > 0 ? '+' : signed < 0 ? '−' : ''}${formatMoney(Math.abs(signed), tx.amount.currency)}`}
                        </td>
                        <td className="actions-col">
                          <div className="row-actions">
                            <button className="text-btn" onClick={() => setDetail(group)}>
                              详情
                            </button>
                            <button className="text-btn" onClick={() => openEdit(group)}>
                              编辑
                            </button>
                            <button
                              className="text-btn"
                              disabled={reconcilingId === group.id}
                              onClick={() => toggleReconcile(group)}
                            >
                              {group.primary.reconciled ? '取消对账' : '对账'}
                            </button>
                            <button
                              className="text-btn text-btn--danger"
                              onClick={() => {
                                setDeleting(group);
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
          )
        ) : deletedGroups.length === 0 ? (
          <EmptyState title="回收站是空的" description="被删除的交易会暂存在这里，可以随时恢复并重新计入账户余额。" />
        ) : (
          <div className="table-wrap">
            <table className="ledger-table ledger-table--muted">
              <thead>
                <tr>
                  <th>日期</th>
                  <th>交易</th>
                  <th>类型</th>
                  <th>流向</th>
                  <th className="num">金额</th>
                  <th className="actions-col">操作</th>
                </tr>
              </thead>
              <tbody>
                {deletedGroups.map((group, idx) => {
                  const tx = group.primary;
                  const flow = flowAccounts(tx);
                  return (
                    <tr key={group.id} className="row-in" style={{ animationDelay: `${idx * 22}ms` }}>
                      <td className="mono date-cell">{formatDate(tx.date)}</td>
                      <td>
                        <span className="cell-strong">{tx.description || '（无描述）'}</span>
                      </td>
                      <td>
                        <span className={`badge badge--tx-${tx.type}`}>{transactionTypeLabels[tx.type]}</span>
                      </td>
                      <td>
                        <span className="flow">
                          <span>{accountName(flow.from)}</span>
                          <span className="flow__arrow">→</span>
                          <span>{accountName(flow.to)}</span>
                        </span>
                      </td>
                      <td className="num mono amount">{formatMoney(tx.amount.amount, tx.amount.currency)}</td>
                      <td className="actions-col">
                        <Button
                          variant="secondary"
                          loading={restoringId === group.id}
                          onClick={() => restore(group)}
                        >
                          恢复
                        </Button>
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
        open={createOpen}
        onClose={() => setCreateOpen(false)}
        eyebrow="NEW TRANSACTION"
        title="记一笔"
        size="lg"
        footer={
          <>
            <Button variant="quiet" type="button" onClick={() => setCreateOpen(false)}>
              取消
            </Button>
            <Button type="submit" form="tx-form" loading={saving}>
              记录交易
            </Button>
          </>
        }
      >
        <form id="tx-form" className="form-grid" onSubmit={submitTransaction}>
          {formError ? <Notice tone="error">{formError}</Notice> : null}
          <div className="span-2">
            <span className="field__label">交易类型</span>
            <div className="segmented" role="group" aria-label="交易类型">
              {txTypes.map((type) => (
                <button
                  key={type}
                  type="button"
                  className={`segmented__item${form.type === type ? ' segmented__item--active' : ''}`}
                  onClick={() => setForm({ ...form, type })}
                >
                  {transactionTypeLabels[type]}
                </button>
              ))}
            </div>
            <span className="field__hint">{typeHints[form.type]}</span>
          </div>

          <Field label="金额">
            <Input
              inputMode="decimal"
              value={form.amount}
              onChange={(e) => setForm({ ...form, amount: e.target.value })}
              placeholder="0.00"
              autoFocus
            />
          </Field>
          <Field label="币种" hint={fromOptions.length === 0 ? '当前币种下暂无账户' : undefined}>
            <Select
              value={form.currency}
              onChange={(e) => {
                const currency = e.target.value;
                const fromAcc = accounts.find((a) => a.id === form.from_id);
                const toAcc = accounts.find((a) => a.id === form.to_id);
                setForm({
                  ...form,
                  currency,
                  from_id: fromAcc?.currency === currency ? form.from_id : '',
                  to_id: toAcc?.currency === currency ? form.to_id : '',
                });
              }}
            >
              {currencies.length === 0 ? <option value={form.currency}>{form.currency}</option> : null}
              {currencies.map((c) => (
                <option key={c} value={c}>
                  {c}
                </option>
              ))}
            </Select>
          </Field>

          <Field label={fromLabels[form.type]}>
            <Select
              value={form.from_id}
              onChange={(e) => {
                const fromId = e.target.value;
                setForm({
                  ...form,
                  from_id: fromId,
                  to_id: form.to_id === fromId ? '' : form.to_id,
                });
              }}
            >
              <option value="">选择账户</option>
              {fromOptions.map((a) => (
                <option key={a.id} value={a.id}>
                  {a.name} · {formatMoney(a.balance, a.currency)}
                </option>
              ))}
            </Select>
          </Field>
          <Field label={toLabels[form.type]}>
            <Select
              value={form.to_id}
              onChange={(e) => setForm({ ...form, to_id: e.target.value })}
            >
              <option value="">选择账户</option>
              {toOptions.map((a) => (
                <option key={a.id} value={a.id}>
                  {a.name} · {formatMoney(a.balance, a.currency)}
                </option>
              ))}
            </Select>
          </Field>

          <Field label="日期">
            <Input
              type="date"
              value={form.date}
              onChange={(e) => setForm({ ...form, date: e.target.value })}
              required
            />
          </Field>
          <Field label="分类">
            <div className="input-with-action">
              <Select
                value={form.category_id}
                onChange={(e) => setForm({ ...form, category_id: e.target.value })}
              >
                <option value="">未分类</option>
                {categories.map((c) => (
                  <option key={c.id} value={c.id}>
                    {c.name}
                  </option>
                ))}
              </Select>
              <button
                type="button"
                className="mini-btn"
                onClick={() => setNewCategoryOpen((v) => !v)}
                title="新增分类"
              >
                {newCategoryOpen ? '取消' : '＋ 新分类'}
              </button>
            </div>
          </Field>
          {newCategoryOpen ? (
            <div className="inline-create span-2">
              <Input
                value={newCategoryName}
                onChange={(e) => setNewCategoryName(e.target.value)}
                placeholder="新分类名称"
                onKeyDown={(e) => {
                  if (e.key === 'Enter') {
                    e.preventDefault();
                    void createCategoryInline();
                  }
                }}
              />
              <Button type="button" variant="secondary" loading={categoryBusy} onClick={createCategoryInline}>
                添加并选择
              </Button>
            </div>
          ) : null}

          <Field label="预算">
            <Select
              value={form.budget_id}
              onChange={(e) => setForm({ ...form, budget_id: e.target.value })}
            >
              <option value="">不关联预算</option>
              {budgets.map((b) => (
                <option key={b.id} value={b.id}>
                  {b.name} · {b.currency}
                </option>
              ))}
            </Select>
          </Field>
          <Field label="标签" hint="可多选">
            <div className="tag-picker">
              {tags.length === 0 ? <span className="cell-sub">暂无标签</span> : null}
              {tags.map((t) => (
                <button
                  key={t.id}
                  type="button"
                  className={`tag-chip tag-chip--pick${form.tag_ids.includes(t.id) ? ' tag-chip--active' : ''}`}
                  onClick={() => setForm({ ...form, tag_ids: toggleTag(form.tag_ids, t.id) })}
                >
                  #{t.name}
                </button>
              ))}
              <button
                type="button"
                className="mini-btn"
                onClick={() => setNewTagOpen((v) => !v)}
                title="新增标签"
              >
                {newTagOpen ? '取消' : '＋ 新标签'}
              </button>
            </div>
          </Field>
          {newTagOpen ? (
            <div className="inline-create span-2">
              <Input
                value={newTagName}
                onChange={(e) => setNewTagName(e.target.value)}
                placeholder="新标签名称"
                onKeyDown={(e) => {
                  if (e.key === 'Enter') {
                    e.preventDefault();
                    void createTagInline();
                  }
                }}
              />
              <Button type="button" variant="secondary" loading={tagBusy} onClick={createTagInline}>
                添加并选择
              </Button>
            </div>
          ) : null}
          <Field label="描述" className="span-2">
            <Input
              value={form.description}
              onChange={(e) => setForm({ ...form, description: e.target.value })}
              placeholder="例如：午餐 · 便利店"
            />
          </Field>
          <Field label="备注" className="span-2">
            <TextArea
              rows={2}
              value={form.notes}
              onChange={(e) => setForm({ ...form, notes: e.target.value })}
              placeholder="可选的补充信息"
            />
          </Field>
          <div className="check-row span-2">
            <label className="check">
              <input
                type="checkbox"
                checked={form.cleared}
                onChange={(e) => setForm({ ...form, cleared: e.target.checked })}
              />
              <span>已清算</span>
            </label>
            <label className="check">
              <input
                type="checkbox"
                checked={form.reconciled}
                onChange={(e) =>
                  setForm({
                    ...form,
                    reconciled: e.target.checked,
                    cleared: e.target.checked ? true : form.cleared,
                  })
                }
              />
              <span>已对账</span>
            </label>
          </div>
        </form>
      </Modal>

      <Modal
        open={Boolean(detail)}
        onClose={() => setDetail(null)}
        eyebrow="TRANSACTION DETAIL"
        title={detail?.primary.description || '交易详情'}
        footer={
          detail ? (
            <>
              <Button variant="quiet" onClick={() => setDetail(null)}>
                关闭
              </Button>
              <Button variant="secondary" onClick={() => openEdit(detail)}>
                编辑交易
              </Button>
              <Button
                variant="secondary"
                loading={reconcilingId === detail.id}
                onClick={() => toggleReconcile(detail)}
              >
                {detail.primary.reconciled ? '取消对账' : '标记已对账'}
              </Button>
              <Button
                variant="danger"
                onClick={() => {
                  setDeleting(detail);
                  setDeleteError('');
                }}
              >
                删除交易
              </Button>
            </>
          ) : null
        }
      >
        {detail ? (
          <div className="detail-grid">
            <div className="detail-amount">
              <span className="eyebrow">AMOUNT</span>
              <strong className="big-number">
                {formatMoney(detail.primary.amount.amount, detail.primary.amount.currency)}
              </strong>
              <span className={`badge badge--tx-${detail.primary.type}`}>
                {transactionTypeLabels[detail.primary.type]}
              </span>
            </div>
            <dl className="detail-list">
              <div>
                <dt>日期</dt>
                <dd className="mono">{formatDate(detail.primary.date)}</dd>
              </div>
              <div>
                <dt>流向</dt>
                <dd>
                  {accountName(flowAccounts(detail.primary).from)} → {accountName(flowAccounts(detail.primary).to)}
                </dd>
              </div>
              <div>
                <dt>分类</dt>
                <dd>{categoryName(detail.primary.category_id)}</dd>
              </div>
              <div>
                <dt>预算</dt>
                <dd>{budgetName(detail.primary.budget_id)}</dd>
              </div>
              <div>
                <dt>标签</dt>
                <dd>
                  {tagNames(detail.primary.tag_ids).length > 0
                    ? tagNames(detail.primary.tag_ids).map((name) => (
                        <span className="tag-chip" key={name}>
                          #{name}
                        </span>
                      ))
                    : '—'}
                </dd>
              </div>
              <div>
                <dt>状态</dt>
                <dd>
                  {detail.primary.reconciled
                    ? '已对账'
                    : detail.primary.cleared
                      ? '已清算'
                      : '未清算'}
                </dd>
              </div>
              <div>
                <dt>备注</dt>
                <dd>{detail.primary.notes || '—'}</dd>
              </div>
              {detail.primary.external_id ? (
                <div>
                  <dt>外部编号</dt>
                  <dd className="mono">{detail.primary.external_id}</dd>
                </div>
              ) : null}
              <div>
                <dt>交易组</dt>
                <dd className="mono small">{detail.primary.group_id}</dd>
              </div>
              <div>
                <dt>记录时间</dt>
                <dd className="mono">{formatDateTime(detail.primary.created_at)}</dd>
              </div>
            </dl>
            <div className="journal-lines">
              <p className="eyebrow">JOURNAL LINES / 复式分录</p>
              {detail.lines.map((line, index) => (
                <div className="journal-line" key={line.id}>
                  <span className="journal-line__index">{String(index + 1).padStart(2, '0')}</span>
                  <span className="mono small">{line.id}</span>
                  <span className="mono">{formatMoney(line.amount.amount, line.amount.currency)}</span>
                </div>
              ))}
            </div>
          </div>
        ) : null}
      </Modal>

      <Modal
        open={editOpen}
        onClose={() => setEditOpen(false)}
        eyebrow="EDIT TRANSACTION"
        title="编辑交易"
        size="lg"
        footer={
          <>
            <Button variant="quiet" type="button" onClick={() => setEditOpen(false)}>
              取消
            </Button>
            <Button type="submit" form="tx-edit-form" loading={editBusy}>
              保存修改
            </Button>
          </>
        }
      >
        <form id="tx-edit-form" className="form-grid" onSubmit={submitEdit}>
          {editError ? <Notice tone="error">{editError}</Notice> : null}
          {editGroup ? (
            <div className="span-2 edit-summary">
              <strong>{formatMoney(editGroup.primary.amount.amount, editGroup.primary.amount.currency)}</strong>
              <span className="cell-sub">
                {accountName(flowAccounts(editGroup.primary).from)} →{' '}
                {accountName(flowAccounts(editGroup.primary).to)} · {formatDate(editGroup.primary.date)}
              </span>
            </div>
          ) : null}
          <Field label="描述" className="span-2">
            <Input
              value={editForm.description}
              onChange={(e) => setEditForm({ ...editForm, description: e.target.value })}
              placeholder="交易描述"
            />
          </Field>
          <Field label="分类">
            <Select
              value={editForm.category_id}
              onChange={(e) => setEditForm({ ...editForm, category_id: e.target.value })}
            >
              <option value="">未分类</option>
              {categories.map((c) => (
                <option key={c.id} value={c.id}>
                  {c.name}
                </option>
              ))}
            </Select>
          </Field>
          <Field label="预算">
            <Select
              value={editForm.budget_id}
              onChange={(e) => setEditForm({ ...editForm, budget_id: e.target.value })}
            >
              <option value="">不关联预算</option>
              {budgets.map((b) => (
                <option key={b.id} value={b.id}>
                  {b.name} · {b.currency}
                </option>
              ))}
            </Select>
          </Field>
          <Field label="标签" className="span-2" hint="可多选">
            <div className="tag-picker">
              {tags.length === 0 ? <span className="cell-sub">暂无标签</span> : null}
              {tags.map((t) => (
                <button
                  key={t.id}
                  type="button"
                  className={`tag-chip tag-chip--pick${editForm.tag_ids.includes(t.id) ? ' tag-chip--active' : ''}`}
                  onClick={() =>
                    setEditForm({ ...editForm, tag_ids: toggleTag(editForm.tag_ids, t.id) })
                  }
                >
                  #{t.name}
                </button>
              ))}
            </div>
          </Field>
          <Field label="备注" className="span-2">
            <TextArea
              rows={2}
              value={editForm.notes}
              onChange={(e) => setEditForm({ ...editForm, notes: e.target.value })}
              placeholder="可选的补充信息"
            />
          </Field>
          <div className="check-row span-2">
            <label className="check">
              <input
                type="checkbox"
                checked={editForm.cleared}
                onChange={(e) => setEditForm({ ...editForm, cleared: e.target.checked })}
              />
              <span>已清算</span>
            </label>
            <label className="check">
              <input
                type="checkbox"
                checked={editForm.reconciled}
                onChange={(e) =>
                  setEditForm({
                    ...editForm,
                    reconciled: e.target.checked,
                    cleared: e.target.checked ? true : editForm.cleared,
                  })
                }
              />
              <span>已对账</span>
            </label>
          </div>
        </form>
      </Modal>

      <Modal
        open={Boolean(deleting)}
        onClose={() => setDeleting(null)}
        eyebrow="DELETE TRANSACTION"
        title="删除这笔交易？"
        size="sm"
        footer={
          <>
            <Button variant="quiet" onClick={() => setDeleting(null)}>
              取消
            </Button>
            <Button variant="danger" onClick={confirmDelete} loading={deleteBusy}>
              确认删除
            </Button>
          </>
        }
      >
        {deleteError ? <Notice tone="error">{deleteError}</Notice> : null}
        <p className="confirm-text">
          交易将移入回收站，相关账户余额会自动回退。之后可以在回收站中恢复这笔交易。
        </p>
      </Modal>
    </div>
  );
}
