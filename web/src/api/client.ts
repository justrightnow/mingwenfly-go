import type {
  Account,
  Transaction,
  ImportPreview,
  ImportBatch,
  ImportOptions,
  MailOAuthProvider,
  MailOAuthProviders,
  MailOAuthConfigInput,
  MailOAuthDisconnectResult,
  MailAccount,
  MailMessage,
  MailSyncResult,
  MailAccountInput,
  MailAttachmentOptions,
  Category,
  Tag,
  Summary,
  MonthlyReport,
  CategoryReport,
  ReportRange,
  AccountReport,
  TagReport,
  BudgetReport,
  NetWorthReport,
  Budget,
  BudgetUsage,
  BudgetInput,
  AvailableBudget,
  Rule,
  RuleInput,
  RuleSchema,
  RuleRunResult,
  Recurrence,
  RecurrenceInput,
  Webhook,
  WebhookInput,
  WebhookDelivery,
  Notification,
  TransactionFilters,
  TransactionInput,
  TransactionUpdateInput,
} from './types';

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

export const NOTIFICATIONS_CHANGED_EVENT = 'mingwenfly:notifications-changed';

export function notifyNotificationsChanged() {
  window.dispatchEvent(new Event(NOTIFICATIONS_CHANGED_EVENT));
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
  updateTransaction: (id: string, input: TransactionUpdateInput) =>
    request<Transaction>(`/transactions/${id}`, { method: 'PUT', body: JSON.stringify(input) }),
  reconcileTransaction: (id: string, input: { reconciled?: boolean; cleared?: boolean } = {}) =>
    request<Transaction>(`/transactions/${id}/reconcile`, { method: 'POST', body: JSON.stringify(input) }),
  deleteTransaction: (id: string) => request<void>(`/transactions/${id}`, { method: 'DELETE' }),
  restoreTransaction: (id: string) => request<void>(`/transactions/${id}/restore`, { method: 'POST' }),

  previewImport: (file: File, options: ImportOptions = {}) => {
    const form = new FormData();
    form.append('file', file);
    if (options.mapping) form.append('mapping', JSON.stringify(options.mapping));
    if (options.defaults) form.append('defaults', JSON.stringify(options.defaults));
    if (options.typeDefaults) form.append('type_defaults', JSON.stringify(options.typeDefaults));
    return request<ImportPreview>(`/imports/preview${buildQuery({ limit: options.limit })}`, {
      method: 'POST',
      body: form,
    });
  },
  commitImport: (file: File, options: ImportOptions = {}) => {
    const form = new FormData();
    form.append('file', file);
    if (options.mapping) form.append('mapping', JSON.stringify(options.mapping));
    if (options.defaults) form.append('defaults', JSON.stringify(options.defaults));
    if (options.typeDefaults) form.append('type_defaults', JSON.stringify(options.typeDefaults));
    if (options.skipRows && options.skipRows.length > 0) form.append('skip_rows', JSON.stringify(options.skipRows));
    if (options.skipSuspected) form.append('skip_suspected', 'true');
    if (options.allowDuplicates) form.append('allow_duplicates', 'true');
    return request<ImportBatch>('/imports', { method: 'POST', body: form });
  },
  imports: (limit?: number) => list<ImportBatch>(`/imports${buildQuery({ limit })}`),
  importBatch: (id: string) => request<ImportBatch>(`/imports/${id}`),
  rollbackImport: (id: string) => request<ImportBatch>(`/imports/${id}/rollback`, { method: 'POST' }),
  mailAccounts: () => list<MailAccount>('/mail/accounts'),
  createMailAccount: (input: MailAccountInput) =>
    request<MailAccount>('/mail/accounts', { method: 'POST', body: JSON.stringify(input) }),
  updateMailAccount: (id: string, input: MailAccountInput) =>
    request<MailAccount>(`/mail/accounts/${id}`, { method: 'PUT', body: JSON.stringify(input) }),
  deleteMailAccount: (id: string) => request<void>(`/mail/accounts/${id}`, { method: 'DELETE' }),
  syncMailAccount: (id: string, full = false) =>
    request<MailSyncResult>(`/mail/accounts/${id}/sync${full ? '?full=1' : ''}`, { method: 'POST' }),
  startMailOAuth: (provider: MailOAuthProvider) =>
    request<{ provider: string; auth_url: string }>(`/mail/oauth/${provider}/start`, { method: 'POST' }),
  mailOAuthProviders: () => request<MailOAuthProviders>('/mail/oauth/providers'),
  saveMailOAuthConfig: (input: MailOAuthConfigInput) =>
    request<MailOAuthProviders>('/mail/oauth/config', { method: 'POST', body: JSON.stringify(input) }),
  disconnectMailOAuth: (id: string) =>
    request<MailOAuthDisconnectResult>(`/mail/accounts/${id}/oauth/disconnect`, { method: 'POST' }),
  mailMessages: (accountId?: string, limit?: number) =>
    list<MailMessage>(`/mail/messages${buildQuery({ account_id: accountId, limit })}`),
  mailMessage: (id: string) => request<MailMessage>(`/mail/messages/${id}`),
  previewMailAttachment: (id: string, options: MailAttachmentOptions = {}) =>
    request<ImportPreview>(`/mail/attachments/${id}/preview`, { method: 'POST', body: JSON.stringify(options) }),
  importMailAttachment: (id: string, options: MailAttachmentOptions = {}) =>
    request<ImportBatch>(`/mail/attachments/${id}/import`, { method: 'POST', body: JSON.stringify(options) }),


  categories: () => list<Category>('/categories'),
  createCategory: (name: string) =>
    request<Category>('/categories', { method: 'POST', body: JSON.stringify({ name }) }),
  tags: () => list<Tag>('/tags'),
  createTag: (name: string) =>
    request<Tag>('/tags', { method: 'POST', body: JSON.stringify({ name }) }),

  budgets: () => list<BudgetUsage>('/budgets'),
  availableBudgets: (currency?: string) =>
    request<AvailableBudget>(`/available-budgets${buildQuery({ currency })}`),
  createBudget: (input: BudgetInput) =>
    request<Budget>('/budgets', { method: 'POST', body: JSON.stringify(input) }),
  updateBudget: (id: string, input: BudgetInput) =>
    request<Budget>(`/budgets/${id}`, { method: 'PUT', body: JSON.stringify(input) }),
  deleteBudget: (id: string) => request<void>(`/budgets/${id}`, { method: 'DELETE' }),

  rules: () => list<Rule>('/rules'),
  ruleSchema: () => request<RuleSchema>('/meta/rules'),
  createRule: (input: RuleInput) =>
    request<Rule>('/rules', { method: 'POST', body: JSON.stringify(input) }),
  updateRule: (id: string, input: RuleInput) =>
    request<Rule>(`/rules/${id}`, { method: 'PUT', body: JSON.stringify(input) }),
  deleteRule: (id: string) => request<void>(`/rules/${id}`, { method: 'DELETE' }),
  runRules: (ruleId?: string, dryRun = false) =>
    request<RuleRunResult>('/rules/run', {
      method: 'POST',
      body: JSON.stringify({
        ...(ruleId ? { rule_id: ruleId } : {}),
        ...(dryRun ? { dry_run: true } : {}),
      }),
    }),

  recurrences: () => list<Recurrence>('/recurrences'),
  createRecurrence: (input: RecurrenceInput) =>
    request<Recurrence>('/recurrences', { method: 'POST', body: JSON.stringify(input) }),
  updateRecurrence: (id: string, input: Partial<RecurrenceInput>) =>
    request<Recurrence>(`/recurrences/${id}`, { method: 'PUT', body: JSON.stringify(input) }),
  deleteRecurrence: (id: string) => request<void>(`/recurrences/${id}`, { method: 'DELETE' }),
  runRecurrence: (id: string) =>
    request<{ created: boolean; next_date: string }>(`/recurrences/${id}/run`, { method: 'POST' }),
  runDueRecurrences: () =>
    request<{ executed: number; results: unknown[]; failures: unknown[] }>('/recurrences/run-due', {
      method: 'POST',
    }),

  webhooks: () => list<Webhook>('/webhooks'),
  webhookEvents: async () => {
    const data = await request<string[] | null>('/webhook-events');
    return Array.isArray(data) ? data : [];
  },
  createWebhook: (input: WebhookInput) =>
    request<Webhook>('/webhooks', { method: 'POST', body: JSON.stringify(input) }),
  updateWebhook: (id: string, input: WebhookInput) =>
    request<Webhook>(`/webhooks/${id}`, { method: 'PUT', body: JSON.stringify(input) }),
  deleteWebhook: (id: string) => request<void>(`/webhooks/${id}`, { method: 'DELETE' }),
  testWebhook: (id: string) =>
    request<WebhookDelivery>(`/webhooks/${id}/test`, { method: 'POST' }),
  webhookDeliveries: (id: string) => list<WebhookDelivery>(`/webhooks/${id}/deliveries`),
  redeliverWebhook: (webhookId: string, deliveryId: string) =>
    request<WebhookDelivery>(`/webhooks/${webhookId}/deliveries/${deliveryId}/redeliver`, {
      method: 'POST',
    }),

  notifications: (unread = false) => list<Notification>(`/notifications${buildQuery({ unread: unread ? 'true' : undefined })}`),
  readNotification: (id: string) => request<void>(`/notifications/${id}/read`, { method: 'POST' }),
  readAllNotifications: () => request<void>('/notifications/read-all', { method: 'POST' }),
  deleteNotification: (id: string) => request<void>(`/notifications/${id}`, { method: 'DELETE' }),

  summary: (currency?: string, range: ReportRange = {}) =>
    request<Summary>(`/reports/summary${buildQuery({ currency, ...range })}`),
  categoryReport: (range: ReportRange = {}) =>
    request<CategoryReport>(`/reports/categories${buildQuery({ ...range })}`),
  monthlyReport: (range: ReportRange = {}) =>
    request<MonthlyReport>(`/reports/monthly${buildQuery({ ...range })}`),
  accountReport: (range: ReportRange = {}) =>
    request<AccountReport>(`/reports/accounts${buildQuery({ ...range })}`),
  tagReport: (range: ReportRange = {}) =>
    request<TagReport>(`/reports/tags${buildQuery({ ...range })}`),
  budgetReport: (range: ReportRange = {}) =>
    request<BudgetReport>(`/reports/budgets${buildQuery({ ...range })}`),
  netWorthReport: (range: ReportRange & { interval?: string } = {}) =>
    request<NetWorthReport>(`/reports/net-worth${buildQuery({ ...range })}`),
};
