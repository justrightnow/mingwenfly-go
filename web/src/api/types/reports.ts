import type { BudgetUsage } from './budgets';

export interface Summary {
  account_count: number;
  transaction_count: number;
  journal_lines: number;
  income: string;
  expense: string;
  net: string;
  net_worth: string;
  display_currency?: string;
  date_from?: string;
  date_to?: string;
}

export type MonthlyReport = Record<string, { income: string; expense: string; net: string }>;

export interface CategoryReport {
  income_by_category: Record<string, string>;
  expense_by_category: Record<string, string>;
}

export interface ReportRange {
  date_from?: string;
  date_to?: string;
}

export interface AccountReportRow {
  account_id: string;
  name: string;
  type: string;
  currency: string;
  balance: string;
  inflow: string;
  outflow: string;
  net_change: string;
}

export interface AccountReport {
  accounts: AccountReportRow[];
  date_from?: string;
  date_to?: string;
}

export interface TagReport {
  income_by_tag: Record<string, string>;
  expense_by_tag: Record<string, string>;
  tag_names: Record<string, string>;
  date_from?: string;
  date_to?: string;
}

export interface BudgetReport {
  budgets: BudgetUsage[];
  date_from?: string;
  date_to?: string;
}

export interface NetWorthPoint {
  date: string;
  net_worth: string;
}

export interface NetWorthReport {
  current_net_worth: string;
  interval: string;
  points: NetWorthPoint[];
  date_from?: string;
  date_to?: string;
}
