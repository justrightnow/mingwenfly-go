# Firefly III parity checklist

Comparison of `mingwenfly-go` against Firefly III features, ordered by the
project's own priority list (Plan A: lightweight Firefly III-compatible rewrite).

Status legend: ✅ implemented, 🟡 partial, ⬜ not yet implemented.

## 1. Accounts, transactions, transfers, balances

- ✅ Account CRUD with types asset/cash/expense/revenue/liability
- ✅ Withdrawal, deposit, transfer, opening balance
- ✅ Balance updates and insufficient-funds check on `/transfers`
- ✅ Additional Firefly account types (debt, loan, mortgage, credit card)
- ✅ Reconciliation transaction type
- ✅ Soft delete / restore with balance reversal (whole group)
- ✅ Transaction splits (multiple balanced pairs in one group via `splits` array)
- ✅ Transaction links (refund, related, etc.)
- ✅ Reconciliation workflow / cleared vs reconciled state (`POST /transactions/{id}/reconcile`, `PUT /transactions/{id}`)

## 2. Categories, tags, budgets

- ✅ Category CRUD
- ✅ Tag CRUD and transaction tagging
- ✅ Budget CRUD
- ✅ Budget limits per period, active flag and notes
- ✅ Budget spent / remaining / percentage report (`GET /reports/budgets`)
- ✅ Category and tag detail endpoints
- ✅ Auto-budget reset periods and available budget endpoint (`GET /available-budgets`)

## 3. Double-entry consistency checks

- ✅ Balanced account movements on create
- ✅ `GET /api/v1/ledger/check` consistency report
- ✅ Reject non-positive amounts and self-transfers
- ✅ Group soft delete / restore balance reversal
- ✅ Repair/recalculate endpoint (`POST /ledger/repair`)

## 4. CSV import/export

- ✅ CSV import/export with expanded columns (budget, notes, external id, cleared, tags)
- ✅ Flexible column mapping and Firefly III style headers (id or name resolution)
- ✅ Duplicate detection and import summary (created categories/tags, skipped duplicates, row errors)
- ✅ Filtered export (same filters as transaction listing, one row per group)

## 5. Rules engine

- ✅ Multiple triggers and actions per rule (legacy single fields still supported)
- ✅ Operators: equals, not_equals, contains, not_contains, starts_with, ends_with, regex, numeric comparisons, before/after, is_empty/is_not_empty
- ✅ Actions: category, budget, description, notes, add/remove tag, cleared, reconciled, stop_processing
- ✅ Rule groups applied to rule evaluation (inactive groups skipped)
- ✅ Run rules against existing transactions (`POST /rules/run`, dry-run supported)

## 6. Recurring transactions

- ✅ Recurrences with manual run and `GET /recurrences/{id}`
- ✅ Daily/weekly/monthly/yearly repeat types with `repeat_every` and calendar clamping
- ✅ Repeat-until date and remaining repetitions
- ✅ Run all due recurrences with catch-up (`POST /recurrences/run-due`)

## 7. Reports

- ✅ Summary, category and monthly reports
- ✅ Currency conversion for summary
- ✅ Date range filters on summary, categories, monthly, budgets and new reports
- ✅ Account, tag and budget reports
- ✅ Net worth trend report (`GET /reports/net-worth`, month/day intervals)

## 8. REST API

- ✅ REST JSON API and OpenAPI 3 document
- ✅ List filtering, pagination (`limit`, `offset`), sorting and search on main list endpoints
- ✅ `X-Total-Count` header for list responses
- ✅ User profile endpoint and user management

## 9. Webhooks and notifications

- ✅ Multiple webhooks with event subscriptions and wildcards
- ✅ Delivery log (`GET /webhooks/{id}/deliveries`) and test endpoint
- ✅ In-app notifications (`GET /notifications`, read/read-all/delete) with recurrence and budget alerts
- ✅ Manual redelivery endpoint (`POST /webhooks/{id}/deliveries/{deliveryID}/redeliver`)
- ✅ Automatic retry with backoff (up to 3 attempts; `attempts` recorded per delivery) and legacy env webhook retained

## 10. Multi-user and permissions

- ✅ Users, bcrypt passwords, bearer tokens, TOTP, API tokens
- ✅ Per-user data isolation via owner_id scoping (reports, ledger checks, webhooks, notifications)
- ✅ Admin / user roles and user management endpoints (`/users`)
- ✅ First user becomes admin, later registrations become regular users
- ✅ `GET /auth/me` profile endpoint; first admin claims legacy unowned data
