import type { AccountType, TransactionType } from './api';

export const accountTypeLabels: Record<AccountType, string> = {
  asset: '资产',
  cash: '现金',
  expense: '支出',
  revenue: '收入',
  liability: '负债',
  debt: '债务',
  loan: '贷款',
  mortgage: '房贷',
  credit_card: '信用卡',
};

export const transactionTypeLabels: Record<TransactionType, string> = {
  withdrawal: '支出',
  deposit: '收入',
  transfer: '转账',
  opening_balance: '期初余额',
  reconciliation: '对账',
};

export const accountTypeOrder: AccountType[] = ['asset', 'cash', 'liability', 'debt', 'loan', 'mortgage', 'credit_card', 'expense', 'revenue'];

export function formatMoney(amount: string | number, currency: string, opts: { sign?: boolean } = {}): string {
  const value = typeof amount === 'string' ? Number(amount) : amount;
  if (Number.isNaN(value)) return `${amount} ${currency}`;
  let formatted: string;
  try {
    formatted = new Intl.NumberFormat('zh-CN', {
      style: 'currency',
      currency,
      minimumFractionDigits: 2,
      maximumFractionDigits: 2,
    }).format(Math.abs(value));
  } catch {
    formatted = `${Math.abs(value).toFixed(2)} ${currency}`;
  }
  if (value < 0) return `-${formatted}`;
  if (opts.sign && value > 0) return `+${formatted}`;
  return formatted;
}

export function formatNumber(amount: string | number): string {
  const value = typeof amount === 'string' ? Number(amount) : amount;
  if (Number.isNaN(value)) return String(amount);
  return new Intl.NumberFormat('zh-CN', { minimumFractionDigits: 2, maximumFractionDigits: 2 }).format(value);
}

export function formatDate(iso: string): string {
  if (!iso) return '—';
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return iso;
  return new Intl.DateTimeFormat('zh-CN', { year: 'numeric', month: '2-digit', day: '2-digit' }).format(date);
}

export function formatDateTime(iso: string): string {
  if (!iso) return '—';
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return iso;
  return new Intl.DateTimeFormat('zh-CN', {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  }).format(date);
}

export function toDateInput(date: Date): string {
  const y = date.getFullYear();
  const m = String(date.getMonth() + 1).padStart(2, '0');
  const d = String(date.getDate()).padStart(2, '0');
  return `${y}-${m}-${d}`;
}

export function monthLabel(month: string): string {
  const [year, m] = month.split('-');
  if (!year || !m) return month;
  return `${year.slice(2)}/${m}`;
}

export function signedAmount(type: TransactionType, amount: string): number {
  const value = Number(amount);
  if (type === 'deposit' || type === 'opening_balance') return value;
  if (type === 'withdrawal' || type === 'reconciliation') return -value;
  return value;
}

// The API stores deposit/opening_balance with the receiving account in
// source_id, while withdrawal/transfer put the paying account there. Normalize
// to the intuitive flow: from = balance decreases, to = balance increases.
export function flowAccounts(tx: {
  type: TransactionType;
  source_id: string;
  target_id: string;
}): { from: string; to: string } {
  if (tx.type === 'deposit' || tx.type === 'opening_balance') {
    return { from: tx.target_id, to: tx.source_id };
  }
  return { from: tx.source_id, to: tx.target_id };
}

export function errorMessage(err: unknown): string {
  if (err instanceof Error) return err.message;
  return '发生未知错误';
}
