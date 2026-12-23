package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/justrightnow/mingwenfly-go/internal/domain"
)

type ownerKey struct{}

// WithOwner scopes store operations to the given owner ID.
func WithOwner(ctx context.Context, owner string) context.Context {
	return context.WithValue(ctx, ownerKey{}, owner)
}

// OwnerFromContext returns the owner scope stored in ctx (empty when unscoped).
func OwnerFromContext(ctx context.Context) string {
	owner, _ := ctx.Value(ownerKey{}).(string)
	return owner
}

func (s *Store) owner(ctx context.Context) string {
	if s.scopeOwner != "" {
		return s.scopeOwner
	}
	return OwnerFromContext(ctx)
}

// ownerTables discovers every table carrying an owner_id column. Keeping this
// metadata-driven means new tenant tables are automatically included in
// claim/delete/migration operations.
func (s *Store) ownerTables(ctx context.Context) ([]string, error) {
	if s.pg {
		rows, err := s.query(ctx, `SELECT table_name FROM information_schema.columns WHERE table_schema=current_schema() AND column_name='owner_id' ORDER BY table_name`)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out []string
		for rows.Next() {
			var name string
			if err := rows.Scan(&name); err != nil {
				return nil, err
			}
			out = append(out, name)
		}
		return out, rows.Err()
	}
	rows, err := s.query(ctx, `SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' ORDER BY name`)
	if err != nil {
		return nil, err
	}
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			rows.Close()
			return nil, err
		}
		names = append(names, name)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	var out []string
	for _, name := range names {
		cols, err := s.query(ctx, `PRAGMA table_info(`+name+`)`)
		if err != nil {
			return nil, err
		}
		hasOwner := false
		for cols.Next() {
			var cid, notNull, pk int
			var col, typ string
			var dflt sql.NullString
			if err := cols.Scan(&cid, &col, &typ, &notNull, &dflt, &pk); err != nil {
				cols.Close()
				return nil, err
			}
			if col == "owner_id" {
				hasOwner = true
			}
		}
		if err := cols.Err(); err != nil {
			cols.Close()
			return nil, err
		}
		cols.Close()
		if hasOwner {
			out = append(out, name)
		}
	}
	return out, nil
}

// ClaimUnownedData assigns legacy rows without an owner to the given user.
func (s *Store) ClaimUnownedData(ctx context.Context, ownerID string) error {
	if ownerID == "" {
		return nil
	}
	tables, err := s.ownerTables(ctx)
	if err != nil {
		return err
	}
	for _, table := range tables {
		if err := s.exec(ctx, `UPDATE `+table+` SET owner_id=? WHERE owner_id=''`, ownerID); err != nil {
			return err
		}
	}
	return nil
}

// GetUser returns a user profile by ID.
func (s *Store) GetUser(ctx context.Context, id string) (domain.User, error) {
	var u domain.User
	var totp int
	var created string
	err := s.queryRow(ctx, `SELECT id,email,role,totp_enabled,created_at FROM users WHERE id=?`, id).
		Scan(&u.ID, &u.Email, &u.Role, &totp, &created)
	if err != nil {
		return domain.User{}, err
	}
	u.TOTPEnabled = totp != 0
	u.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	return u, nil
}

// ListUsers returns all users.
func (s *Store) ListUsers(ctx context.Context) ([]domain.User, error) {
	rows, err := s.query(ctx, `SELECT id,email,role,totp_enabled,created_at FROM users ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.User
	for rows.Next() {
		var u domain.User
		var totp int
		var created string
		if err := rows.Scan(&u.ID, &u.Email, &u.Role, &totp, &created); err != nil {
			return nil, err
		}
		u.TOTPEnabled = totp != 0
		u.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
		out = append(out, u)
	}
	return out, rows.Err()
}

// UpdateUserRole changes a user's role atomically and refuses to demote the
// last admin even under concurrent admin changes.
func (s *Store) UpdateUserRole(ctx context.Context, id, role string) error {
	if role != "admin" && role != "user" {
		return errors.New("role must be admin or user")
	}
	return s.withTx(ctx, func(tx *Store) error {
		if err := tx.lockTable(ctx, "users"); err != nil {
			return err
		}
		query := `SELECT role FROM users WHERE id=?`
		if tx.pg {
			query += ` FOR UPDATE`
		}
		var current string
		if err := tx.queryRow(ctx, query, id).Scan(&current); err != nil {
			return err
		}
		if current == "admin" && role != "admin" {
			var admins int
			if err := tx.queryRow(ctx, `SELECT COUNT(*) FROM users WHERE role='admin'`).Scan(&admins); err != nil {
				return err
			}
			if admins <= 1 {
				return errors.New("cannot demote the last admin")
			}
		}
		return tx.exec(ctx, `UPDATE users SET role=? WHERE id=?`, role, id)
	})
}

// DeleteUser removes a user and revokes their tokens atomically.
func (s *Store) DeleteUser(ctx context.Context, id string) error {
	return s.DeleteUserAccount(ctx, id, false)
}

// DeleteUserAccount removes a user, their tokens and optionally all owned data
// in one transaction while enforcing the last-admin invariant.
func (s *Store) DeleteUserAccount(ctx context.Context, id string, deleteData bool) error {
	return s.withTx(ctx, func(tx *Store) error {
		if err := tx.lockTable(ctx, "users"); err != nil {
			return err
		}
		query := `SELECT role FROM users WHERE id=?`
		if tx.pg {
			query += ` FOR UPDATE`
		}
		var role string
		if err := tx.queryRow(ctx, query, id).Scan(&role); err != nil {
			return err
		}
		if role == "admin" {
			var admins int
			if err := tx.queryRow(ctx, `SELECT COUNT(*) FROM users WHERE role='admin'`).Scan(&admins); err != nil {
				return err
			}
			if admins <= 1 {
				return errors.New("cannot delete the last admin")
			}
		}
		if deleteData {
			if err := tx.DeleteUserData(ctx, id); err != nil {
				return err
			}
		}
		if err := tx.exec(ctx, `DELETE FROM api_tokens WHERE user_id=?`, id); err != nil {
			return err
		}
		if err := tx.exec(ctx, `DELETE FROM users WHERE id=?`, id); err != nil {
			return err
		}
		return nil
	})
}

// DeleteUserData removes all finance data owned by a user.
func (s *Store) DeleteUserData(ctx context.Context, ownerID string) error {
	if ownerID == "" {
		return errors.New("owner id is required")
	}
	if err := s.exec(ctx, `DELETE FROM transaction_tags WHERE transaction_id IN (SELECT id FROM transactions WHERE owner_id=?)`, ownerID); err != nil {
		return err
	}
	tables, err := s.ownerTables(ctx)
	if err != nil {
		return err
	}
	for _, table := range tables {
		if err := s.exec(ctx, `DELETE FROM `+table+` WHERE owner_id=?`, ownerID); err != nil {
			return err
		}
	}
	return nil
}
