package store

import (
	"context"

	"github.com/google/uuid"
	"github.com/justrightnow/mingwenfly-go/internal/domain"
)

func (s *Store) CreateCategory(ctx context.Context, c domain.Category) (domain.Category, error) {
	if c.ID == "" {
		c.ID = uuid.NewString()
	}
	return c, s.exec(ctx, `INSERT INTO categories(id,owner_id,name) VALUES (?,?,?)`, c.ID, s.owner(ctx), c.Name)
}

func (s *Store) ListCategories(ctx context.Context) ([]domain.Category, error) {
	rows, err := s.query(ctx, `SELECT id,name FROM categories WHERE owner_id=? ORDER BY name`, s.owner(ctx))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Category
	for rows.Next() {
		var c domain.Category
		if err := rows.Scan(&c.ID, &c.Name); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) CreateTag(ctx context.Context, t domain.Tag) (domain.Tag, error) {
	if t.ID == "" {
		t.ID = uuid.NewString()
	}
	return t, s.exec(ctx, `INSERT INTO tags(id,owner_id,name) VALUES (?,?,?)`, t.ID, s.owner(ctx), t.Name)
}

func (s *Store) ListTags(ctx context.Context) ([]domain.Tag, error) {
	rows, err := s.query(ctx, `SELECT id,name FROM tags WHERE owner_id=? ORDER BY name`, s.owner(ctx))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Tag
	for rows.Next() {
		var t domain.Tag
		if err := rows.Scan(&t.ID, &t.Name); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) GetCategory(ctx context.Context, id string) (domain.Category, error) {
	var c domain.Category
	err := s.queryRow(ctx, `SELECT id,name FROM categories WHERE id=? AND owner_id=?`, id, s.owner(ctx)).Scan(&c.ID, &c.Name)
	return c, err
}

func (s *Store) UpdateCategory(ctx context.Context, c domain.Category) (domain.Category, error) {
	return c, s.exec(ctx, `UPDATE categories SET name=? WHERE id=? AND owner_id=?`, c.Name, c.ID, s.owner(ctx))
}

func (s *Store) DeleteCategory(ctx context.Context, id string) error {
	return s.withTx(ctx, func(tx *Store) error {
		if err := tx.exec(ctx, `UPDATE transactions SET category_id=NULL WHERE owner_id=? AND category_id=?`, s.owner(ctx), id); err != nil {
			return err
		}
		if err := tx.exec(ctx, `UPDATE recurrences SET category_id=NULL WHERE owner_id=? AND category_id=?`, s.owner(ctx), id); err != nil {
			return err
		}
		return tx.exec(ctx, `DELETE FROM categories WHERE id=? AND owner_id=?`, id, s.owner(ctx))
	})
}

func (s *Store) GetTag(ctx context.Context, id string) (domain.Tag, error) {
	var t domain.Tag
	err := s.queryRow(ctx, `SELECT id,name FROM tags WHERE id=? AND owner_id=?`, id, s.owner(ctx)).Scan(&t.ID, &t.Name)
	return t, err
}

func (s *Store) UpdateTag(ctx context.Context, t domain.Tag) (domain.Tag, error) {
	return t, s.exec(ctx, `UPDATE tags SET name=? WHERE id=? AND owner_id=?`, t.Name, t.ID, s.owner(ctx))
}

func (s *Store) DeleteTag(ctx context.Context, id string) error {
	return s.withTx(ctx, func(tx *Store) error {
		if err := tx.exec(ctx, `DELETE FROM transaction_tags WHERE tag_id=? AND transaction_id IN (SELECT id FROM transactions WHERE owner_id=?)`, id, s.owner(ctx)); err != nil {
			return err
		}
		return tx.exec(ctx, `DELETE FROM tags WHERE id=? AND owner_id=?`, id, s.owner(ctx))
	})
}
