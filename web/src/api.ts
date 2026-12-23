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

export interface ImportFieldMeta {
  key: string;
  label: string;
  required: boolean;
}

export interface ImportParsedRow {
  date: string;
  type: string;
  source_account: string;
  destination_account: string;
  amount: string;
  currency: string;
  description: string;
  category: string;
  budget: string;
  notes: string;
  external_id: string;
  cleared: boolean;
  reconciled: boolean;
  tags?: string[];
}

export interface ImportPreviewRow {
  row_number: number;
  raw?: Record<string, string>;
  parsed: ImportParsedRow;
  errors?: string[];
  status: 'ok' | 'error' | 'duplicate' | 'suspected_duplicate' | 'skip' | string;
  duplicate_kind?: string;
  duplicate_message?: string;
  matched_group_id?: string;
  skip?: boolean;
  skip_reason?: string;
}

export interface ImportPreviewSummary {
  ok: number;
  errors: number;
  exact_duplicates: number;
  suspected_duplicates: number;
  skipped: number;
}

export interface ImportPreview {
  filename: string;
  file_sha256?: string;
  fields: ImportFieldMeta[];
  headers: string[];
  suggested_mapping: Record<string, string>;
  mapping: Record<string, string>;
  missing_fields?: string[];
  defaults?: Record<string, string>;
  type_defaults?: Record<string, Record<string, string>>;
  total_rows: number;
  truncated: boolean;
  rows: ImportPreviewRow[];
  summary: ImportPreviewSummary;
}

export interface ImportRow {
  id?: string;
  batch_id?: string;
  row_number: number;
  status: string;
  raw?: Record<string, unknown>;
  parsed?: Record<string, unknown>;
  error?: string;
  dedup_kind?: string;
  dedup_message?: string;
  matched_group_id?: string;
  transaction_group_id?: string;
  skip_reason?: string;
  created_at?: string;
}

export interface ImportBatch {
  id: string;
  source: string;
  filename: string;
  file_sha256?: string;
  mapping?: Record<string, string>;
  status: string;
  total_rows: number;
  imported_transactions: number;
  imported_journal_lines: number;
  skipped_duplicates: number;
  skipped_suspected: number;
  skipped_rows: number;
  error_count: number;
  summary?: Record<string, unknown>;
  created_at: string;
  completed_at?: string;
  rows?: ImportRow[];
}

export interface ImportOptions {
  mapping?: Record<string, string>;
  defaults?: Record<string, string>;
  typeDefaults?: Record<string, Record<string, string>>;
  skipRows?: number[];
  skipSuspected?: boolean;
  allowDuplicates?: boolean;
  limit?: number;
}

export interface MailFolderState {
  uidvalidity: number;
  last_uid: number;
  last_sync_at: string;
}

export type MailOAuthProvider = 'gmail' | 'outlook';

export interface MailOAuthProviders {
  redirect_url: string;
  providers: Record<MailOAuthProvider, { label: string; configured: boolean }>;
}

export interface MailOAuthConfigInput {
  provider: MailOAuthProvider;
  client_id: string;
  client_secret: string;
  redirect_url?: string;
}

export interface MailOAuthDisconnectResult {
  account_id: string;
  remote_revoked: boolean;
  warning?: string;
}

export interface MailAccount {
  id: string;
  name: string;
  email: string;
  imap_host: string;
  imap_port: number;
  imap_tls: boolean;
  username: string;
  provider?: 'password' | MailOAuthProvider | string;
  has_password: boolean;
  has_oauth?: boolean;
  oauth_expires_at?: string;
  oauth_scope?: string;
  folders: string[];
  since_days: number;
  enabled: boolean;
  auto_import: boolean;
  mapping?: Record<string, string>;
  defaults?: Record<string, string>;
  type_defaults?: Record<string, Record<string, string>>;
  sync_state?: Record<string, MailFolderState>;
  last_sync_at?: string;
  last_error?: string;
  created_at: string;
  updated_at: string;
}

export interface MailAttachment {
  id: string;
  account_id: string;
  mail_message_id: string;
  filename: string;
  content_type?: string;
  size_bytes: number;
  sha256?: string;
  status: string;
  import_batch_id?: string;
  error?: string;
  created_at: string;
}

export interface MailMessage {
  id: string;
  account_id: string;
  folder: string;
  uid: number;
  message_id?: string;
  subject: string;
  sender: string;
  received_at: string;
  attachment_count: number;
  csv_count: number;
  status: string;
  error?: string;
  created_at: string;
  attachments?: MailAttachment[];
}

export interface MailSyncResult {
  account_id: string;
  folders: string[];
  scanned_messages: number;
  stored_messages: number;
  skipped_messages: number;
  staged_attachments: number;
  imported_attachments: number;
  import_batches?: string[];
  errors?: string[];
  last_sync_at: string;
}

export interface MailAccountInput {
  name?: string;
  email: string;
  imap_host: string;
  imap_port?: number;
  imap_tls?: boolean;
  username?: string;
  password?: string;
  folders?: string[];
  since_days?: number;
  enabled?: boolean;
  auto_import?: boolean;
  mapping?: Record<string, string>;
  defaults?: Record<string, string>;
  type_defaults?: Record<string, Record<string, string>>;
}

export interface MailAttachmentOptions {
  mapping?: Record<string, string>;
  defaults?: Record<string, string>;
  type_defaults?: Record<string, Record<string, string>>;
  skip_rows?: number[];
  skip_suspected?: boolean;
  allow_duplicates?: boolean;
  limit?: number;
}

export interface Category {
  id: string;
  name: string;
}

export interface Tag {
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

export interface RuleTrigger {
  field: string;
  operator: string;
  value: string;
}

export interface RuleAction {
  field: string;
  value: string;
}

export interface Rule {
  id: string;
  name: string;
  field: string;
  operator: string;
  value: string;
  action_field: string;
  action_value: string;
  enabled: boolean;
  priority: number;
  rule_group_id?: string;
  stop_processing: boolean;
  any_trigger: boolean;
  triggers?: RuleTrigger[];
  actions?: RuleAction[];
}

export interface RuleInput {
  name: string;
  enabled?: boolean;
  priority?: number;
  stop_processing?: boolean;
  any_trigger?: boolean;
  triggers: RuleTrigger[];
  actions: RuleAction[];
}

export interface RuleChange {
  group_id: string;
  before_description: string;
  after_description: string;
  category_id?: string;
  budget_id?: string;
  tag_ids?: string[];
  cleared: boolean;
}

export interface RuleRunResult {
  dry_run: boolean;
  matched_groups: number;
  updated_groups: number;
  updated_lines: number;
  changes?: RuleChange[];
}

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

export interface Webhook {
  id: string;
  name: string;
  url: string;
  secret?: string;
  events: string[];
  active: boolean;
  created_at: string;
  updated_at?: string;
}

export interface WebhookInput {
  name: string;
  url: string;
  secret?: string;
  events?: string[];
  active?: boolean;
}

export interface WebhookDelivery {
  id: string;
  webhook_id: string;
  event: string;
  url: string;
  payload: string;
  status_code: number;
  response_body?: string;
  error?: string;
  success: boolean;
  attempts?: number;
  duration_ms: number;
  created_at: string;
}

export interface Notification {
  id: string;
  title: string;
  message: string;
  type: string;
  read: boolean;
  created_at: string;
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
