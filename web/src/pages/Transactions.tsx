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
  formatMoney,
  signedAmount,
  toDateInput,
  transactionTypeLabels,
} from '../format';
import { Button, EmptyState, LoadingRows, Notice, PageHeader } from '../components/ui';
import {
  type TxEditForm,
  type TxForm,
  type TxFilters,
  type TxGroup,
  emptyTxFilters,
  groupTransactions,
} from '../features/transactions/model';
import { TransactionFilters } from '../features/transactions/TransactionFilters';
import { usePageStatus } from '../features/usePageStatus';
import {
  TransactionCreateModal,
  TransactionDeleteModal,
  TransactionDetailModal,
  TransactionEditModal,
} from '../features/transactions/TransactionModals';

export function TransactionsPage() {
  const [searchParams] = useSearchParams();
  const [accounts, setAccounts] = useState<Account[]>([]);
  const [categories, setCategories] = useState<Category[]>([]);
  const [budgets, setBudgets] = useState<BudgetUsage[]>([]);
  const [tags, setTags] = useState<Tag[]>([]);
  const [transactions, setTransactions] = useState<Transaction[]>([]);
  const [deleted, setDeleted] = useState<Transaction[]>([]);
  const [loading, setLoading] = useState(true);
  const { error, setError, notice, setNotice } = usePageStatus();
  const [tab, setTab] = useState<'active' | 'deleted'>('active');

  const [filters, setFilters] = useState<TxFilters>(() => ({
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
        <TransactionFilters
          filters={filters}
          onChange={setFilters}
          onClear={() => setFilters({ ...emptyTxFilters })}
          hasFilters={hasFilters}
          accounts={accounts}
          categories={categories}
          tags={tags}
        />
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

      <TransactionCreateModal
        open={createOpen}
        onClose={() => setCreateOpen(false)}
        form={form}
        setForm={setForm}
        formError={formError}
        saving={saving}
        onSubmit={submitTransaction}
        accounts={accounts}
        categories={categories}
        budgets={budgets}
        tags={tags}
        currencies={currencies}
        fromOptions={fromOptions}
        toOptions={toOptions}
        newCategoryOpen={newCategoryOpen}
        setNewCategoryOpen={setNewCategoryOpen}
        newCategoryName={newCategoryName}
        setNewCategoryName={setNewCategoryName}
        categoryBusy={categoryBusy}
        createCategoryInline={createCategoryInline}
        newTagOpen={newTagOpen}
        setNewTagOpen={setNewTagOpen}
        newTagName={newTagName}
        setNewTagName={setNewTagName}
        tagBusy={tagBusy}
        createTagInline={createTagInline}
        toggleTag={toggleTag}
      />

      <TransactionDetailModal
        detail={detail}
        onClose={() => setDetail(null)}
        onEdit={openEdit}
        reconcilingId={reconcilingId}
        onToggleReconcile={toggleReconcile}
        onDelete={(group) => {
          setDeleting(group);
          setDeleteError('');
        }}
        accountName={accountName}
        categoryName={categoryName}
        budgetName={budgetName}
        tagNames={tagNames}
      />

      <TransactionEditModal
        open={editOpen}
        onClose={() => setEditOpen(false)}
        editGroup={editGroup}
        editForm={editForm}
        setEditForm={setEditForm}
        editError={editError}
        editBusy={editBusy}
        onSubmit={submitEdit}
        categories={categories}
        budgets={budgets}
        tags={tags}
        accountName={accountName}
        toggleTag={toggleTag}
      />

      <TransactionDeleteModal
        deleting={deleting}
        onClose={() => setDeleting(null)}
        onConfirm={confirmDelete}
        busy={deleteBusy}
        error={deleteError}
      />
    </div>
  );
}
