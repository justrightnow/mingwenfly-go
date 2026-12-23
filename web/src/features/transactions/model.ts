import type { Transaction, TransactionType } from '../../api';

export interface TxGroup {
  id: string;
  primary: Transaction;
  lines: Transaction[];
}

export function groupTransactions(list: Transaction[]): TxGroup[] {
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

export interface TxForm {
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

export interface TxEditForm {
  description: string;
  category_id: string;
  budget_id: string;
  tag_ids: string[];
  notes: string;
  cleared: boolean;
  reconciled: boolean;
}

export const txTypes: TransactionType[] = ['withdrawal', 'deposit', 'transfer', 'opening_balance', 'reconciliation'];

export const typeHints: Record<TransactionType, string> = {
  withdrawal: '资金从付款账户流出，记入支出账户',
  deposit: '收入从收入账户流出，进入你的资金账户',
  transfer: '在两个资金账户之间划转',
  opening_balance: '记录账户的期初余额',
  reconciliation: '将账户余额对账到实际金额',
};

export const fromLabels: Record<TransactionType, string> = {
  withdrawal: '付款账户（余额减少）',
  deposit: '收入来源账户（余额减少）',
  transfer: '转出账户（余额减少）',
  opening_balance: '对方账户（余额减少）',
  reconciliation: '付款账户（余额减少）',
};

export const toLabels: Record<TransactionType, string> = {
  withdrawal: '支出账户（余额增加）',
  deposit: '入账账户（余额增加）',
  transfer: '转入账户（余额增加）',
  opening_balance: '入账账户（余额增加）',
  reconciliation: '入账账户（余额增加）',
};

export interface TxFilters {
  accountId: string;
  type: string;
  categoryId: string;
  tagId: string;
  dateFrom: string;
  dateTo: string;
  search: string;
}

export const emptyTxFilters: TxFilters = {
  accountId: '',
  type: '',
  categoryId: '',
  tagId: '',
  dateFrom: '',
  dateTo: '',
  search: '',
};
