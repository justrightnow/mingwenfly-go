export type AccountType = 'asset' | 'cash' | 'expense' | 'revenue' | 'liability' | 'debt' | 'loan' | 'mortgage' | 'credit_card';

export type TransactionType = 'withdrawal' | 'deposit' | 'transfer' | 'opening_balance' | 'reconciliation';

export interface Account {
  id: string;
  name: string;
  type: AccountType;
  currency: string;
  initial_balance: string;
  balance: string;
  include_net_worth: boolean;
  active: boolean;
  created_at: string;
}

export interface Money {
  amount: string;
  currency: string;
}

export interface Transaction {
  id: string;
  group_id: string;
  type: TransactionType;
  source_id: string;
  target_id: string;
  amount: Money;
  description: string;
  date: string;
  category_id?: string;
  tag_ids?: string[];
  budget_id?: string;
  external_id?: string;
  notes?: string;
  piggy_bank_id?: string;
  cleared: boolean;
  reconciled?: boolean;
  recurrence_id?: string;
  created_at: string;
  updated_at?: string;
}

export interface Category {
  id: string;
  name: string;
}

export interface Tag {
  id: string;
  name: string;
}

export interface TransactionFilters {
  account_id?: string;
  type?: string;
  category_id?: string;
  tag_id?: string;
  budget_id?: string;
  date_from?: string;
  date_to?: string;
  limit?: number;
}

export interface TransactionInput {
  type: TransactionType;
  source_id: string;
  target_id: string;
  amount: string;
  currency: string;
  description?: string;
  date?: string;
  category_id?: string;
  budget_id?: string;
  tag_ids?: string[];
  notes?: string;
  cleared?: boolean;
  reconciled?: boolean;
  external_id?: string;
}

export interface TransactionUpdateInput {
  description?: string;
  category_id?: string;
  budget_id?: string;
  notes?: string;
  cleared?: boolean;
  reconciled?: boolean;
  tag_ids?: string[];
}
