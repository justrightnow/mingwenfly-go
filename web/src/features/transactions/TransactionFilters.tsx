import type { Account, Category, Tag } from '../../api';
import { transactionTypeLabels } from '../../format';
import { Button, Input, Select } from '../../components/ui';
import { type TxFilters, txTypes } from './model';

interface Props {
  filters: TxFilters;
  onChange: (filters: TxFilters) => void;
  onClear: () => void;
  hasFilters: boolean;
  accounts: Account[];
  categories: Category[];
  tags: Tag[];
}

export function TransactionFilters({ filters, onChange, onClear, hasFilters, accounts, categories, tags }: Props) {
  return (
    <section className="filters reveal" style={{ animationDelay: '140ms' }}>
      <div className="filters__search">
        <Input
          value={filters.search}
          onChange={(e) => onChange({ ...filters, search: e.target.value })}
          placeholder="搜索描述、备注、金额或账户…"
          aria-label="搜索交易"
        />
      </div>
      <Select
        value={filters.accountId}
        onChange={(e) => onChange({ ...filters, accountId: e.target.value })}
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
        onChange={(e) => onChange({ ...filters, type: e.target.value })}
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
        onChange={(e) => onChange({ ...filters, categoryId: e.target.value })}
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
        onChange={(e) => onChange({ ...filters, tagId: e.target.value })}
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
        onChange={(e) => onChange({ ...filters, dateFrom: e.target.value })}
        aria-label="开始日期"
      />
      <span className="filters__dash">—</span>
      <Input
        type="date"
        value={filters.dateTo}
        onChange={(e) => onChange({ ...filters, dateTo: e.target.value })}
        aria-label="结束日期"
      />
      {hasFilters ? (
        <Button variant="quiet" type="button" onClick={onClear}>
          清除
        </Button>
      ) : null}
    </section>
  );
}
