# mingwenfly-go

[![Go](https://github.com/justrightnow/mingwenfly-go/actions/workflows/ci.yml/badge.svg)](https://github.com/justrightnow/mingwenfly-go/actions/workflows/ci.yml)

A lightweight, self-hosted personal finance manager rewritten in Go. Inspired by Firefly III, designed for simple deployment and an API-first architecture.

[中文文档 / Chinese README](README.md)

> Status: active rewrite. The current milestone implements accounts, transactions, transfers, balances, categories, tags, budgets, CSV import/export, rules, recurrences, reports, transaction links, reconciliation, transaction splits, auto-budgets and available budgets, piggy banks, an audit log, authentication, multi-user isolation, webhooks, notifications, and SQLite/PostgreSQL storage.

## Goals

- Single Go binary for the backend.
- SQLite for personal installs, PostgreSQL for larger deployments.
- Decimal-safe money handling and double-entry consistency checks.
- Compatible concepts with Firefly III: accounts, transactions, transfers, budgets, categories, tags.
- Simple REST JSON API for future web/mobile clients.
- Optional React frontend served as static files.
- Built-in OpenAPI 3 document at `/openapi.json`.

## Quick start

```bash
cp .env.example .env
go run ./cmd/server
```

The API listens on `:8080` by default.

## Web admin UI

A React + TypeScript admin interface lives in `web/` and covers accounts,
transactions, reports, budgets, rules, recurring transactions, webhooks, and
in-app notifications.

```bash
# development: Vite dev server on :5173, proxies /api to :8080
cd web && npm install && npm run dev

# production: build static assets into web/dist, then run the Go server
make web
go run ./cmd/server
```

When `STATIC_DIR` is empty the server automatically serves `web/dist` if it
exists, with SPA fallback for client-side routes such as `/accounts`.

Health check:

```bash
curl http://localhost:8080/healthz
```

Open the admin UI at `http://localhost:8080/` or inspect the API document
at `http://localhost:8080/openapi.json`.

By default, local development runs without authentication. Set both
`BOOTSTRAP_EMAIL` and `BOOTSTRAP_PASSWORD` to require a bearer token. Sending
`Authorization: Bearer email:password` is deprecated and will be removed in
v1.0; register a user and call `POST /api/v1/auth/login` to obtain a long-lived
token instead.

## On-chain wallet tracking

The read-only On-chain Wallet page tracks an Ethereum address (default
`0xC2fFc1Ad6Ce607175D3Ace3bCB88806892faBFbD`) and shows its ETH balance, nonce,
and native ETH transfers. It uses `ONCHAIN_RPC_URL` (public default) and
accepts an arbitrary address in the UI. Transfers are indexed locally
(one `data/onchain-index-<address>.json` file per address by default); the
first scan covers a bounded recent block window and later requests only scan
new blocks. The observation view never writes to the double-entry ledger.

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
| `BOOTSTRAP_EMAIL` | empty | Bootstrap administrator email (also enables auth; legacy token deprecated) |
| `BOOTSTRAP_PASSWORD` | empty | Bootstrap administrator password (legacy token deprecated) |
| `WEBHOOK_URL` | empty | Deprecated legacy webhook endpoint (use database webhooks) |
| `WEBHOOK_SECRET` | empty | Deprecated legacy `X-Webhook-Secret` value |
| `UPLOAD_DIR` | `data/uploads` | Attachment storage directory |
| `ONCHAIN_RPC_URL` | public Ethereum RPC | Optional JSON-RPC endpoint for wallet tracking |
| `ONCHAIN_ADDRESS` | `0xC2fFc1Ad6Ce607175D3Ace3bCB88806892faBFbD` | Default address for the on-chain wallet page |
| `ONCHAIN_CACHE_FILE` | `data/onchain-index-<address>.json` | Local transfer index file (set explicitly for a single fixed path) |
| `MAIL_SECRET_KEY` | empty | Encryption key for mailbox passwords and OAuth tokens; uses the key file when empty |
| `MAIL_KEY_FILE` | `data/mail.key` | Local mailbox encryption key file (generated with mode 0600) |
| `MAIL_SYNC_INTERVAL` | `15m` | Background mailbox sync interval; `0` disables automatic sync |
| `RECURRENCE_SYNC_INTERVAL` | `15m` | Background recurrence execution interval; `0` disables automatic execution |
| `GOOGLE_OAUTH_CLIENT_ID` | empty | Gmail OAuth client ID |
| `GOOGLE_OAUTH_CLIENT_SECRET` | empty | Gmail OAuth client secret |
| `MICROSOFT_OAUTH_CLIENT_ID` | empty | Outlook/Microsoft OAuth client ID |
| `MICROSOFT_OAUTH_CLIENT_SECRET` | empty | Outlook/Microsoft OAuth client secret |
| `MAIL_OAUTH_REDIRECT_URL` | derived from request host | OAuth callback URL (register with the provider) |
| `MAIL_OAUTH_FRONTEND_URL` | empty | SPA base URL after OAuth callback; relative `/mail` when empty |

Gmail/Outlook mailbox sync requires an OAuth app in Google Cloud / Microsoft Entra; register the callback URL (default `http://<host>/api/v1/mail/oauth/callback`, overridable with `MAIL_OAUTH_REDIRECT_URL`) as an allowed redirect URI. See [`docs/api.md`](docs/api.md) for the endpoints.

Deprecated configuration, legacy API fields and their v1.0 removal plan are
documented in [`docs/deprecations.md`](docs/deprecations.md).

## Releases

Prebuilt archives for Linux, macOS and Windows (amd64/arm64) are attached to
[GitHub Releases](https://github.com/justrightnow/mingwenfly-go/releases). Each
archive contains the `mingwenfly` binary, the built web UI (`web/dist`), the
example environment file and the license.

```bash
tar -xzf mingwenfly_vX.Y.Z_linux_amd64.tar.gz
cd mingwenfly_vX.Y.Z_linux_amd64
cp .env.example .env
./mingwenfly --version
./mingwenfly
```

`GET /healthz` reports the running version, and the Docker image embeds the
built frontend as well.

## Deployment

Build the container and start it with Docker Compose:

```bash
make docker-up
```

A minimal Kubernetes manifest is in `k8s/deployment.yaml`. SQLite backup and
restore helpers are available via `make backup` and `make restore FILE=...`.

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

Items 1–10 are implemented in the current milestone, including OpenAPI,
transaction links, reconciliation workflow, transaction splits, auto-budgets,
webhook retries/redelivery and per-user data isolation. Remaining gaps are tracked in
[`docs/firefly-parity.md`](docs/firefly-parity.md).

## License

AGPL-3.0-or-later. This project is a clean-room rewrite inspired by Firefly III concepts and does not copy its source code.
