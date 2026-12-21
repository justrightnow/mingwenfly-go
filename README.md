# mingwenfly-go

[![Go](https://github.com/justrightnow/mingwenfly-go/actions/workflows/ci.yml/badge.svg)](https://github.com/justrightnow/mingwenfly-go/actions/workflows/ci.yml)

A lightweight, self-hosted personal finance manager rewritten in Go. Inspired by Firefly III, designed for simple deployment and an API-first architecture.

> Status: early-stage rewrite. The first milestone implements accounts, transactions, transfers, balances, categories, tags, budgets, CSV import/export, and SQLite/PostgreSQL storage.

## Goals

- Single Go binary for the backend.
- SQLite for personal installs, PostgreSQL for larger deployments.
- Decimal-safe money handling and double-entry consistency checks.
- Compatible concepts with Firefly III: accounts, transactions, transfers, budgets, categories, tags.
- Simple REST JSON API for future web/mobile clients.
- Optional React frontend served as static files.

## Quick start

```bash
cp .env.example .env
go run ./cmd/server
```

The API listens on `:8080` by default. Health check:

```bash
curl http://localhost:8080/healthz
```

Create an asset account:

```bash
curl -X POST http://localhost:8080/api/v1/accounts \
  -H 'Content-Type: application/json' \
  -d '{"name":"Wallet","type":"asset","currency":"CNY","initial_balance":"1000.00"}'
```

List accounts:

```bash
curl http://localhost:8080/api/v1/accounts
```

## Configuration

| Variable | Default | Description |
|---|---|---|
| `PORT` | `8080` | HTTP listen port |
| `DB_DRIVER` | `sqlite` | `sqlite` or `postgres` |
| `DB_DSN` | `data/mingwenfly.db` | SQLite path or PostgreSQL DSN |
| `CORS_ORIGIN` | `*` | Allowed browser origin |
| `STATIC_DIR` | empty | Optional directory containing built frontend files |

## Roadmap

1. Accounts, transactions, transfers, balances
2. Categories, tags, budgets
3. Double-entry consistency checks
4. CSV import/export
5. Rule engine
6. Recurring transactions
7. Reports
8. REST API clients and OpenAPI
9. Webhooks and notifications
10. Multi-user and permissions

## License

AGPL-3.0-or-later. This project is a clean-room rewrite inspired by Firefly III concepts and does not copy its source code.
