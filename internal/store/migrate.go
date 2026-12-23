package store

import "context"

// migrate creates indexes for a fresh schema. Table-specific columns live in
// schema.sql; schema evolution for existing databases is intentionally not
// handled here (see docs/architecture.md).
func (s *Store) migrate(ctx context.Context) error {
	indexes := []string{
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_categories_owner_name ON categories(owner_id, name)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_tags_owner_name ON tags(owner_id, name)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_rule_groups_owner_name ON rule_groups(owner_id, name)`,
		`CREATE INDEX IF NOT EXISTS idx_transactions_owner_deleted_date ON transactions(owner_id, deleted_at, tx_date DESC, created_at DESC)`,
	}
	tables, err := s.ownerTables(ctx)
	if err != nil {
		return err
	}
	for _, table := range tables {
		indexes = append(indexes, `CREATE INDEX IF NOT EXISTS idx_`+table+`_owner ON `+table+`(owner_id)`)
	}
	for _, statement := range indexes {
		if _, err := s.db.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}
