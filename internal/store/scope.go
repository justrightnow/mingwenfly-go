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
	return OwnerFromContext(ctx)
}

// ClaimUnownedData assigns legacy rows without an owner to the given user.
func (s *Store) ClaimUnownedData(ctx context.Context, ownerID string) error {
	if ownerID == "" {
		return nil
	}
	tables := []string{
		"accounts", "categories", "tags", "budgets", "transactions", "piggy_banks",
		"audit_log", "rules", "recurrences", "attachments", "rule_groups",
		"transaction_links", "webhooks", "webhook_deliveries", "notifications",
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

// UpdateUserRole changes a user's role.
func (s *Store) UpdateUserRole(ctx context.Context, id, role string) error {
	if role != "admin" && role != "user" {
		return errors.New("role must be admin or user")
	}
	return s.exec(ctx, `UPDATE users SET role=? WHERE id=?`, role, id)
}

// DeleteUser removes a user and revokes their tokens.
func (s *Store) DeleteUser(ctx context.Context, id string) error {
	if err := s.exec(ctx, `DELETE FROM api_tokens WHERE user_id=?`, id); err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx, s.bind(`DELETE FROM users WHERE id=?`), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// DeleteUserData removes all finance data owned by a user.
func (s *Store) DeleteUserData(ctx context.Context, ownerID string) error {
	if ownerID == "" {
		return errors.New("owner id is required")
	}
	tables := []string{
		"transaction_tags", "transactions", "accounts", "categories", "tags", "budgets",
		"piggy_banks", "audit_log", "rules", "recurrences", "attachments", "rule_groups",
		"transaction_links", "webhook_deliveries", "webhooks", "notifications",
	}
	for _, table := range tables {
		if table == "transaction_tags" {
			if err := s.exec(ctx, `DELETE FROM transaction_tags WHERE transaction_id IN (SELECT id FROM transactions WHERE owner_id=?)`, ownerID); err != nil {
				return err
			}
			continue
		}
		if err := s.exec(ctx, `DELETE FROM `+table+` WHERE owner_id=?`, ownerID); err != nil {
			return err
		}
	}
	return nil
}
