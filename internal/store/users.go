package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/justrightnow/mingwenfly-go/internal/auth"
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

// RegisterUser creates a user and, when it is the very first account, makes it
// admin and claims legacy unowned data in the same transaction. The users
// table is serialized so two concurrent first registrations cannot both become
// admin or split ownership of legacy data.
func (s *Store) RegisterUser(ctx context.Context, email, passwordHash string) (id, role string, first bool, err error) {
	err = s.withTx(ctx, func(tx *Store) error {
		if err := tx.lockTable(ctx, "users"); err != nil {
			return err
		}
		var count int
		if err := tx.queryRow(ctx, `SELECT COUNT(*) FROM users`).Scan(&count); err != nil {
			return err
		}
		first = count == 0
		role = "user"
		if first {
			role = "admin"
		}
		id = uuid.NewString()
		if err := tx.exec(ctx, `INSERT INTO users(id,email,password_hash,role,created_at) VALUES (?,?,?,?,?)`,
			id, email, passwordHash, role, time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
			return err
		}
		if first {
			if err := tx.ClaimUnownedData(ctx, id); err != nil {
				return err
			}
		}
		tx.hasUsers = true
		return nil
	})
	if err == nil {
		s.hasUsers = true
	}
	return id, role, first, err
}

var ErrTOTPAlreadyEnabled = errors.New("TOTP is already enabled")

// SetupTOTPSecret stores a pending TOTP secret only while TOTP is disabled.
// An authenticated bearer token alone cannot silently turn off an already
// enabled second factor.
func (s *Store) SetupTOTPSecret(ctx context.Context, userID, secret string) error {
	return s.withTx(ctx, func(tx *Store) error {
		query := `SELECT totp_enabled FROM users WHERE id=?`
		if tx.pg {
			query += ` FOR UPDATE`
		}
		var enabled int
		if err := tx.queryRow(ctx, query, userID).Scan(&enabled); err != nil {
			return err
		}
		if enabled != 0 {
			return ErrTOTPAlreadyEnabled
		}
		return tx.exec(ctx, `UPDATE users SET totp_secret=?,totp_enabled=0,totp_last_used=0 WHERE id=?`, nullString(secret), userID)
	})
}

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

// VerifyLoginTOTP checks a login TOTP code under a row lock. When TOTP is
// enabled, a valid code is consumed by advancing totp_last_used so the same
// code cannot be replayed. required is false when the user has TOTP disabled.
func (s *Store) VerifyLoginTOTP(ctx context.Context, userID, code string, at time.Time) (required, ok bool, err error) {
	err = s.withTx(ctx, func(tx *Store) error {
		query := `SELECT totp_secret,totp_enabled,totp_last_used FROM users WHERE id=?`
		if tx.pg {
			query += ` FOR UPDATE`
		}
		var secret sql.NullString
		var enabled int
		var lastUsed int64
		if err := tx.queryRow(ctx, query, userID).Scan(&secret, &enabled, &lastUsed); err != nil {
			return err
		}
		if enabled == 0 {
			required = false
			ok = true
			return nil
		}
		required = true
		step, valid := auth.MatchTOTPAt(secret.String, code, at)
		if !valid || step <= lastUsed {
			return nil
		}
		if err := tx.exec(ctx, `UPDATE users SET totp_last_used=? WHERE id=?`, step, userID); err != nil {
			return err
		}
		ok = true
		return nil
	})
	return required, ok, err
}

// EnableTOTP atomically verifies the pending secret and enables TOTP, marking
// the verification code as consumed. Setup and enable cannot race to overwrite
// an already-enabled factor.
func (s *Store) EnableTOTP(ctx context.Context, userID, code string, at time.Time) (bool, error) {
	enabled := false
	err := s.withTx(ctx, func(tx *Store) error {
		query := `SELECT totp_secret,totp_enabled,totp_last_used FROM users WHERE id=?`
		if tx.pg {
			query += ` FOR UPDATE`
		}
		var secret sql.NullString
		var isEnabled int
		var lastUsed int64
		if err := tx.queryRow(ctx, query, userID).Scan(&secret, &isEnabled, &lastUsed); err != nil {
			return err
		}
		if isEnabled != 0 {
			return ErrTOTPAlreadyEnabled
		}
		step, valid := auth.MatchTOTPAt(secret.String, code, at)
		if !valid || step <= lastUsed {
			return nil
		}
		if err := tx.exec(ctx, `UPDATE users SET totp_enabled=1,totp_last_used=? WHERE id=?`, step, userID); err != nil {
			return err
		}
		enabled = true
		return nil
	})
	return enabled, err
}

func (s *Store) UserByTokenHash(ctx context.Context, tokenHash string) (string, string, error) {
	var userID, role string
	err := s.queryRow(ctx, `SELECT u.id,u.role FROM api_tokens t JOIN users u ON u.id=t.user_id WHERE t.token_hash=? AND t.revoked=0`, tokenHash).Scan(&userID, &role)
	return userID, role, err
}
