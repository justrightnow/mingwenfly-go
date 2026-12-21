package store

import (
	"context"
	"database/sql"
	"time"

	"github.com/google/uuid"
	"github.com/justrightnow/mingwenfly-go/internal/domain"
)

func (s *Store) CreateUser(ctx context.Context, email, passwordHash, role string) (string, error) {
	id := uuid.NewString()
	err := s.exec(ctx, `INSERT INTO users(id,email,password_hash,role,created_at) VALUES (?,?,?,?,?)`,
		id, email, passwordHash, role, time.Now().UTC().Format(time.RFC3339Nano))
	if err == nil {
		s.hasUsers = true
	}
	return id, err
}

func (s *Store) HasUsers() bool { return s.hasUsers }

// RequireAuth forces bearer authentication for the lifetime of the store.
func (s *Store) RequireAuth(required bool) { s.requireAuth = required }

func (s *Store) AuthRequired() bool { return s.requireAuth }

func (s *Store) hasAnyUser(ctx context.Context) bool {
	var id string
	return s.db.QueryRowContext(ctx, `SELECT id FROM users LIMIT 1`).Scan(&id) == nil
}

func (s *Store) UserByEmail(ctx context.Context, email string) (string, string, string, error) {
	var id, hash, role string
	err := s.queryRow(ctx, `SELECT id,password_hash,role FROM users WHERE email=?`, email).Scan(&id, &hash, &role)
	return id, hash, role, err
}

func (s *Store) CreateToken(ctx context.Context, userID, name, tokenHash string) (string, error) {
	id := uuid.NewString()
	err := s.exec(ctx, `INSERT INTO api_tokens(id,user_id,name,token_hash,created_at) VALUES (?,?,?,?,?)`,
		id, userID, name, tokenHash, time.Now().UTC().Format(time.RFC3339Nano))
	return id, err
}

func (s *Store) ListTokens(ctx context.Context, userID string) ([]domain.APIToken, error) {
	rows, err := s.query(ctx, `SELECT id,name,revoked,created_at FROM api_tokens WHERE user_id=? ORDER BY created_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.APIToken
	for rows.Next() {
		var t domain.APIToken
		var revoked int
		var created string
		if err := rows.Scan(&t.ID, &t.Name, &revoked, &created); err != nil {
			return nil, err
		}
		t.Revoked = revoked != 0
		t.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) RevokeToken(ctx context.Context, userID, tokenID string) error {
	return s.exec(ctx, `UPDATE api_tokens SET revoked=1 WHERE id=? AND user_id=?`, tokenID, userID)
}

func (s *Store) SetTOTPSecret(ctx context.Context, userID, secret string, enabled bool) error {
	return s.exec(ctx, `UPDATE users SET totp_secret=?,totp_enabled=? WHERE id=?`, nullString(secret), enabled, userID)
}

func (s *Store) UserTOTP(ctx context.Context, userID string) (string, bool, error) {
	var secret sql.NullString
	var enabled int
	err := s.queryRow(ctx, `SELECT totp_secret,totp_enabled FROM users WHERE id=?`, userID).Scan(&secret, &enabled)
	return secret.String, enabled != 0, err
}

func (s *Store) UserByTokenHash(ctx context.Context, tokenHash string) (string, string, error) {
	var userID, role string
	err := s.queryRow(ctx, `SELECT u.id,u.role FROM api_tokens t JOIN users u ON u.id=t.user_id WHERE t.token_hash=? AND t.revoked=0`, tokenHash).Scan(&userID, &role)
	return userID, role, err
}
