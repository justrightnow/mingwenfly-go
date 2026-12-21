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
  recurrence_id?: string;
  created_at: string;
  updated_at?: string;
}

export interface Category {
  id: string;
  name: string;
}

export interface Summary {
  account_count: number;
  transaction_count: number;
  journal_lines: number;
  income: string;
  expense: string;
  net: string;
  net_worth: string;
  display_currency?: string;
}

export type MonthlyReport = Record<string, { income: string; expense: string; net: string }>;

export interface CategoryReport {
  income_by_category: Record<string, string>;
  expense_by_category: Record<string, string>;
}

export interface MetaTypes {
  account_types: AccountType[];
  transaction_types: TransactionType[];
}

export interface TransactionFilters {
  account_id?: string;
  type?: string;
  category_id?: string;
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
  notes?: string;
  cleared?: boolean;
  external_id?: string;
}

export class ApiError extends Error {
  status: number;
  constructor(status: number, message: string) {
    super(message);
    this.status = status;
    this.name = 'ApiError';
  }
}

const TOKEN_KEY = 'mingwenfly.token';
export const UNAUTHORIZED_EVENT = 'mingwenfly:unauthorized';

export function getToken(): string {
  return localStorage.getItem(TOKEN_KEY) ?? '';
}

export function setToken(token: string | null) {
  if (token) {
    localStorage.setItem(TOKEN_KEY, token);
  } else {
    localStorage.removeItem(TOKEN_KEY);
  }
}

function buildQuery(params: Record<string, string | number | undefined>): string {
  const search = new URLSearchParams();
  for (const [key, value] of Object.entries(params)) {
    if (value !== undefined && value !== '' && value !== null) {
      search.set(key, String(value));
    }
  }
  const raw = search.toString();
  return raw ? `?${raw}` : '';
}

async function request<T>(path: string, options: RequestInit = {}): Promise<T> {
  const headers = new Headers(options.headers);
  const token = getToken();
  if (token) headers.set('Authorization', `Bearer ${token}`);
  if (options.body && !(options.body instanceof FormData) && !headers.has('Content-Type')) {
    headers.set('Content-Type', 'application/json');
  }

  let res: Response;
  try {
    res = await fetch(`/api/v1${path}`, { ...options, headers });
  } catch {
    throw new ApiError(0, '无法连接服务器，请确认后端服务已启动');
  }

  if (res.status === 401 && !path.startsWith('/auth/login')) {
    window.dispatchEvent(new Event(UNAUTHORIZED_EVENT));
  }

  const text = await res.text();
  let data: unknown = null;
  if (text) {
    try {
      data = JSON.parse(text);
    } catch {
      data = text;
    }
  }

  if (!res.ok) {
    const message =
      data && typeof data === 'object' && 'error' in data && typeof (data as { error: unknown }).error === 'string'
        ? (data as { error: string }).error
        : `请求失败 (${res.status})`;
    throw new ApiError(res.status, message);
  }
  return data as T;
}

// Go marshals nil slices as JSON null; normalize list endpoints to arrays.
async function list<T>(path: string): Promise<T[]> {
  const data = await request<T[] | null>(path);
  return Array.isArray(data) ? data : [];
}

export const api = {
  probe: () => request<Account[]>('/accounts'),

  login: (email: string, password: string, code?: string) =>
    request<{ token: string; token_type: string; role: string }>('/auth/login', {
      method: 'POST',
      body: JSON.stringify({ email, password, ...(code ? { code } : {}) }),
    }),

  register: (email: string, password: string) =>
    request<{ email: string; role: string }>('/auth/register', {
      method: 'POST',
      body: JSON.stringify({ email, password }),
    }),

  metaTypes: () => request<MetaTypes>('/meta/types'),

  accounts: () => list<Account>('/accounts'),
  createAccount: (input: Partial<Account>) =>
    request<Account>('/accounts', { method: 'POST', body: JSON.stringify(input) }),
  updateAccount: (id: string, input: Partial<Account>) =>
    request<Account>(`/accounts/${id}`, { method: 'PUT', body: JSON.stringify(input) }),
  deleteAccount: (id: string) => request<void>(`/accounts/${id}`, { method: 'DELETE' }),
  adjustBalance: (id: string, amount: string) =>
    request<Account>(`/accounts/${id}/balance`, { method: 'POST', body: JSON.stringify({ amount }) }),

  transactions: (filters: TransactionFilters = {}) =>
    list<Transaction>(`/transactions${buildQuery({ ...filters })}`),
  deletedTransactions: () => list<Transaction>('/transactions/deleted'),
  createTransaction: async (input: TransactionInput) => {
    const data = await request<Transaction[] | null>('/transactions', {
      method: 'POST',
      body: JSON.stringify(input),
    });
    return Array.isArray(data) ? data : [];
  },
  deleteTransaction: (id: string) => request<void>(`/transactions/${id}`, { method: 'DELETE' }),
  restoreTransaction: (id: string) => request<void>(`/transactions/${id}/restore`, { method: 'POST' }),

  categories: () => list<Category>('/categories'),
  createCategory: (name: string) =>
    request<Category>('/categories', { method: 'POST', body: JSON.stringify({ name }) }),

  summary: (currency?: string) =>
    request<Summary>(`/reports/summary${buildQuery({ currency })}`),
  categoryReport: () => request<CategoryReport>('/reports/categories'),
  monthlyReport: () => request<MonthlyReport>('/reports/monthly'),
};
