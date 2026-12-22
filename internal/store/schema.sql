CREATE TABLE IF NOT EXISTS accounts (
    id TEXT PRIMARY KEY,
    owner_id TEXT NOT NULL DEFAULT '',
    name TEXT NOT NULL,
    type TEXT NOT NULL,
    currency TEXT NOT NULL,
    initial_balance TEXT NOT NULL DEFAULT '0',
    balance TEXT NOT NULL DEFAULT '0',
    include_net_worth INTEGER NOT NULL DEFAULT 1,
    active INTEGER NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS categories (
    id TEXT PRIMARY KEY,
    owner_id TEXT NOT NULL DEFAULT '',
    name TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS tags (
    id TEXT PRIMARY KEY,
    owner_id TEXT NOT NULL DEFAULT '',
    name TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS budgets (
    id TEXT PRIMARY KEY,
    owner_id TEXT NOT NULL DEFAULT '',
    name TEXT NOT NULL,
    amount TEXT NOT NULL,
    currency TEXT NOT NULL,
    start_date TEXT NOT NULL,
    end_date TEXT NOT NULL,
    active INTEGER NOT NULL DEFAULT 1,
    notes TEXT NOT NULL DEFAULT '',
    auto_budget_type TEXT NOT NULL DEFAULT 'none',
    auto_budget_amount TEXT NOT NULL DEFAULT '',
    auto_budget_period TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS transactions (
    id TEXT PRIMARY KEY,
    owner_id TEXT NOT NULL DEFAULT '',
    group_id TEXT NOT NULL,
    pair_id TEXT NOT NULL DEFAULT '',
    type TEXT NOT NULL,
    source_id TEXT NOT NULL,
    target_id TEXT NOT NULL,
    amount TEXT NOT NULL,
    currency TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    tx_date TEXT NOT NULL,
    category_id TEXT,
    budget_id TEXT,
    external_id TEXT,
    notes TEXT NOT NULL DEFAULT '',
    piggy_bank_id TEXT,
    cleared INTEGER NOT NULL DEFAULT 0,
    reconciled INTEGER NOT NULL DEFAULT 0,
    recurrence_id TEXT,
    created_at TEXT NOT NULL,
    updated_at TEXT,
    deleted_at TEXT
);

CREATE INDEX IF NOT EXISTS idx_transactions_group ON transactions(group_id);
CREATE INDEX IF NOT EXISTS idx_transactions_date ON transactions(tx_date);
CREATE INDEX IF NOT EXISTS idx_transactions_external_id ON transactions(external_id);
CREATE INDEX IF NOT EXISTS idx_transactions_deleted ON transactions(deleted_at);
CREATE INDEX IF NOT EXISTS idx_transactions_owner_deleted_date ON transactions(owner_id, deleted_at, tx_date DESC, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_transactions_piggy_bank ON transactions(piggy_bank_id);

CREATE TABLE IF NOT EXISTS piggy_banks (
    id TEXT PRIMARY KEY,
    owner_id TEXT NOT NULL DEFAULT '',
    name TEXT NOT NULL,
    account_id TEXT NOT NULL,
    target_amount TEXT,
    currency TEXT NOT NULL,
    current_amount TEXT NOT NULL DEFAULT '0',
    start_date TEXT,
    target_date TEXT,
    notes TEXT NOT NULL DEFAULT '',
    active INTEGER NOT NULL DEFAULT 1
);

CREATE TABLE IF NOT EXISTS audit_log (
    id TEXT PRIMARY KEY,
    owner_id TEXT NOT NULL DEFAULT '',
    action TEXT NOT NULL,
    object_type TEXT NOT NULL,
    object_id TEXT NOT NULL,
    actor TEXT,
    metadata TEXT,
    created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS exchange_rates (
    id TEXT PRIMARY KEY,
    source TEXT NOT NULL,
    target TEXT NOT NULL,
    rate TEXT NOT NULL,
    rate_date TEXT NOT NULL,
    provider TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    UNIQUE(source, target, rate_date)
);

CREATE TABLE IF NOT EXISTS transaction_tags (
    transaction_id TEXT NOT NULL,
    tag_id TEXT NOT NULL,
    PRIMARY KEY (transaction_id, tag_id)
);

CREATE TABLE IF NOT EXISTS users (
    id TEXT PRIMARY KEY,
    email TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    role TEXT NOT NULL DEFAULT 'user',
    totp_secret TEXT,
    totp_enabled INTEGER NOT NULL DEFAULT 0,
    totp_last_used BIGINT NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS api_tokens (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL,
    name TEXT NOT NULL,
    token_hash TEXT NOT NULL UNIQUE,
    revoked INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS rules (
    id TEXT PRIMARY KEY,
    owner_id TEXT NOT NULL DEFAULT '',
    name TEXT NOT NULL,
    field TEXT NOT NULL,
    operator TEXT NOT NULL,
    value TEXT NOT NULL,
    action_field TEXT NOT NULL,
    action_value TEXT NOT NULL,
    enabled INTEGER NOT NULL DEFAULT 1,
    priority INTEGER NOT NULL DEFAULT 100,
    rule_group_id TEXT,
    stop_processing INTEGER NOT NULL DEFAULT 0,
    any_trigger INTEGER NOT NULL DEFAULT 0,
    triggers_json TEXT NOT NULL DEFAULT '',
    actions_json TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS recurrences (
    id TEXT PRIMARY KEY,
    owner_id TEXT NOT NULL DEFAULT '',
    name TEXT NOT NULL,
    type TEXT NOT NULL,
    source_id TEXT NOT NULL,
    target_id TEXT NOT NULL,
    amount TEXT NOT NULL,
    currency TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    category_id TEXT,
    start_date TEXT NOT NULL,
    interval_days INTEGER NOT NULL,
    next_date TEXT NOT NULL,
    active INTEGER NOT NULL DEFAULT 1,
    repeat_type TEXT NOT NULL DEFAULT 'n_days',
    repeat_every INTEGER NOT NULL DEFAULT 1,
    repeat_until TEXT,
    remaining_repetitions INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS attachments (
    id TEXT PRIMARY KEY,
    owner_id TEXT NOT NULL DEFAULT '',
    object_type TEXT NOT NULL,
    object_id TEXT NOT NULL,
    filename TEXT NOT NULL,
    content_type TEXT NOT NULL,
    size INTEGER NOT NULL,
    storage_path TEXT NOT NULL,
    created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_attachments_object ON attachments(object_type, object_id);


CREATE TABLE IF NOT EXISTS rule_groups (
    id TEXT PRIMARY KEY,
    owner_id TEXT NOT NULL DEFAULT '',
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    active INTEGER NOT NULL DEFAULT 1
);

CREATE TABLE IF NOT EXISTS webhooks (
    id TEXT PRIMARY KEY,
    owner_id TEXT NOT NULL DEFAULT '',
    name TEXT NOT NULL,
    url TEXT NOT NULL,
    secret TEXT NOT NULL DEFAULT '',
    events_json TEXT NOT NULL DEFAULT '[]',
    active INTEGER NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL,
    updated_at TEXT
);
CREATE INDEX IF NOT EXISTS idx_webhooks_active ON webhooks(active);

CREATE TABLE IF NOT EXISTS webhook_deliveries (
    id TEXT PRIMARY KEY,
    owner_id TEXT NOT NULL DEFAULT '',
    webhook_id TEXT NOT NULL,
    event TEXT NOT NULL,
    url TEXT NOT NULL,
    payload TEXT NOT NULL DEFAULT '',
    status_code INTEGER NOT NULL DEFAULT 0,
    response_body TEXT NOT NULL DEFAULT '',
    error TEXT NOT NULL DEFAULT '',
    success INTEGER NOT NULL DEFAULT 0,
    attempts INTEGER NOT NULL DEFAULT 1,
    duration_ms INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_webhook_deliveries_webhook ON webhook_deliveries(webhook_id, created_at);

CREATE TABLE IF NOT EXISTS notifications (
    id TEXT PRIMARY KEY,
    owner_id TEXT NOT NULL DEFAULT '',
    title TEXT NOT NULL,
    message TEXT NOT NULL DEFAULT '',
    type TEXT NOT NULL DEFAULT 'info',
    read INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_notifications_read ON notifications(read, created_at);

CREATE TABLE IF NOT EXISTS transaction_links (
    id TEXT PRIMARY KEY,
    owner_id TEXT NOT NULL DEFAULT '',
    from_transaction_id TEXT NOT NULL,
    to_transaction_id TEXT NOT NULL,
    link_type TEXT NOT NULL DEFAULT 'related',
    notes TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    UNIQUE(owner_id, from_transaction_id, to_transaction_id, link_type)
);

CREATE TABLE IF NOT EXISTS import_batches (
    id TEXT PRIMARY KEY,
    owner_id TEXT NOT NULL DEFAULT '',
    source TEXT NOT NULL DEFAULT 'csv',
    filename TEXT NOT NULL DEFAULT '',
    file_sha256 TEXT NOT NULL DEFAULT '',
    mapping_json TEXT NOT NULL DEFAULT '{}',
    status TEXT NOT NULL DEFAULT 'importing',
    total_rows INTEGER NOT NULL DEFAULT 0,
    imported_transactions INTEGER NOT NULL DEFAULT 0,
    imported_journal_lines INTEGER NOT NULL DEFAULT 0,
    skipped_duplicates INTEGER NOT NULL DEFAULT 0,
    skipped_suspected INTEGER NOT NULL DEFAULT 0,
    skipped_rows INTEGER NOT NULL DEFAULT 0,
    error_count INTEGER NOT NULL DEFAULT 0,
    summary_json TEXT NOT NULL DEFAULT '{}',
    created_at TEXT NOT NULL,
    completed_at TEXT
);
CREATE INDEX IF NOT EXISTS idx_import_batches_owner ON import_batches(owner_id, created_at DESC);

CREATE TABLE IF NOT EXISTS import_rows (
    id TEXT PRIMARY KEY,
    owner_id TEXT NOT NULL DEFAULT '',
    batch_id TEXT NOT NULL,
    row_number INTEGER NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending',
    raw_json TEXT NOT NULL DEFAULT '',
    parsed_json TEXT NOT NULL DEFAULT '',
    error TEXT NOT NULL DEFAULT '',
    dedup_kind TEXT NOT NULL DEFAULT '',
    dedup_message TEXT NOT NULL DEFAULT '',
    matched_group_id TEXT NOT NULL DEFAULT '',
    transaction_group_id TEXT NOT NULL DEFAULT '',
    skip_reason TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_import_rows_batch ON import_rows(batch_id, row_number);
CREATE INDEX IF NOT EXISTS idx_import_rows_owner ON import_rows(owner_id);

CREATE TABLE IF NOT EXISTS mail_accounts (
    id TEXT PRIMARY KEY,
    owner_id TEXT NOT NULL DEFAULT '',
    name TEXT NOT NULL DEFAULT '',
    email TEXT NOT NULL,
    imap_host TEXT NOT NULL,
    imap_port INTEGER NOT NULL DEFAULT 993,
    imap_tls INTEGER NOT NULL DEFAULT 1,
    username TEXT NOT NULL DEFAULT '',
    provider TEXT NOT NULL DEFAULT 'password',
    password_cipher TEXT NOT NULL DEFAULT '',
    oauth_refresh_cipher TEXT NOT NULL DEFAULT '',
    oauth_access_cipher TEXT NOT NULL DEFAULT '',
    oauth_expires_at TEXT,
    oauth_scope TEXT NOT NULL DEFAULT '',
    folders_json TEXT NOT NULL DEFAULT '["INBOX"]',
    since_days INTEGER NOT NULL DEFAULT 30,
    enabled INTEGER NOT NULL DEFAULT 1,
    auto_import INTEGER NOT NULL DEFAULT 0,
    mapping_json TEXT NOT NULL DEFAULT '{}',
    defaults_json TEXT NOT NULL DEFAULT '{}',
    type_defaults_json TEXT NOT NULL DEFAULT '{}',
    sync_state_json TEXT NOT NULL DEFAULT '{}',
    last_sync_at TEXT,
    last_error TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_mail_accounts_owner ON mail_accounts(owner_id, created_at DESC);

CREATE TABLE IF NOT EXISTS mail_oauth_states (
    state TEXT PRIMARY KEY,
    owner_id TEXT NOT NULL DEFAULT '',
    provider TEXT NOT NULL,
    redirect_uri TEXT NOT NULL,
    code_verifier_cipher TEXT NOT NULL DEFAULT '',
    expires_at TEXT NOT NULL,
    created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_mail_oauth_states_owner ON mail_oauth_states(owner_id);
CREATE INDEX IF NOT EXISTS idx_mail_oauth_states_expires ON mail_oauth_states(expires_at);

CREATE TABLE IF NOT EXISTS mail_messages (
    id TEXT PRIMARY KEY,
    owner_id TEXT NOT NULL DEFAULT '',
    account_id TEXT NOT NULL,
    folder TEXT NOT NULL DEFAULT 'INBOX',
    uid INTEGER NOT NULL DEFAULT 0,
    message_id TEXT NOT NULL DEFAULT '',
    subject TEXT NOT NULL DEFAULT '',
    sender TEXT NOT NULL DEFAULT '',
    received_at TEXT NOT NULL DEFAULT '',
    attachment_count INTEGER NOT NULL DEFAULT 0,
    csv_count INTEGER NOT NULL DEFAULT 0,
    status TEXT NOT NULL DEFAULT 'synced',
    error TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    UNIQUE(owner_id, account_id, folder, uid)
);
CREATE INDEX IF NOT EXISTS idx_mail_messages_account ON mail_messages(account_id, received_at DESC);
CREATE INDEX IF NOT EXISTS idx_mail_messages_owner ON mail_messages(owner_id, received_at DESC);

CREATE TABLE IF NOT EXISTS mail_attachments (
    id TEXT PRIMARY KEY,
    owner_id TEXT NOT NULL DEFAULT '',
    account_id TEXT NOT NULL,
    mail_message_id TEXT NOT NULL,
    filename TEXT NOT NULL DEFAULT '',
    content_type TEXT NOT NULL DEFAULT '',
    size_bytes INTEGER NOT NULL DEFAULT 0,
    sha256 TEXT NOT NULL DEFAULT '',
    content TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'staged',
    import_batch_id TEXT NOT NULL DEFAULT '',
    error TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_mail_attachments_message ON mail_attachments(mail_message_id);
CREATE INDEX IF NOT EXISTS idx_mail_attachments_owner ON mail_attachments(owner_id, created_at DESC);

CREATE TABLE IF NOT EXISTS mail_oauth_configs (
    provider TEXT PRIMARY KEY,
    client_id TEXT NOT NULL,
    client_secret_cipher TEXT NOT NULL,
    redirect_url TEXT NOT NULL DEFAULT '',
    updated_at TEXT NOT NULL
);
