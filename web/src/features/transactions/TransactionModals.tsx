import type { Dispatch, FormEvent, SetStateAction } from 'react';
import type { Account, BudgetUsage, Category, Tag } from '../../api';
import { flowAccounts, formatDate, formatDateTime, formatMoney, transactionTypeLabels } from '../../format';
import { Button, Field, Input, Modal, Notice, Select, TextArea } from '../../components/ui';
import { type TxEditForm, type TxForm, type TxGroup, fromLabels, toLabels, txTypes, typeHints } from './model';

interface CreateModalProps {
  open: boolean;
  onClose: () => void;
  form: TxForm;
  setForm: Dispatch<SetStateAction<TxForm>>;
  formError: string;
  saving: boolean;
  onSubmit: (event: FormEvent) => void;
  accounts: Account[];
  categories: Category[];
  budgets: BudgetUsage[];
  tags: Tag[];
  currencies: string[];
  fromOptions: Account[];
  toOptions: Account[];
  newCategoryOpen: boolean;
  setNewCategoryOpen: Dispatch<SetStateAction<boolean>>;
  newCategoryName: string;
  setNewCategoryName: Dispatch<SetStateAction<string>>;
  categoryBusy: boolean;
  createCategoryInline: () => void | Promise<void>;
  newTagOpen: boolean;
  setNewTagOpen: Dispatch<SetStateAction<boolean>>;
  newTagName: string;
  setNewTagName: Dispatch<SetStateAction<string>>;
  tagBusy: boolean;
  createTagInline: () => void | Promise<void>;
  toggleTag: (selected: string[], tagId: string) => string[];
}

export function TransactionCreateModal({
  open,
  onClose,
  form,
  setForm,
  formError,
  saving,
  onSubmit,
  accounts,
  categories,
  budgets,
  tags,
  currencies,
  fromOptions,
  toOptions,
  newCategoryOpen,
  setNewCategoryOpen,
  newCategoryName,
  setNewCategoryName,
  categoryBusy,
  createCategoryInline,
  newTagOpen,
  setNewTagOpen,
  newTagName,
  setNewTagName,
  tagBusy,
  createTagInline,
  toggleTag,
}: CreateModalProps) {
  return (
          <Modal
            open={open}
            onClose={onClose}
            eyebrow="NEW TRANSACTION"
            title="记一笔"
            size="lg"
            footer={
              <>
                <Button variant="quiet" type="button" onClick={onClose}>
                  取消
                </Button>
                <Button type="submit" form="tx-form" loading={saving}>
                  记录交易
                </Button>
              </>
            }
          >
            <form id="tx-form" className="form-grid" onSubmit={onSubmit}>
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
  );
}

interface DetailModalProps {
  detail: TxGroup | null;
  onClose: () => void;
  onEdit: (group: TxGroup) => void;
  reconcilingId: string;
  onToggleReconcile: (group: TxGroup) => void;
  onDelete: (group: TxGroup) => void;
  accountName: (id: string) => string;
  categoryName: (id?: string) => string;
  budgetName: (id?: string) => string;
  tagNames: (ids?: string[]) => string[];
}

export function TransactionDetailModal({
  detail,
  onClose,
  onEdit,
  reconcilingId,
  onToggleReconcile,
  onDelete,
  accountName,
  categoryName,
  budgetName,
  tagNames,
}: DetailModalProps) {
  return (
          <Modal
            open={Boolean(detail)}
            onClose={onClose}
            eyebrow="TRANSACTION DETAIL"
            title={detail?.primary.description || '交易详情'}
            footer={
              detail ? (
                <>
                  <Button variant="quiet" onClick={onClose}>
                    关闭
                  </Button>
                  <Button variant="secondary" onClick={() => onEdit(detail)}>
                    编辑交易
                  </Button>
                  <Button
                    variant="secondary"
                    loading={reconcilingId === detail.id}
                    onClick={() => onToggleReconcile(detail)}
                  >
                    {detail.primary.reconciled ? '取消对账' : '标记已对账'}
                  </Button>
                  <Button
                    variant="danger"
                    onClick={() => onDelete(detail)}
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
  );
}

interface EditModalProps {
  open: boolean;
  onClose: () => void;
  editGroup: TxGroup | null;
  editForm: TxEditForm;
  setEditForm: Dispatch<SetStateAction<TxEditForm>>;
  editError: string;
  editBusy: boolean;
  onSubmit: (event: FormEvent) => void;
  categories: Category[];
  budgets: BudgetUsage[];
  tags: Tag[];
  accountName: (id: string) => string;
  toggleTag: (selected: string[], tagId: string) => string[];
}

export function TransactionEditModal({
  open,
  onClose,
  editGroup,
  editForm,
  setEditForm,
  editError,
  editBusy,
  onSubmit,
  categories,
  budgets,
  tags,
  accountName,
  toggleTag,
}: EditModalProps) {
  return (
          <Modal
            open={open}
            onClose={onClose}
            eyebrow="EDIT TRANSACTION"
            title="编辑交易"
            size="lg"
            footer={
              <>
                <Button variant="quiet" type="button" onClick={onClose}>
                  取消
                </Button>
                <Button type="submit" form="tx-edit-form" loading={editBusy}>
                  保存修改
                </Button>
              </>
            }
          >
            <form id="tx-edit-form" className="form-grid" onSubmit={onSubmit}>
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
  );
}

interface DeleteModalProps {
  deleting: TxGroup | null;
  onClose: () => void;
  onConfirm: () => void | Promise<void>;
  busy: boolean;
  error: string;
}

export function TransactionDeleteModal({ deleting, onClose, onConfirm, busy, error }: DeleteModalProps) {
  return (
          <Modal
            open={Boolean(deleting)}
            onClose={onClose}
            eyebrow="DELETE TRANSACTION"
            title="删除这笔交易？"
            size="sm"
            footer={
              <>
                <Button variant="quiet" onClick={onClose}>
                  取消
                </Button>
                <Button variant="danger" onClick={onConfirm} loading={busy}>
                  确认删除
                </Button>
              </>
            }
          >
            {error ? <Notice tone="error">{error}</Notice> : null}
            <p className="confirm-text">
              交易将移入回收站，相关账户余额会自动回退。之后可以在回收站中恢复这笔交易。
            </p>
          </Modal>
  );
}
