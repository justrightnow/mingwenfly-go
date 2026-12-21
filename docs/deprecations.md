# Deprecations and migration plan

This document tracks compatibility layers kept during v0.2.x and how they will
be removed in the next major release (v1.0). Nothing listed here is removed in
v0.2.x; deprecation warnings are logged at startup where applicable.

## Summary

| Feature | Status in v0.2.x | Replacement | Planned removal |
| --- | --- | --- | --- |
| `WEBHOOK_URL`, `WEBHOOK_SECRET` environment variables | Accepted, startup warning logged | Database webhooks via `POST /api/v1/webhooks` | v1.0 |
| `email:password` bootstrap Bearer token | Accepted when bootstrap credentials are configured, startup warning logged | `POST /api/v1/auth/register` + `POST /api/v1/auth/login` | v1.0 (token format; see auth note below) |
| Rule legacy single-trigger fields (`field`, `operator`, `value`, `action_field`, `action_value`) and matching DB columns | Read/written for compatibility; `triggers`/`actions` win when both are sent | `triggers` and `actions` arrays | v1.0 (API fields and DB columns) |
| Recurrence `interval_days` | Mirrored from `repeat_every` for `n_days`; legacy rows folded during migration | `repeat_type` + `repeat_every` | v1.0 (API field and DB column) |
| `owner_id` default `''` and `ClaimUnownedData` | Used when the first admin registers on upgraded databases | Explicit owner assignment on upgrade | v1.0 (keep upgrade path until then) |
| Manual dual schema (`schema.sql` + `schema_postgres.sql`) with `ensureColumn` | Current migration mechanism | Versioned migrations in a future release | Not scheduled; see schema note |

## Environment webhook

- **Deprecated:** `WEBHOOK_URL` / `WEBHOOK_SECRET`.
- **Replacement:** create a webhook through `POST /api/v1/webhooks` (supports
  event subscriptions, delivery logs, automatic retries, manual redelivery and
  `X-Webhook-Secret`).
- **Migration:**
  1. Call `GET /api/v1/webhook-events` to inspect event names.
  2. Create a webhook with `POST /api/v1/webhooks` using the same URL/secret and
     an empty `events` list to receive all events.
  3. Verify with `POST /api/v1/webhooks/{id}/test`.
  4. Remove `WEBHOOK_URL` and `WEBHOOK_SECRET` from the environment.
- Until v1.0, both paths deliver events; if both are configured the same event
  may be delivered twice.

## Bootstrap authentication

- **Deprecated:** sending `Authorization: Bearer email:password` using
  `BOOTSTRAP_EMAIL` / `BOOTSTRAP_PASSWORD`.
- **Replacement:** `POST /api/v1/auth/register` for the first admin and
  `POST /api/v1/auth/login` for a long-lived Bearer token. API tokens can be
  created with `POST /api/v1/auth/tokens`.
- **Migration:** register a user (the first user becomes `admin`), log in, and
  replace `email:password` in clients with the returned token.
- **Auth note:** in v0.2.x the bootstrap credentials are also what enables
  mandatory authentication (`authEnabled`). Before removing them in v1.0, an
  explicit auth enablement setting (or automatic enablement once a user exists)
  will be introduced so deployments do not silently lose authentication.

## Rule legacy fields

- **Deprecated:** request/response fields `field`, `operator`, `value`,
  `action_field`, `action_value`, and the matching database columns on `rules`.
- **Replacement:** `triggers` (`[{field, operator, value}]`) and `actions`
  (`[{field, value}]`).
- **Behavior in v0.2.x:**
  - New requests should send `triggers`/`actions`. If both new and legacy fields
    are present, `triggers`/`actions` are authoritative.
  - Legacy-only requests are still accepted and converted to a single
    trigger/action.
  - Responses continue to mirror the first trigger/action into the legacy fields
    for older clients.
- **v1.0 migration:** backfill `triggers_json`/`actions_json` from legacy columns
  where they are empty, keep JSON columns as the source of truth, then drop the
  legacy columns and stop returning the legacy fields.

## Recurrence `interval_days`

- **Deprecated:** `interval_days` in requests/responses and the `interval_days`
  database column.
- **Replacement:** `repeat_type` (`daily|weekly|monthly|yearly|n_days`) and
  `repeat_every`.
- **Behavior in v0.2.x:** `repeat_every` is authoritative. For `n_days`,
  `interval_days` is kept mirrored to `repeat_every`. Legacy `n_days` rows that
  stored both as multiplicative factors are folded once during `migrate()`
  (`repeat_every = interval_days * repeat_every`, then
  `interval_days = repeat_every`).
- **v1.0 migration:** verify every client sends `repeat_type`/`repeat_every`,
  then drop `interval_days` from the API and schema.

## Legacy ownership and schema evolution

- `ClaimUnownedData` and `owner_id DEFAULT ''` exist so databases created before
  multi-user support keep working when the first admin registers. Keep them
  through v1.0; removing them requires an explicit upgrade command that assigns
  or deletes unowned rows first.
- `schema.sql` and `schema_postgres.sql` are maintained in parallel and
  `migrate()` uses `ensureColumn` for incremental changes. When versioned
  migrations are introduced, snapshot the current schema as the baseline and
  preserve the `ensureColumn` path for existing databases.

## v1.0 removal checklist

- [ ] Remove `WEBHOOK_URL`/`WEBHOOK_SECRET` handling and startup warning.
- [ ] Introduce explicit auth enablement; remove `email:password` bootstrap
      token parsing while keeping a documented way to require authentication.
- [ ] Drop rule legacy API fields and DB columns after backfilling JSON columns.
- [ ] Drop `interval_days` from recurrence API and schema.
- [ ] Review `ClaimUnownedData`/`owner_id DEFAULT ''` removal with an upgrade
      migration for pre-multi-user databases.
- [ ] Decide whether to replace dual schemas/`ensureColumn` with versioned
      migrations.
