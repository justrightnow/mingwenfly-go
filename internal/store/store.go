package store

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	_ "modernc.org/sqlite"
)

//go:embed schema.sql
var schema string

// Store persists finance data.
type Store struct {
	db          *sql.DB
	tx          *sql.Tx
	pg          bool
	requireAuth bool
}

func Open(ctx context.Context, driver, dsn string) (*Store, error) {
	switch driver {
	case "sqlite":
		if dsn != ":memory:" {
			if err := os.MkdirAll(filepath.Dir(dsn), 0o755); err != nil {
				return nil, fmt.Errorf("create data dir: %w", err)
			}
		}
		db, err := sql.Open("sqlite", dsn)
		if err != nil {
			return nil, err
		}
		db.SetMaxOpenConns(1)
		if _, err := db.ExecContext(ctx, schema); err != nil {
			return nil, fmt.Errorf("init sqlite schema: %w", err)
		}
		st := &Store{db: db}
		if err := st.migrate(ctx); err != nil {
			return nil, fmt.Errorf("migrate sqlite schema: %w", err)
		}
		return st, nil
	case "postgres":
		db, err := sql.Open("pgx", dsn)
		if err != nil {
			return nil, err
		}
		if _, err := db.ExecContext(ctx, schema); err != nil {
			return nil, fmt.Errorf("init postgres schema: %w", err)
		}
		st := &Store{db: db, pg: true}
		if err := st.migrate(ctx); err != nil {
			return nil, fmt.Errorf("migrate postgres schema: %w", err)
		}
		return st, nil
	default:
		return nil, fmt.Errorf("unknown DB_DRIVER %q", driver)
	}
}

func (s *Store) Close() {
	if s.db != nil {
		_ = s.db.Close()
	}
}

func (s *Store) exec(ctx context.Context, query string, args ...any) error {
	query = s.bind(query)
	if s.tx != nil {
		_, err := s.tx.ExecContext(ctx, query, args...)
		return err
	}
	_, err := s.db.ExecContext(ctx, query, args...)
	return err
}

// withTx runs fn against a Store bound to one SQL transaction. Nested calls
// reuse the active transaction. SQLite has a single connection, so this also
// serializes concurrent writers there; Postgres callers additionally lock rows
// with FOR UPDATE where read-modify-write invariants depend on it.
func (s *Store) withTx(ctx context.Context, fn func(*Store) error) error {
	if s.tx != nil {
		return fn(s)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	bound := *s
	bound.tx = tx
	if err := fn(&bound); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

// lockTable serializes rare schema-level user mutations on Postgres. SQLite
// transactions already hold the single writer connection.
func (s *Store) lockTable(ctx context.Context, table string) error {
	if !s.pg {
		return nil
	}
	_, err := s.tx.ExecContext(ctx, `LOCK TABLE `+table+` IN EXCLUSIVE MODE`)
	return err
}

func (s *Store) bind(query string) string {
	if !s.pg {
		return query
	}
	var b strings.Builder
	b.Grow(len(query) + 8)
	n := 0
	inSingle := false
	inDouble := false
	for i := 0; i < len(query); i++ {
		c := query[i]
		if inSingle {
			b.WriteByte(c)
			if c == '\'' {
				if i+1 < len(query) && query[i+1] == '\'' {
					i++
					b.WriteByte(query[i])
				} else {
					inSingle = false
				}
			}
			continue
		}
		if inDouble {
			b.WriteByte(c)
			if c == '"' {
				if i+1 < len(query) && query[i+1] == '"' {
					i++
					b.WriteByte(query[i])
				} else {
					inDouble = false
				}
			}
			continue
		}
		switch c {
		case '\'':
			inSingle = true
			b.WriteByte(c)
		case '"':
			inDouble = true
			b.WriteByte(c)
		case '?':
			n++
			b.WriteByte('$')
			b.WriteString(strconv.Itoa(n))
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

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

func nullTime(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t.Format(time.RFC3339)
}

func (s *Store) query(ctx context.Context, q string, args ...any) (*sql.Rows, error) {
	if s.tx != nil {
		return s.tx.QueryContext(ctx, s.bind(q), args...)
	}
	return s.db.QueryContext(ctx, s.bind(q), args...)
}

func (s *Store) queryRow(ctx context.Context, q string, args ...any) *sql.Row {
	if s.tx != nil {
		return s.tx.QueryRowContext(ctx, s.bind(q), args...)
	}
	return s.db.QueryRowContext(ctx, s.bind(q), args...)
}

func nullString(s string) any {
	if s == "" {
		return nil
	}
	return s
}
