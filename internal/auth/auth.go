package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

// Principal is the authenticated user.
type Principal struct {
	ID   string
	Role string
}

type contextKey struct{}

// Store abstracts user and token lookups.
type Store interface {
	UserByEmail(ctx context.Context, email string) (id, hash, role string, err error)
	UserByTokenHash(ctx context.Context, tokenHash string) (id, role string, err error)
}

// Middleware authenticates Bearer tokens. Bootstrap environment variables are
// accepted until the UI user setup is available.
func Middleware(st Store, bootstrapEmail, bootstrapPassword string, bootstrapAllowed bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/api/v1/auth/register" || r.URL.Path == "/api/v1/auth/login" {
				next.ServeHTTP(w, r)
				return
			}
			token := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
			if token != "" {
				sum := sha256.Sum256([]byte(token))
				id, role, err := st.UserByTokenHash(r.Context(), hex.EncodeToString(sum[:]))
				if err == nil {
					ctx := context.WithValue(r.Context(), contextKey{}, Principal{ID: id, Role: role})
					next.ServeHTTP(w, r.WithContext(ctx))
					return
				}
			}
			// Demo bootstrap mode: email:password sent as a bearer token.
			if bootstrapAllowed && strings.Contains(token, ":") {
				parts := strings.SplitN(token, ":", 2)
				if parts[0] == bootstrapEmail && parts[1] == bootstrapPassword {
					ctx := context.WithValue(r.Context(), contextKey{}, Principal{ID: "bootstrap", Role: "admin"})
					next.ServeHTTP(w, r.WithContext(ctx))
					return
				}
			}
			http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
		})
	}
}

// OptionalBootstrap accepts a valid token when present and otherwise passes
// the request through. It supports the local development mode where no users
// have been configured yet.
func OptionalBootstrap(st Store) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
			if token != "" {
				sum := sha256.Sum256([]byte(token))
				id, role, err := st.UserByTokenHash(r.Context(), hex.EncodeToString(sum[:]))
				if err == nil {
					ctx := context.WithValue(r.Context(), contextKey{}, Principal{ID: id, Role: role})
					r = r.WithContext(ctx)
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

// FromContext returns the authenticated principal.
func FromContext(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(contextKey{}).(Principal)
	return p, ok
}

// HashPassword hashes a password with bcrypt.
func HashPassword(password string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(b), err
}

// VerifyPassword checks a bcrypt hash.
func VerifyPassword(hash, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

// NewToken returns a random opaque token.
func NewToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// HashToken hashes a token for storage.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
