import { useCallback, useEffect, useMemo, useState, type FormEvent } from 'react';
import {
  api,
  ApiError,
  type Account,
  type BudgetUsage,
  type Category,
  type Rule,
  type RuleAction,
  type RuleChange,
  type RuleRunResult,
  type RuleTrigger,
  type Tag,
} from '../api';
import { errorMessage } from '../format';
import { Button, EmptyState, Field, Input, LoadingRows, Modal, Notice, PageHeader, Select } from '../components/ui';

const FIELDS = [
  'description',
  'amount',
  'category_id',
  'budget_id',
  'source_id',
  'target_id',
  'type',
  'notes',
  'external_id',
  'currency',
  'date',
  'cleared',
  'reconciled',
  'tag_ids',
];

const OPERATORS = [
  'equals',
  'not_equals',
  'contains',
  'not_contains',
  'starts_with',
  'ends_with',
  'regex',
  'greater_than',
  'less_than',
  'greater_or_equal',
  'less_or_equal',
  'before',
  'after',
  'is_empty',
  'is_not_empty',
];

const ACTION_FIELDS = [
  'category_id',
  'budget_id',
  'description',
  'notes',
  'tag_id',
  'add_tag',
  'remove_tag',
  'cleared',
  'reconciled',
  'stop_processing',
];

const fieldLabels: Record<string, string> = {
  description: '描述',
  amount: '金额',
  category_id: '分类',
  budget_id: '预算',
  source_id: '来源账户',
  target_id: '目标账户',
  type: '交易类型',
  notes: '备注',
  external_id: '外部 ID',
  currency: '币种',
  date: '日期',
  cleared: '已清账',
  reconciled: '已对账',
  tag_ids: '标签',
  tag_id: '标签',
  add_tag: '添加标签',
  remove_tag: '移除标签',
  stop_processing: '停止后续规则',
};

const operatorLabels: Record<string, string> = {
  equals: '等于',
  not_equals: '不等于',
  contains: '包含',
  not_contains: '不包含',
  starts_with: '开头是',
  ends_with: '结尾是',
  regex: '正则匹配',
  greater_than: '大于',
  less_than: '小于',
  greater_or_equal: '大于等于',
  less_or_equal: '小于等于',
  before: '早于',
  after: '晚于',
  is_empty: '为空',
  is_not_empty: '不为空',
};

const txTypeOptions = [
  { value: 'withdrawal', label: '支出' },
  { value: 'deposit', label: '收入' },
  { value: 'transfer', label: '转账' },
  { value: 'opening_balance', label: '期初余额' },
  { value: 'reconciliation', label: '对账' },
];

interface RuleForm {
  name: string;
  priority: number;
  enabled: boolean;
  any_trigger: boolean;
  stop_processing: boolean;
  triggers: RuleTrigger[];
  actions: RuleAction[];
}

interface RuleTemplate {
  id: string;
  title: string;
  description: string;
  triggers: RuleTrigger[];
  actions: RuleAction[];
}

const RULE_TEMPLATES: RuleTemplate[] = [
  {
    id: 'supermarket',
    title: '超市消费归类',
    description: '描述包含「超市」时自动归入「购物」分类。',
    triggers: [{ field: 'description', operator: 'contains', value: '超市' }],
    actions: [{ field: 'category_id', value: '购物' }],
  },
  {
    id: 'coffee',
    title: '咖啡奶茶归类',
    description: '描述包含「咖啡」时自动归入「餐饮」分类。',
    triggers: [{ field: 'description', operator: 'contains', value: '咖啡' }],
    actions: [{ field: 'category_id', value: '餐饮' }],
  },
  {
    id: 'salary',
    title: '工资收入归类',
    description: '描述包含「工资」时自动归入「工资」分类。',
    triggers: [{ field: 'description', operator: 'contains', value: '工资' }],
    actions: [{ field: 'category_id', value: '工资' }],
  },
  {
    id: 'rent',
    title: '房租归类与预算',
    description: '描述包含「房租」时归入「住房」分类并关联住房预算。',
    triggers: [{ field: 'description', operator: 'contains', value: '房租' }],
    actions: [
      { field: 'category_id', value: '住房' },
      { field: 'budget_id', value: '住房' },
    ],
  },
  {
    id: 'subscription',
    title: '订阅自动对账',
    description: '描述包含「订阅」时标记为已对账，并添加「订阅」标签。',
    triggers: [{ field: 'description', operator: 'contains', value: '订阅' }],
    actions: [
      { field: 'reconciled', value: 'true' },
      { field: 'add_tag', value: '订阅' },
    ],
  },
];

function emptyForm(): RuleForm {
  return {
    name: '',
    priority: 100,
    enabled: true,
    any_trigger: false,
    stop_processing: false,
    triggers: [{ field: 'description', operator: 'contains', value: '' }],
    actions: [{ field: 'category_id', value: '' }],
  };
}

function ruleTriggers(rule: Rule): RuleTrigger[] {
  if (rule.triggers && rule.triggers.length > 0) return rule.triggers;
  return rule.field ? [{ field: rule.field, operator: rule.operator, value: rule.value }] : [];
}

function ruleActions(rule: Rule): RuleAction[] {
  if (rule.actions && rule.actions.length > 0) return rule.actions;
  return rule.action_field ? [{ field: rule.action_field, value: rule.action_value }] : [];
}

function triggerText(trigger: RuleTrigger): string {
  const field = fieldLabels[trigger.field] ?? trigger.field;
  const op = operatorLabels[trigger.operator] ?? trigger.operator;
  if (trigger.operator === 'is_empty' || trigger.operator === 'is_not_empty') return `${field} ${op}`;
  return `${field} ${op} ${trigger.value}`;
}

function actionText(action: RuleAction): string {
  const field = fieldLabels[action.field] ?? action.field;
  if (action.field === 'stop_processing') return field;
  return `${field} = ${action.value}`;
}

function RuleValueControl({
  field,
  value,
  disabled,
  placeholder,
  categories,
  budgets,
  tags,
  accounts,
  onChange,
}: {
  field: string;
  value: string;
  disabled?: boolean;
  placeholder?: string;
  categories: Category[];
  budgets: BudgetUsage[];
  tags: Tag[];
  accounts: Account[];
  onChange: (value: string) => void;
}) {
  if (field === 'category_id') {
    return (
      <Select value={value} onChange={(e) => onChange(e.target.value)} disabled={disabled}>
        <option value="">选择分类</option>
        {categories.map((c) => (
          <option key={c.id} value={c.id}>
            {c.name}
          </option>
        ))}
      </Select>
    );
  }
  if (field === 'budget_id') {
    return (
      <Select value={value} onChange={(e) => onChange(e.target.value)} disabled={disabled}>
        <option value="">选择预算</option>
        {budgets.map((b) => (
          <option key={b.id} value={b.id}>
            {b.name}
          </option>
        ))}
      </Select>
    );
  }
  if (field === 'tag_id' || field === 'add_tag' || field === 'remove_tag' || field === 'tag_ids') {
    return (
      <Select value={value} onChange={(e) => onChange(e.target.value)} disabled={disabled}>
        <option value="">选择标签</option>
        {tags.map((t) => (
          <option key={t.id} value={t.id}>
            #{t.name}
          </option>
        ))}
      </Select>
    );
  }
  if (field === 'source_id' || field === 'target_id') {
    return (
      <Select value={value} onChange={(e) => onChange(e.target.value)} disabled={disabled}>
        <option value="">选择账户</option>
        {accounts.map((a) => (
          <option key={a.id} value={a.id}>
            {a.name}
          </option>
        ))}
      </Select>
    );
  }
  if (field === 'type') {
    return (
      <Select value={value} onChange={(e) => onChange(e.target.value)} disabled={disabled}>
        <option value="">选择类型</option>
        {txTypeOptions.map((option) => (
          <option key={option.value} value={option.value}>
            {option.label}
          </option>
        ))}
      </Select>
    );
  }
  if (field === 'cleared' || field === 'reconciled') {
    return (
      <Select value={value} onChange={(e) => onChange(e.target.value)} disabled={disabled}>
        <option value="">选择布尔值</option>
        <option value="true">true / 是</option>
        <option value="false">false / 否</option>
      </Select>
    );
  }
  return (
    <Input
      value={value}
      disabled={disabled}
      onChange={(e) => onChange(e.target.value)}
      placeholder={placeholder}
    />
  );
}

export function RulesPage() {
  const [rules, setRules] = useState<Rule[]>([]);
  const [categories, setCategories] = useState<Category[]>([]);
  const [budgets, setBudgets] = useState<BudgetUsage[]>([]);
  const [tags, setTags] = useState<Tag[]>([]);
  const [accounts, setAccounts] = useState<Account[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');

  const [formOpen, setFormOpen] = useState(false);
  const [editing, setEditing] = useState<Rule | null>(null);
  const [form, setForm] = useState<RuleForm>(emptyForm);
  const [formError, setFormError] = useState('');
  const [saving, setSaving] = useState(false);

  const [deleting, setDeleting] = useState<Rule | null>(null);
  const [deleteBusy, setDeleteBusy] = useState(false);
  const [deleteError, setDeleteError] = useState('');
  const [runningId, setRunningId] = useState('');
  const [dryRunning, setDryRunning] = useState('');
  const [preview, setPreview] = useState<{ result: RuleRunResult; rule: Rule | null } | null>(null);
  const [applyBusy, setApplyBusy] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const [ruleList, cats, budgetList, tagList, acc] = await Promise.all([
        api.rules(),
        api.categories(),
        api.budgets(),
        api.tags(),
        api.accounts(),
      ]);
      setRules(ruleList);
      setCategories(cats);
      setBudgets(budgetList);
      setTags(tagList);
      setAccounts(acc);
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  const categoryMap = useMemo(() => new Map(categories.map((c) => [c.id, c.name])), [categories]);
  const budgetMap = useMemo(() => new Map(budgets.map((b) => [b.id, b.name])), [budgets]);
  const tagMap = useMemo(() => new Map(tags.map((t) => [t.id, t.name])), [tags]);

  function openCreate() {
    setEditing(null);
    setForm(emptyForm());
    setFormError('');
    setFormOpen(true);
  }

  function resolveTemplateValue(field: string, raw: string): string {
    if (field === 'category_id') return categories.find((c) => c.name === raw)?.id ?? '';
    if (field === 'budget_id') return budgets.find((b) => b.name === raw)?.id ?? '';
    if (field === 'tag_id' || field === 'add_tag' || field === 'remove_tag') {
      return tags.find((t) => t.name === raw)?.id ?? '';
    }
    return raw;
  }

  function applyTemplate(template: RuleTemplate) {
    setEditing(null);
    setForm({
      name: template.title,
      priority: 100,
      enabled: true,
      any_trigger: false,
      stop_processing: false,
      triggers: template.triggers.map((t) => ({ ...t })),
      actions: template.actions.map((a) => ({
        ...a,
        value: resolveTemplateValue(a.field, a.value),
      })),
    });
    setFormError('');
    setFormOpen(true);
  }

  function openEdit(rule: Rule) {
    setEditing(rule);
    const triggers = ruleTriggers(rule);
    const actions = ruleActions(rule);
    setForm({
      name: rule.name,
      priority: rule.priority,
      enabled: rule.enabled,
      any_trigger: rule.any_trigger,
      stop_processing: rule.stop_processing,
      triggers: triggers.length > 0 ? triggers : [{ field: 'description', operator: 'contains', value: '' }],
      actions: actions.length > 0 ? actions : [{ field: 'category_id', value: '' }],
    });
    setFormError('');
    setFormOpen(true);
  }

  function updateTrigger(index: number, patch: Partial<RuleTrigger>) {
    setForm((prev) => ({
      ...prev,
      triggers: prev.triggers.map((t, i) => (i === index ? { ...t, ...patch } : t)),
    }));
  }

  function updateAction(index: number, patch: Partial<RuleAction>) {
    setForm((prev) => ({
      ...prev,
      actions: prev.actions.map((a, i) => (i === index ? { ...a, ...patch } : a)),
    }));
  }

  async function submitForm(event: FormEvent) {
    event.preventDefault();
    setFormError('');
    if (!form.name.trim()) {
      setFormError('请填写规则名称');
      return;
    }
    if (form.triggers.length === 0) {
      setFormError('至少需要一个触发条件');
      return;
    }
    if (form.actions.length === 0) {
      setFormError('至少需要一个动作');
      return;
    }
    const blankAction = form.actions.find(
      (action) => action.field !== 'stop_processing' && !action.value.trim(),
    );
    if (blankAction) {
      setFormError(`动作「${fieldLabels[blankAction.field] ?? blankAction.field}」还需要选择一个值`);
      return;
    }
    const payload = {
      name: form.name.trim(),
      enabled: form.enabled,
      priority: Number(form.priority) || 100,
      any_trigger: form.any_trigger,
      stop_processing: form.stop_processing,
      triggers: form.triggers.map((t) => ({ ...t, value: t.value.trim() })),
      actions: form.actions.map((a) => ({ ...a, value: a.value.trim() })),
    };
    setSaving(true);
    try {
      if (editing) {
        await api.updateRule(editing.id, payload);
        setNotice(`规则「${payload.name}」已更新`);
      } else {
        await api.createRule(payload);
        setNotice(`规则「${payload.name}」已创建`);
      }
      setFormOpen(false);
      await load();
    } catch (err) {
      setFormError(err instanceof ApiError ? err.message : errorMessage(err));
    } finally {
      setSaving(false);
    }
  }

  async function runRule(rule: Rule) {
    setRunningId(rule.id);
    setError('');
    try {
      const result = await api.runRules(rule.id);
      setNotice(`规则「${rule.name}」已执行：匹配 ${result.matched_groups} 组，更新 ${result.updated_lines} 行`);
      await load();
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setRunningId('');
    }
  }

  async function dryRun(rule: Rule | null) {
    setDryRunning(rule?.id ?? '__all__');
    setError('');
    try {
      const result = await api.runRules(rule?.id, true);
      setPreview({ result, rule });
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setDryRunning('');
    }
  }

  async function applyPreview() {
    if (!preview) return;
    setApplyBusy(true);
    setError('');
    try {
      const result = await api.runRules(preview.rule?.id);
      setNotice(
        preview.rule
          ? `规则「${preview.rule.name}」已执行：匹配 ${result.matched_groups} 组，更新 ${result.updated_lines} 行`
          : `全部规则已执行：匹配 ${result.matched_groups} 组，更新 ${result.updated_lines} 行`,
      );
      setPreview(null);
      await load();
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setApplyBusy(false);
    }
  }

  async function confirmDelete() {
    if (!deleting) return;
    setDeleteBusy(true);
    setDeleteError('');
    try {
      await api.deleteRule(deleting.id);
      setRules((prev) => prev.filter((r) => r.id !== deleting.id));
      setNotice(`规则「${deleting.name}」已删除`);
      setDeleting(null);
    } catch (err) {
      setDeleteError(errorMessage(err));
    } finally {
      setDeleteBusy(false);
    }
  }

  function describeChange(change: RuleChange): string[] {
    const parts: string[] = [];
    if (change.before_description !== change.after_description) {
      parts.push(`描述：${change.before_description || '（空）'} → ${change.after_description || '（空）'}`);
    }
    if (change.category_id) parts.push(`分类：${categoryMap.get(change.category_id) ?? change.category_id}`);
    if (change.budget_id) parts.push(`预算：${budgetMap.get(change.budget_id) ?? change.budget_id}`);
    if (change.tag_ids && change.tag_ids.length > 0) {
      parts.push(`标签：${change.tag_ids.map((id) => `#${tagMap.get(id) ?? id}`).join(' ')}`);
    }
    if (change.cleared) parts.push('已清算');
    return parts;
  }

  return (
    <div className="page">
      <PageHeader
        index="05"
        eyebrow="RULES / 规则"
        title="规则引擎"
        description="用条件与动作自动整理交易：匹配描述、金额或账户后自动设置分类、预算、标签与对账状态。"
        actions={
          <>
            <Button
              variant="secondary"
              loading={dryRunning === '__all__'}
              onClick={() => void dryRun(null)}
            >
              试运行全部
            </Button>
            <Button onClick={openCreate}>
              <span className="btn__plus">+</span> 新建规则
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

      <section className="template-strip reveal" style={{ animationDelay: '60ms' }}>
        <div className="template-strip__head">
          <span className="eyebrow">TEMPLATES / 快速模板</span>
          <span className="cell-sub">点击模板预填规则，再按自己的分类与标签调整</span>
        </div>
        <div className="template-grid">
          {RULE_TEMPLATES.map((template) => (
            <button
              type="button"
              key={template.id}
              className="template-card"
              onClick={() => applyTemplate(template)}
            >
              <strong>{template.title}</strong>
              <span>{template.description}</span>
            </button>
          ))}
        </div>
      </section>

      <section className="sheet reveal" style={{ animationDelay: '100ms' }}>
        {loading ? (
          <LoadingRows rows={5} />
        ) : rules.length === 0 ? (
          <EmptyState
            title="还没有规则"
            description="例如：描述包含「超市」时自动归类为餐饮分类。可以从上方模板开始，或直接新建规则。"
            action={
              <Button onClick={openCreate}>
                <span className="btn__plus">+</span> 新建规则
              </Button>
            }
          />
        ) : (
          <div className="table-wrap">
            <table className="ledger-table">
              <thead>
                <tr>
                  <th>规则</th>
                  <th>触发条件</th>
                  <th>执行动作</th>
                  <th className="num">优先级</th>
                  <th>状态</th>
                  <th className="actions-col">操作</th>
                </tr>
              </thead>
              <tbody>
                {rules.map((rule, idx) => {
                  const triggers = ruleTriggers(rule);
                  const actions = ruleActions(rule);
                  return (
                    <tr key={rule.id} className="row-in" style={{ animationDelay: `${idx * 28}ms` }}>
                      <td>
                        <span className="cell-strong">{rule.name}</span>
                        <span className="cell-sub">
                          {rule.any_trigger ? '任一条件匹配' : '全部条件匹配'}
                          {rule.stop_processing ? ' · 停止后续规则' : ''}
                        </span>
                      </td>
                      <td>
                        <div className="tag-list">
                          {triggers.map((t, i) => (
                            <span className="badge" key={i}>
                              {triggerText(t)}
                            </span>
                          ))}
                        </div>
                      </td>
                      <td>
                        <div className="tag-list">
                          {actions.map((a, i) => (
                            <span className="badge badge--tx-transfer" key={i}>
                              {actionText(a)}
                            </span>
                          ))}
                        </div>
                      </td>
                      <td className="num mono">{rule.priority}</td>
                      <td>
                        <span className={`badge${rule.enabled ? ' badge--asset' : ''}`}>
                          {rule.enabled ? '已启用' : '已停用'}
                        </span>
                      </td>
                      <td className="actions-col">
                        <div className="row-actions">
                          <button
                            className="text-btn"
                            disabled={dryRunning === rule.id}
                            onClick={() => void dryRun(rule)}
                          >
                            {dryRunning === rule.id ? '试运行…' : '试运行'}
                          </button>
                          <button
                            className="text-btn"
                            disabled={runningId === rule.id}
                            onClick={() => void runRule(rule)}
                          >
                            {runningId === rule.id ? '执行中…' : '执行'}
                          </button>
                          <button className="text-btn" onClick={() => openEdit(rule)}>
                            编辑
                          </button>
                          <button
                            className="text-btn text-btn--danger"
                            onClick={() => {
                              setDeleting(rule);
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
        eyebrow={editing ? 'EDIT RULE' : 'NEW RULE'}
        title={editing ? `编辑规则 · ${editing.name}` : '新建规则'}
        size="lg"
        footer={
          <>
            <Button variant="quiet" type="button" onClick={() => setFormOpen(false)}>
              取消
            </Button>
            <Button type="submit" form="rule-form" loading={saving}>
              {editing ? '保存修改' : '创建规则'}
            </Button>
          </>
        }
      >
        <form id="rule-form" className="form-grid" onSubmit={submitForm}>
          {formError ? <Notice tone="error">{formError}</Notice> : null}
          <Field label="规则名称" className="span-2">
            <Input
              value={form.name}
              onChange={(e) => setForm({ ...form, name: e.target.value })}
              placeholder="例如：超市消费自动归类"
              autoFocus
            />
          </Field>
          <Field label="优先级">
            <Input
              type="number"
              value={form.priority}
              onChange={(e) => setForm({ ...form, priority: Number(e.target.value) })}
            />
          </Field>
          <div className="check-group">
            <label className="check">
              <input
                type="checkbox"
                checked={form.enabled}
                onChange={(e) => setForm({ ...form, enabled: e.target.checked })}
              />
              <span>启用</span>
            </label>
            <label className="check">
              <input
                type="checkbox"
                checked={form.any_trigger}
                onChange={(e) => setForm({ ...form, any_trigger: e.target.checked })}
              />
              <span>任一条件匹配</span>
            </label>
            <label className="check">
              <input
                type="checkbox"
                checked={form.stop_processing}
                onChange={(e) => setForm({ ...form, stop_processing: e.target.checked })}
              />
              <span>命中后停止后续规则</span>
            </label>
          </div>

          <div className="span-2 rule-builder">
            <div className="rule-builder__head">
              <span className="field__label">触发条件</span>
              <button
                type="button"
                className="mini-btn"
                onClick={() =>
                  setForm((prev) => ({
                    ...prev,
                    triggers: [...prev.triggers, { field: 'description', operator: 'contains', value: '' }],
                  }))
                }
              >
                + 添加条件
              </button>
            </div>
            {form.triggers.map((trigger, index) => (
              <div className="rule-row" key={index}>
                <Select
                  value={trigger.field}
                  onChange={(e) => updateTrigger(index, { field: e.target.value, value: '' })}
                >
                  {FIELDS.map((field) => (
                    <option key={field} value={field}>
                      {fieldLabels[field] ?? field}
                    </option>
                  ))}
                </Select>
                <Select value={trigger.operator} onChange={(e) => updateTrigger(index, { operator: e.target.value })}>
                  {OPERATORS.map((op) => (
                    <option key={op} value={op}>
                      {operatorLabels[op] ?? op}
                    </option>
                  ))}
                </Select>
                <RuleValueControl
                  field={trigger.field}
                  value={trigger.value}
                  disabled={trigger.operator === 'is_empty' || trigger.operator === 'is_not_empty'}
                  placeholder="比较值"
                  categories={categories}
                  budgets={budgets}
                  tags={tags}
                  accounts={accounts}
                  onChange={(value) => updateTrigger(index, { value })}
                />
                <button
                  type="button"
                  className="text-btn text-btn--danger"
                  disabled={form.triggers.length <= 1}
                  onClick={() =>
                    setForm((prev) => ({ ...prev, triggers: prev.triggers.filter((_, i) => i !== index) }))
                  }
                >
                  移除
                </button>
              </div>
            ))}
          </div>

          <div className="span-2 rule-builder">
            <div className="rule-builder__head">
              <span className="field__label">执行动作</span>
              <button
                type="button"
                className="mini-btn"
                onClick={() =>
                  setForm((prev) => ({
                    ...prev,
                    actions: [...prev.actions, { field: 'category_id', value: '' }],
                  }))
                }
              >
                + 添加动作
              </button>
            </div>
            {form.actions.map((action, index) => (
              <div className="rule-row rule-row--action" key={index}>
                <Select
                  value={action.field}
                  onChange={(e) => updateAction(index, { field: e.target.value, value: '' })}
                >
                  {ACTION_FIELDS.map((field) => (
                    <option key={field} value={field}>
                      {fieldLabels[field] ?? field}
                    </option>
                  ))}
                </Select>
                <RuleValueControl
                  field={action.field}
                  value={action.value}
                  disabled={action.field === 'stop_processing'}
                  placeholder={action.field === 'cleared' || action.field === 'reconciled' ? 'true / false' : '动作值'}
                  categories={categories}
                  budgets={budgets}
                  tags={tags}
                  accounts={accounts}
                  onChange={(value) => updateAction(index, { value })}
                />
                <button
                  type="button"
                  className="text-btn text-btn--danger"
                  disabled={form.actions.length <= 1}
                  onClick={() =>
                    setForm((prev) => ({ ...prev, actions: prev.actions.filter((_, i) => i !== index) }))
                  }
                >
                  移除
                </button>
              </div>
            ))}
          </div>
        </form>
      </Modal>

      <Modal
        open={Boolean(preview)}
        onClose={() => setPreview(null)}
        eyebrow="DRY RUN / 试运行预览"
        title={preview?.rule ? `试运行 · ${preview.rule.name}` : '试运行全部规则'}
        size="lg"
        footer={
          <>
            <Button variant="quiet" type="button" onClick={() => setPreview(null)}>
              关闭
            </Button>
            {preview && preview.result.matched_groups > 0 ? (
              <Button loading={applyBusy} onClick={() => void applyPreview()}>
                {preview.rule ? '正式执行' : '执行全部'}
              </Button>
            ) : null}
          </>
        }
      >
        {preview ? (
          <div className="dryrun">
            <div className="dryrun__stats">
              <div>
                <span className="eyebrow">MATCHED</span>
                <strong>{preview.result.matched_groups}</strong>
                <small>匹配交易组</small>
              </div>
              <div>
                <span className="eyebrow">WILL UPDATE</span>
                <strong>{preview.result.updated_groups}</strong>
                <small>预计修改交易组</small>
              </div>
              <div>
                <span className="eyebrow">JOURNAL LINES</span>
                <strong>{preview.result.updated_lines}</strong>
                <small>预计修改分录行</small>
              </div>
            </div>
            {preview.result.matched_groups === 0 ? (
              <p className="cat-panel__empty">没有交易匹配这些条件，未产生任何修改。</p>
            ) : (
              <div className="dryrun__changes">
                {(preview.result.changes ?? []).map((change) => {
                  const parts = describeChange(change);
                  return (
                    <div className="dryrun__change" key={change.group_id}>
                      <span className="mono small">{change.group_id.slice(0, 8)}</span>
                      <div className="dryrun__change-body">
                        <strong>{change.after_description || change.before_description || '（无描述）'}</strong>
                        {parts.length > 0 ? (
                          <span>{parts.join(' · ')}</span>
                        ) : (
                          <span className="cell-sub">无可见字段变化</span>
                        )}
                      </div>
                    </div>
                  );
                })}
              </div>
            )}
            <p className="cell-sub">试运行不会写入数据库；确认预览后再点击“正式执行”。</p>
          </div>
        ) : null}
      </Modal>

      <Modal
        open={Boolean(deleting)}
        onClose={() => setDeleting(null)}
        eyebrow="DELETE RULE"
        title="删除规则"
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
        <p className="confirm-text">确定删除规则「{deleting?.name}」吗？已经应用到交易的修改不会被撤销。</p>
      </Modal>
    </div>
  );
}
