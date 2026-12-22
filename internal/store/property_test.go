package store

import (
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/binary"
	"errors"
	"fmt"
	"math/rand"
	"testing"
	"time"

	"github.com/justrightnow/mingwenfly-go/internal/auth"
	"github.com/justrightnow/mingwenfly-go/internal/domain"
)

// Property: TOTP setup/enable/login cannot silently disable an enabled factor
// and every consumed time step is single-use.
func TestPropertyTOTPSetupAndReplayStore(t *testing.T) {
	ctx := context.Background()
	r := rand.New(rand.NewSource(4226))
	alphabet := "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567"
	for i := 0; i < 10; i++ {
		st, err := Open(ctx, "sqlite", ":memory:")
		if err != nil {
			t.Fatal(err)
		}
		userID, _, _, err := st.RegisterUser(ctx, "u@example.com", "hash")
		if err != nil {
			t.Fatal(err)
		}
		secretBytes := make([]byte, 32)
		for j := range secretBytes {
			secretBytes[j] = alphabet[r.Intn(len(alphabet))]
		}
		secret := string(secretBytes)
		if err := st.SetupTOTPSecret(ctx, userID, secret); err != nil {
			t.Fatal(err)
		}
		base := time.Unix(int64(1_700_000_000+30*r.Intn(1_000_000)), 0).UTC()
		code := func(at time.Time) string {
			step, ok := auth.MatchTOTPAt(secret, referenceTOTPForStore(t, secret, at), at)
			if !ok || step != at.Unix()/30 {
				t.Fatalf("reference code mismatch at %s", at)
			}
			return referenceTOTPForStore(t, secret, at)
		}
		c1 := code(base)
		enabled, err := st.EnableTOTP(ctx, userID, c1, base)
		if err != nil || !enabled {
			t.Fatalf("enable: enabled=%v err=%v", enabled, err)
		}
		if err := st.SetupTOTPSecret(ctx, userID, "JBSWY3DPEHPK3PXP"); !errors.Is(err, ErrTOTPAlreadyEnabled) {
			t.Fatalf("setup after enable: %v", err)
		}
		if enabled, err := st.EnableTOTP(ctx, userID, c1, base); !errors.Is(err, ErrTOTPAlreadyEnabled) || enabled {
			t.Fatalf("second enable: enabled=%v err=%v", enabled, err)
		}
		required, ok, err := st.VerifyLoginTOTP(ctx, userID, c1, base)
		if err != nil || !required || ok {
			t.Fatalf("replay accepted: required=%v ok=%v err=%v", required, ok, err)
		}
		next := base.Add(30 * time.Second)
		c2 := code(next)
		required, ok, err = st.VerifyLoginTOTP(ctx, userID, c2, next)
		if err != nil || !required || !ok {
			t.Fatalf("next step rejected: required=%v ok=%v err=%v", required, ok, err)
		}
		required, ok, err = st.VerifyLoginTOTP(ctx, userID, c2, next)
		if err != nil || !required || ok {
			t.Fatalf("second replay accepted: required=%v ok=%v err=%v", required, ok, err)
		}
		// An older valid step must also be rejected after a newer step was consumed.
		required, ok, err = st.VerifyLoginTOTP(ctx, userID, c1, base)
		if err != nil || !required || ok {
			t.Fatalf("older step accepted: required=%v ok=%v err=%v", required, ok, err)
		}
		if _, err := st.CreateAccount(ctx, domain.Account{Name: "x", Type: domain.AccountAsset, Currency: "CNY", Active: true}); err != nil {
			t.Fatal(err)
		}
		st.Close()
	}
}

func referenceTOTPForStore(t *testing.T, secret string, at time.Time) string {
	t.Helper()
	// MatchTOTPAt is the production matcher; use the exported verifier to
	// locate the matching step only for sanity, but generate codes from the
	// same RFC algorithm via auth.MatchTOTPAt's neighbor probing is not
	// possible, so use the test-local reference below.
	return referenceCode(t, secret, at)
}

func referenceCode(t *testing.T, secret string, at time.Time) string {
	t.Helper()
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567"
	key := make([]byte, 0, 10)
	bits, value := 0, 0
	for i := 0; i < len(secret); i++ {
		idx := 0
		for j := range alphabet {
			if alphabet[j] == secret[i] {
				idx = j
				break
			}
		}
		value = (value << 5) | idx
		bits += 5
		if bits >= 8 {
			key = append(key, byte(value>>(bits-8)))
			bits -= 8
		}
	}
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(at.Unix()/30))
	mac := hmac.New(sha1.New, key)
	_, _ = mac.Write(msg[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	bin := binary.BigEndian.Uint32(sum[offset:offset+4]) & 0x7fffffff
	return fmt.Sprintf("%06d", bin%1000000)
}
