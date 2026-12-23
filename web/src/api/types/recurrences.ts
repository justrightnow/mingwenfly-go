import type { TransactionType } from './core';

export interface Recurrence {
  id: string;
  name: string;
  type: TransactionType;
  source_id: string;
  target_id: string;
  amount: string;
  currency: string;
  description: string;
  category_id?: string;
  start_date: string;
  interval_days: number;
  next_date: string;
  active: boolean;
  repeat_type: string;
  repeat_every: number;
  repeat_until?: string;
  remaining_repetitions: number;
}

export interface RecurrenceInput {
  name: string;
  type: TransactionType;
  source_id: string;
  target_id: string;
  amount: string;
  currency: string;
  description?: string;
  category_id?: string;
  start_date?: string;
  next_date?: string;
  repeat_type: string;
  repeat_every: number;
  repeat_until?: string;
  remaining_repetitions?: number;
  active?: boolean;
}
