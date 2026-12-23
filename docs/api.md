# API overview

Base path: `/api/v1`

- `GET /healthz` — health check returning `status` and running `version`
- `GET /meta/types` — supported account and transaction types
- `GET /meta/rules` — canonical rule trigger fields, operators and action fields (used by the web rule editor)
- `POST /accounts` — create account
- `GET /accounts` — list accounts
- `GET /accounts/{id}`, `PUT /accounts/{id}` — account detail and update
- `DELETE /accounts/{id}` — delete account
- `POST /categories`, `GET /categories`, `GET /categories/{id}`, `PUT /categories/{id}`, `DELETE /categories/{id}`
- `POST /tags`, `GET /tags`, `GET /tags/{id}`, `PUT /tags/{id}`, `DELETE /tags/{id}`
- `POST /budgets`, `GET /budgets`, `GET /budgets/{id}`, `PUT /budgets/{id}`, `DELETE /budgets/{id}` (list/detail include `spent`, `remaining`, `percent`, `over_budget`; budgets accept `auto_budget_type=reset`, `auto_budget_amount`, `auto_budget_period=daily|weekly|monthly|quarterly|yearly`, and expired auto-budgets roll forward automatically when read)
- `GET /available-budgets` — total available budget, spent, remaining and percent for active budgets (optional `currency`, `date_from`, `date_to`; defaults to the current month)
- `POST /transactions`, `GET /transactions` (filters: `account_id`, `type`, `category_id`, `tag_id`, `date_from`, `date_to`, `limit`)
- Transaction splits: pass `splits` (at least 2 entries) with `source_id`, `target_id`, `amount`, `currency`, `description`, `category_id`, `budget_id`, `notes`, `tag_ids`; each split creates a balanced journal pair in the same `group_id`
- Transaction types: `withdrawal`, `deposit`, `transfer`, `opening_balance`, `reconciliation`. Amounts must be positive and source/target accounts must differ.
- `GET /transactions/{id}` (includes `reconciled` and `links`), `PUT /transactions/{id}` (updates description, notes, date, category, budget, tags, cleared and reconciled across the whole group), `DELETE /transactions/{id}` (soft delete; reverses account balances)
- `POST /transactions/{id}/reconcile` — set `reconciled`/`cleared` for the whole group (defaults to reconciled=true, cleared=true)
- `GET /transactions/{id}/links` — links involving this transaction
- `POST /transaction-links` — link two transactions (`from_id`, `to_id`, `link_type`, `notes`); same group rejected, duplicates return 409
- `GET /transaction-links` — list links (`transaction_id`, `link_type` filters)
- `GET /transaction-links/{id}`, `DELETE /transaction-links/{id}`
- `GET /transactions/deleted`, `POST /transactions/{id}/restore`
- `POST /accounts/{id}/balance` — signed manual balance adjustment
- `POST /transfers` — account-to-account transfer with insufficient-funds check
- `POST /transactions/import` — legacy adapter for the import workbench: imports CSV rows, resolves accounts/categories/tags by id or name, creates missing categories/tags, skips duplicates by default (`allow_duplicates=true` to override), returns import summary
- `GET/POST /mail/accounts`, `PUT/DELETE /mail/accounts/{id}` — manage IMAP mailbox accounts (password/app-password or Gmail/Outlook OAuth)
- `POST /mail/accounts/{id}/sync` — sync one mailbox now (`?full=1` re-fetches history); `GET /mail/messages`, `GET /mail/messages/{id}` — synchronized bill emails and CSV/TSV attachments
- `POST /mail/attachments/{id}/preview`, `POST /mail/attachments/{id}/import` — preview and import a mailbox attachment through the import workbench
- `POST /mail/oauth/{provider}/start` — create a one-time OAuth state with PKCE S256 and return the Gmail (`gmail`) or Outlook (`outlook`) authorization URL; requires `GOOGLE_OAUTH_CLIENT_ID`/`GOOGLE_OAUTH_CLIENT_SECRET` or `MICROSOFT_OAUTH_CLIENT_ID`/`MICROSOFT_OAUTH_CLIENT_SECRET`
- `POST /mail/oauth/config` — save and encrypt Gmail/Outlook OAuth client credentials (`provider`, `client_id`, `client_secret`, optional `redirect_url`) so the UI can configure and redirect to provider login without editing `.env`
- `GET /mail/oauth/providers` — report which OAuth providers are configured and the callback URL to register
- `GET /mail/oauth/callback` — public OAuth callback; consumes the one-time state, verifies PKCE, exchanges the code, resolves the mailbox email, encrypts tokens, creates/updates the account, and redirects to the SPA `/mail` page
- `POST /mail/accounts/{id}/oauth/disconnect` — revoke the remote refresh token when the provider supports revocation, clear local OAuth tokens, and disable the account until reauthorized
- `GET /transactions/export` — export one row per transaction group as CSV; supports the same filters as `GET /transactions`
- `POST /rules`, `GET /rules`, `GET /rules/{id}`, `PUT /rules/{id}`, `DELETE /rules/{id}`, `POST /rules/test`, `POST /rules/run` (`rule_id`, `dry_run`)
- `POST /rule-groups`, `GET /rule-groups`, `PUT /rule-groups/{id}`, `DELETE /rule-groups/{id}`
- `POST /recurrences`, `GET /recurrences`, `GET /recurrences/{id}`, `PUT /recurrences/{id}`, `DELETE /recurrences/{id}`, `POST /recurrences/{id}/run`
- `POST /recurrences/run-due` — execute all due recurrences up to `as_of` (query or JSON body, defaults to now); catches up missed occurrences
- Recurrence background runner — executes due recurrences for every owner on startup and every `RECURRENCE_SYNC_INTERVAL` (default `15m`, `0` disables); executions create transactions, notifications and `recurrence.executed` webhook events
- `POST /webhooks`, `GET /webhooks`, `GET /webhooks/{id}`, `PUT /webhooks/{id}`, `DELETE /webhooks/{id}` — manage webhooks (`events` empty = all events, supports `transaction.*` wildcards)
- `GET /webhook-events` — list supported webhook event names
- `POST /webhooks/{id}/test` — send a `webhook.test` delivery
- `GET /webhooks/{id}/deliveries` — delivery log (`limit`, default 100)
- `POST /webhooks/{id}/deliveries/{deliveryID}/redeliver` — resend a stored delivery payload and record a new delivery
- `GET /notifications` — in-app notifications (`unread=true`, `limit`)
- `POST /notifications/{id}/read`, `POST /notifications/read-all`, `DELETE /notifications/{id}`
- `POST /piggy-banks`, `GET /piggy-banks`, `POST /piggy-banks/{id}/deposit`, `POST /piggy-banks/{id}/withdraw`
- `GET /audit-log`
- `POST /exchange-rates`, `GET /exchange-rates`, `GET /exchange-rates/convert?amount=...&source=...&target=...&date=...`
- `POST /attachments?object_type=...&object_id=...` (multipart field `file`)
- `GET /attachments?object_type=...&object_id=...`
- `GET /attachments/{id}/download`, `DELETE /attachments/{id}`
- `GET /reports/summary` — totals and net worth; optional `date_from`, `date_to`, `currency`
- `GET /reports/categories` — income and expense totals by category; optional `date_from`, `date_to`
- `GET /reports/monthly` — income and expense totals by month; optional `date_from`, `date_to`
- `GET /reports/budgets` — budget usage with optional `date_from`, `date_to`
- `GET /reports/accounts` — per-account inflow, outflow and net change; optional `date_from`, `date_to`
- `GET /reports/tags` — income and expense totals by tag with tag names; optional `date_from`, `date_to`
- `GET /reports/net-worth` — net worth trend; optional `date_from`, `date_to`, `interval=month|day`
- `GET /ledger/check` — double-entry consistency check (balances, group integrity, currencies)
- `POST /ledger/repair` — recompute account balances from initial balances and valid transaction groups, returning changes and a fresh check
- `POST /auth/register`, `POST /auth/login`, `GET /auth/me`
- `POST /auth/tokens`, `GET /auth/tokens`, `DELETE /auth/tokens/{id}`
- `POST /auth/totp/setup`, `POST /auth/totp/enable`
- `GET /users`, `POST /users`, `PUT /users/{id}`, `DELETE /users/{id}` (admin only; `?delete_data=true` removes the user's finance data)

Amounts are decimal strings to avoid floating-point errors. Each transaction request creates two journal lines per movement (one pair, or one pair per split) and updates the affected account balances.

Authentication is enabled when `BOOTSTRAP_EMAIL` and `BOOTSTRAP_PASSWORD` are
configured. Send `Authorization: Bearer <token>` on API requests. The legacy
bootstrap token `email:password` is deprecated and will be removed in v1.0;
register a user and use `POST /auth/login` to obtain a long-lived token instead.
`/healthz` remains public.

The first registered user becomes `admin`; later registrations become regular
`user` accounts. Every finance object (accounts, transactions, categories, tags,
budgets, rules, recurrences, piggy banks, attachments, webhooks, notifications,
audit log, reports and ledger checks) is scoped to the authenticated user, so
users only see and modify their own data. When the first admin registers, legacy
rows without an owner are assigned to that admin. Admin-only `/users` endpoints
list, create, change roles and delete users; the last admin and the current user
cannot be demoted or deleted. Webhook events and in-app notifications are
emitted for the owning user only.

After enabling TOTP, `POST /auth/login` must include `{"code":"123456"}`.

Webhook events use JSON with `event`, `payload`, and `sent_at`. Supported
events are `transaction.created`, `recurrence.executed`, `budget.over_budget`
and `webhook.test`. Webhooks configured through the API are stored in the
database, delivered with an optional `X-Webhook-Secret` header, and every
delivery is recorded in the delivery log. Failed deliveries are retried
automatically up to 3 attempts with short backoff; the delivery record exposes
`attempts`. The legacy `WEBHOOK_URL` environment webhook is deprecated (planned
for removal in v1.0) and continues to receive all events for now. Recurrence
execution and budget overruns also create in-app notifications; failed webhook
deliveries create an error notification.

Rules should be written with `triggers`/`actions`; the legacy single-trigger
fields (`field`, `operator`, `value`, `action_field`, `action_value`) are
deprecated and only mirrored for compatibility. Recurrences should use
`repeat_type`/`repeat_every`; `interval_days` is deprecated. See
[`docs/deprecations.md`](deprecations.md) for the full migration plan.

A generated OpenAPI 3 document is available at `/openapi.json`.

Transaction requests accept `external_id`, `notes`, `piggy_bank_id`, `cleared`,
`reconciled` and `recurrence_id`, which preserve Firefly III-compatible metadata
including Pocketmoney import identifiers. Reconciling a transaction marks the
whole group as `reconciled` and `cleared`; rules and CSV import/export support
the `reconciled` field as well.

List endpoints (`/transactions`, `/accounts`, `/categories`, `/tags`, `/budgets`,
`/rules`, `/recurrences`, `/webhooks`) support `search` (alias `q`), `sort`,
`order=asc|desc`, `limit` and `offset`. The total number of matching rows is
returned in the `X-Total-Count` response header. Transaction filters also accept
RFC3339 `date_from`/`date_to` values.

Account types include `asset`, `cash`, `expense`, `revenue`, `liability`, `debt`,
`loan`, `mortgage` and `credit_card`.

CSV import accepts headers such as `date`, `type`, `amount`, `currency_code`,
`description`, `source_account`/`from_account`, `destination_account`/`to_account`,
`category`, `budget`, `tags`, `notes`, `external_id`, `cleared` and `reconciled`. Missing
`type` defaults to `withdrawal`, missing currency defaults to `CNY`, and
negative amounts are treated as positive absolute values. Row-level problems
are reported in the summary `errors` array.

Recurrences support `repeat_type` (`daily`, `weekly`, `monthly`, `yearly`, or
`n_days` with `interval_days`), `repeat_every`, optional `repeat_until` and
`remaining_repetitions` (0 means unlimited). Dates accept `YYYY-MM-DD` or
RFC3339. Monthly/yearly schedules clamp to the last day of shorter months
(e.g. Jan 31 → Feb 28). Running a recurrence advances `next_date` and
deactivates it when repetitions or `repeat_until` are exhausted.

`GET /reports/summary?currency=USD` converts totals using the closest earlier
exchange rate from `exchange_rates`.

## Storage

Both SQLite and PostgreSQL use the same SQL store implementation. PostgreSQL
DSNs are standard `pgx` URLs, for example `postgres://user:pass@host:5432/mingwenfly?sslmode=disable`.
