# API overview

Base path: `/api/v1`

- `GET /meta/types` — supported account and transaction types
- `POST /accounts` — create account
- `GET /accounts` — list accounts
- `DELETE /accounts/{id}` — delete account
- `POST /categories`, `GET /categories`
- `POST /tags`, `GET /tags`
- `POST /budgets`, `GET /budgets`
- `POST /transactions`, `GET /transactions`
- `GET /transactions/{id}`, `DELETE /transactions/{id}` (reverses account balances)
- `POST /accounts/{id}/balance` — signed manual balance adjustment
- `POST /transactions/import` — import CSV rows; creates two balanced journal lines per row
- `GET /transactions/export` — export journal lines as CSV
- `POST /rules`, `GET /rules`, `POST /rules/test`
- `POST /recurrences`, `GET /recurrences`, `POST /recurrences/{id}/run`
- `POST /piggy-banks`, `GET /piggy-banks`, `POST /piggy-banks/{id}/deposit`, `POST /piggy-banks/{id}/withdraw`
- `GET /audit-log`
- `GET /reports/summary`
- `GET /reports/categories` — income and expense totals by category
- `GET /reports/monthly` — income and expense totals by month
- `POST /auth/register`, `POST /auth/login`, `POST /auth/tokens`

Amounts are decimal strings to avoid floating-point errors. Each transaction request creates two journal lines and updates both account balances.

Authentication is enabled when `BOOTSTRAP_EMAIL` and `BOOTSTRAP_PASSWORD` are
configured. Send `Authorization: Bearer <token>` on API requests. During initial
bootstrap, `<token>` may be `email:password`; use `POST /auth/login` to obtain a
long-lived token. `/healthz` remains public.

Webhook events use JSON with `event`, `payload`, and `sent_at`. Transaction
creation emits `transaction.created`; recurrence execution emits
`recurrence.executed`.

A generated OpenAPI 3 document is available at `/openapi.json`.

Transaction requests accept `external_id`, `notes`, `piggy_bank_id`, `cleared`,
and `recurrence_id`, which preserve Firefly III-compatible metadata including
Pocketmoney import identifiers.
