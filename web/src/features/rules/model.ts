import type { Rule, RuleAction, RuleTrigger } from '../../api';

export const txTypeOptions = [
  { value: 'withdrawal', label: '支出' },
  { value: 'deposit', label: '收入' },
  { value: 'transfer', label: '转账' },
  { value: 'opening_balance', label: '期初余额' },
  { value: 'reconciliation', label: '对账' },
];

export interface RuleForm {
  name: string;
  priority: number;
  enabled: boolean;
  any_trigger: boolean;
  stop_processing: boolean;
  triggers: RuleTrigger[];
  actions: RuleAction[];
}

export interface RuleTemplate {
  id: string;
  title: string;
  description: string;
  triggers: RuleTrigger[];
  actions: RuleAction[];
}

export const RULE_TEMPLATES: RuleTemplate[] = [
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

export function emptyForm(): RuleForm {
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

export function ruleTriggers(rule: Rule): RuleTrigger[] {
  return rule.triggers ?? [];
}

export function ruleActions(rule: Rule): RuleAction[] {
  return rule.actions ?? [];
}

export function triggerText(
  trigger: RuleTrigger,
  fieldLabels: Record<string, string>,
  operatorLabels: Record<string, string>,
): string {
  const field = fieldLabels[trigger.field] ?? trigger.field;
  const op = operatorLabels[trigger.operator] ?? trigger.operator;
  if (trigger.operator === 'is_empty' || trigger.operator === 'is_not_empty') return `${field} ${op}`;
  return `${field} ${op} ${trigger.value}`;
}

export function actionText(action: RuleAction, fieldLabels: Record<string, string>): string {
  const field = fieldLabels[action.field] ?? action.field;
  if (action.field === 'stop_processing') return field;
  return `${field} = ${action.value}`;
}

