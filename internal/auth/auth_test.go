package auth

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/binary"
	"fmt"
	"testing"
	"time"
)

func TestTOTP(t *testing.T) {
	secret, err := GenerateTOTPSecret()
	if err != nil || len(secret) != 32 {
		t.Fatalf("secret = %q, %v", secret, err)
	}
	code := referenceTOTP(t, secret, time.Now())
	if !VerifyTOTP(secret, code) {
		t.Fatalf("valid code %s rejected", code)
	}
	if VerifyTOTP(secret, "0000000") {
		t.Fatal("invalid length accepted")
	}
}

// RFC 6238 Appendix B test vector (SHA-1, 6-digit truncation of 94287082).
func TestVerifyTOTPAtRFC6238Vector(t *testing.T) {
	const secret = "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ" // base32("12345678901234567890")
	at := time.Unix(59, 0)
	step, ok := MatchTOTPAt(secret, "287082", at)
	if !ok || step != 1 {
		t.Fatalf("expected RFC 6238 code 287082 at step 1, got step=%d ok=%v", step, ok)
	}
	if VerifyTOTPAt(secret, "000000", at) {
		t.Fatal("unexpected code verified")
	}
	if VerifyTOTPAt(secret, "287082", at.Add(5*time.Minute)) {
		t.Fatal("stale code must not verify outside the +/-1 window")
	}
}

// referenceTOTP computes a code using the RFC 6238 dynamic truncation algorithm
// so the test does not merely compare the implementation with itself.
func referenceTOTP(t *testing.T, secret string, at time.Time) string {
	t.Helper()
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567"
	key := make([]byte, 0, 10)
	bits, value := 0, 0
	for i := 0; i < len(secret); i++ {
		ch := secret[i]
		idx := 0
		for j := range alphabet {
			if alphabet[j] == ch {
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
	mac := hmacSHA1(key, msg[:])
	offset := mac[len(mac)-1] & 0x0f
	bin := binary.BigEndian.Uint32(mac[offset:offset+4]) & 0x7fffffff
	return fmt.Sprintf("%06d", bin%1000000)
}

func hmacSHA1(key, msg []byte) []byte {
	mac := hmac.New(sha1.New, key)
	_, _ = mac.Write(msg)
	return mac.Sum(nil)
}
