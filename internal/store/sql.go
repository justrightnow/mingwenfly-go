package store

import (
	"context"
	"database/sql"

	"github.com/jmoiron/sqlx"
)

func (s *Store) exec(ctx context.Context, query string, args ...any) error {
	query = s.bind(query)
	if s.tx != nil {
		_, err := s.tx.ExecContext(ctx, query, args...)
		return err
	}
	_, err := s.db.ExecContext(ctx, query, args...)
	return err
}

func (s *Store) bind(query string) string {
	if !s.pg {
		return query
	}
	return sqlx.Rebind(sqlx.DOLLAR, query)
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
