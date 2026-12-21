import { useCallback, useEffect, useState, type FormEvent } from 'react';
import { api, ApiError, type Rule, type RuleAction, type RuleTrigger } from '../api';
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

interface RuleForm {
  name: string;
  priority: number;
  enabled: boolean;
  any_trigger: boolean;
  stop_processing: boolean;
  triggers: RuleTrigger[];
  actions: RuleAction[];
}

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

export function RulesPage() {
  const [rules, setRules] = useState<Rule[]>([]);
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

  const load = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      setRules(await api.rules());
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  function openCreate() {
    setEditing(null);
    setForm(emptyForm());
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

  return (
    <div className="page">
      <PageHeader
        index="05"
        eyebrow="RULES / 规则"
        title="规则引擎"
        description="用条件与动作自动整理交易：匹配描述、金额或账户后自动设置分类、预算、标签与对账状态。"
        actions={
          <Button onClick={openCreate}>
            <span className="btn__plus">+</span> 新建规则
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

      <section className="sheet reveal" style={{ animationDelay: '100ms' }}>
        {loading ? (
          <LoadingRows rows={5} />
        ) : rules.length === 0 ? (
          <EmptyState
            title="还没有规则"
            description="例如：描述包含「超市」时自动归类为餐饮分类。"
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
                <Select value={trigger.field} onChange={(e) => updateTrigger(index, { field: e.target.value })}>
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
                <Input
                  value={trigger.value}
                  disabled={trigger.operator === 'is_empty' || trigger.operator === 'is_not_empty'}
                  onChange={(e) => updateTrigger(index, { value: e.target.value })}
                  placeholder="比较值"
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
                <Select value={action.field} onChange={(e) => updateAction(index, { field: e.target.value })}>
                  {ACTION_FIELDS.map((field) => (
                    <option key={field} value={field}>
                      {fieldLabels[field] ?? field}
                    </option>
                  ))}
                </Select>
                <Input
                  value={action.value}
                  disabled={action.field === 'stop_processing'}
                  onChange={(e) => updateAction(index, { value: e.target.value })}
                  placeholder={action.field === 'cleared' || action.field === 'reconciled' ? 'true / false' : '动作值'}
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
