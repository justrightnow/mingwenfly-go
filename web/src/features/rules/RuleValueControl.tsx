import type { Account, BudgetUsage, Category, Tag } from '../../api';
import { Input, Select } from '../../components/ui';
import { txTypeOptions } from './model';

export function RuleValueControl({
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

