package store

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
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
	scopeOwner  string
}

// ForOwner returns a shallow Store handle scoped to owner. It keeps the same
// database/transaction handles while making the tenant explicit, so background
// jobs do not need to smuggle owner IDs through context.
func (s *Store) ForOwner(owner string) *Store {
	clone := *s
	clone.scopeOwner = owner
	return &clone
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

func nullTime(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t.Format(time.RFC3339)
}
