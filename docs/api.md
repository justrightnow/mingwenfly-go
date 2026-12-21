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
- `GET /reports/summary`

Amounts are decimal strings to avoid floating-point errors. Each transaction request creates two journal lines and updates both account balances.
