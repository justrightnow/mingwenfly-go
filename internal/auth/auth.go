package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"strings"
	"time"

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

// Middleware authenticates Bearer tokens. The legacy email:password bootstrap
// token is still accepted when configured, but is deprecated and scheduled for
// removal in v1.0; new clients should use /auth/register and /auth/login.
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
// GenerateTOTPSecret returns a random base32 secret for authenticator apps.
func GenerateTOTPSecret() (string, error) {
	b := make([]byte, 20)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567"
	bits := 0
	value := 0
	out := make([]byte, 0, 32)
	for _, v := range b {
		value = (value << 8) | int(v)
		bits += 8
		for bits >= 5 {
			out = append(out, alphabet[(value>>(bits-5))&31])
			bits -= 5
		}
	}
	if bits > 0 {
		out = append(out, alphabet[(value<<(5-bits))&31])
	}
	return string(out), nil
}

// VerifyTOTP validates a 6-digit authenticator code for the current 30s window.
func VerifyTOTPAt(secret, code string, at time.Time) bool {
	if secret == "" || len(code) != 6 {
		return false
	}
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567"
	key := make([]byte, 0, len(secret)*5/8)
	bits, value := 0, 0
	for _, ch := range strings.ToUpper(secret) {
		idx := strings.IndexByte(alphabet, byte(ch))
		if idx < 0 {
			return false
		}
		value = (value << 5) | idx
		bits += 5
		if bits >= 8 {
			key = append(key, byte(value>>(bits-8)))
			bits -= 8
		}
	}
	for _, offset := range []int64{-1, 0, 1} {
		counter := at.Unix()/30 + offset
		msg := make([]byte, 8)
		for i := 7; i >= 0; i-- {
			msg[i] = byte(counter)
			counter >>= 8
		}
		mac := hmac.New(sha1.New, key)
		_, _ = mac.Write(msg)
		sum := mac.Sum(nil)
		bin := int(sum[len(sum)-1]&0x0f)<<24 | int(sum[len(sum)-2])<<16 | int(sum[len(sum)-3])<<8 | int(sum[len(sum)-4])
		if fmt.Sprintf("%06d", bin%1000000) == code {
			return true
		}
	}
	return false
}

func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// VerifyTOTP validates a code against the current time window.
func VerifyTOTP(secret, code string) bool { return VerifyTOTPAt(secret, code, time.Now()) }
