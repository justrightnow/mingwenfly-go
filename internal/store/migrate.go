package store

import (
	"context"
	"database/sql"
)

// migrate adds columns introduced after the initial schema to existing
// databases. CREATE TABLE IF NOT EXISTS does not alter existing tables.
func (s *Store) migrate(ctx context.Context) error {
	columns := []struct {
		table, column, ddl string
	}{
		{"budgets", "active", "INTEGER NOT NULL DEFAULT 1"},
		{"budgets", "notes", "TEXT NOT NULL DEFAULT ''"},
		{"budgets", "auto_budget_type", "TEXT NOT NULL DEFAULT 'none'"},
		{"budgets", "auto_budget_amount", "TEXT NOT NULL DEFAULT ''"},
		{"budgets", "auto_budget_period", "TEXT NOT NULL DEFAULT ''"},
		{"rules", "rule_group_id", "TEXT"},
		{"rules", "stop_processing", "INTEGER NOT NULL DEFAULT 0"},
		{"rules", "any_trigger", "INTEGER NOT NULL DEFAULT 0"},
		{"rules", "triggers_json", "TEXT NOT NULL DEFAULT ''"},
		{"rules", "actions_json", "TEXT NOT NULL DEFAULT ''"},
		{"recurrences", "repeat_type", "TEXT NOT NULL DEFAULT 'n_days'"},
		{"recurrences", "repeat_every", "INTEGER NOT NULL DEFAULT 1"},
		{"recurrences", "repeat_until", "TEXT"},
		{"recurrences", "remaining_repetitions", "INTEGER NOT NULL DEFAULT 0"},
		{"accounts", "owner_id", "TEXT NOT NULL DEFAULT ''"},
		{"categories", "owner_id", "TEXT NOT NULL DEFAULT ''"},
		{"tags", "owner_id", "TEXT NOT NULL DEFAULT ''"},
		{"budgets", "owner_id", "TEXT NOT NULL DEFAULT ''"},
		{"transactions", "owner_id", "TEXT NOT NULL DEFAULT ''"},
		{"piggy_banks", "owner_id", "TEXT NOT NULL DEFAULT ''"},
		{"audit_log", "owner_id", "TEXT NOT NULL DEFAULT ''"},
		{"rules", "owner_id", "TEXT NOT NULL DEFAULT ''"},
		{"recurrences", "owner_id", "TEXT NOT NULL DEFAULT ''"},
		{"attachments", "owner_id", "TEXT NOT NULL DEFAULT ''"},
		{"rule_groups", "owner_id", "TEXT NOT NULL DEFAULT ''"},
		{"webhooks", "owner_id", "TEXT NOT NULL DEFAULT ''"},
		{"webhook_deliveries", "owner_id", "TEXT NOT NULL DEFAULT ''"},
		{"webhook_deliveries", "attempts", "INTEGER NOT NULL DEFAULT 1"},
		{"notifications", "owner_id", "TEXT NOT NULL DEFAULT ''"},
		{"transactions", "reconciled", "INTEGER NOT NULL DEFAULT 0"},
		{"transaction_links", "owner_id", "TEXT NOT NULL DEFAULT ''"},
		{"transactions", "pair_id", "TEXT NOT NULL DEFAULT ''"},
		{"users", "totp_last_used", "BIGINT NOT NULL DEFAULT 0"},
		{"mail_accounts", "provider", "TEXT NOT NULL DEFAULT 'password'"},
		{"mail_accounts", "oauth_refresh_cipher", "TEXT NOT NULL DEFAULT ''"},
		{"mail_accounts", "oauth_access_cipher", "TEXT NOT NULL DEFAULT ''"},
		{"mail_accounts", "oauth_expires_at", "TEXT"},
		{"mail_accounts", "oauth_scope", "TEXT NOT NULL DEFAULT ''"},
		{"mail_oauth_states", "code_verifier_cipher", "TEXT NOT NULL DEFAULT ''"},
	}
	for _, c := range columns {
		if err := s.ensureColumn(ctx, c.table, c.column, c.ddl); err != nil {
			return err
		}
	}
	// Legacy n_days recurrences stored interval_days and repeat_every as two
	// multiplicative factors. Fold them into repeat_every once; new writes
	// keep interval_days mirrored to repeat_every so this update is a no-op.
	if _, err := s.db.ExecContext(ctx, `UPDATE recurrences SET repeat_every = interval_days * repeat_every, interval_days = interval_days * repeat_every WHERE repeat_type='n_days' AND interval_days > 0 AND repeat_every > 0 AND interval_days <> repeat_every`); err != nil {
		return err
	}
	indexes := []string{
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_categories_owner_name ON categories(owner_id, name)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_tags_owner_name ON tags(owner_id, name)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_rule_groups_owner_name ON rule_groups(owner_id, name)`,
		`CREATE INDEX IF NOT EXISTS idx_transactions_owner_deleted_date ON transactions(owner_id, deleted_at, tx_date DESC, created_at DESC)`,
	}
	for _, table := range []string{"accounts", "categories", "tags", "budgets", "transactions", "piggy_banks", "audit_log", "rules", "recurrences", "attachments", "rule_groups", "webhooks", "webhook_deliveries", "notifications", "transaction_links"} {
		indexes = append(indexes, `CREATE INDEX IF NOT EXISTS idx_`+table+`_owner ON `+table+`(owner_id)`)
	}
	for _, statement := range indexes {
		if _, err := s.db.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) ensureColumn(ctx context.Context, table, column, ddl string) error {
	var exists bool
	if s.pg {
		err := s.db.QueryRowContext(ctx,
			`SELECT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name=$1 AND column_name=$2)`,
			table, column).Scan(&exists)
		if err != nil {
			return err
		}
	} else {
		rows, err := s.db.QueryContext(ctx, `PRAGMA table_info(`+table+`)`)
		if err != nil {
			return err
		}
		for rows.Next() {
			var cid, notNull, pk int
			var name, typ string
			var dflt sql.NullString
			if err := rows.Scan(&cid, &name, &typ, &notNull, &dflt, &pk); err != nil {
				rows.Close()
				return err
			}
			if name == column {
				exists = true
			}
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()
	}
	if exists {
		return nil
	}
	_, err := s.db.ExecContext(ctx, `ALTER TABLE `+table+` ADD COLUMN `+column+` `+ddl)
	return err
}
