export interface Budget {
  id: string;
  name: string;
  amount: string;
  currency: string;
  start_date: string;
  end_date: string;
  active: boolean;
  notes?: string;
  auto_budget_type?: string;
  auto_budget_amount?: string;
  auto_budget_period?: string;
}

export interface BudgetUsage extends Budget {
  spent: string;
  remaining: string;
  percent: number;
  transaction_count: number;
  over_budget: boolean;
}

export interface BudgetInput {
  name: string;
  amount: string;
  currency: string;
  start_date: string;
  end_date: string;
  active?: boolean;
  notes?: string;
  auto_budget_type?: string;
  auto_budget_amount?: string;
  auto_budget_period?: string;
}

export interface AvailableBudget {
  currency: string;
  available: string;
  spent: string;
  remaining: string;
  percent: number;
  over_budget: boolean;
  budget_count: number;
  date_from?: string;
  date_to?: string;
}
