package auth

import (
	"crypto/hmac"
	"crypto/sha1"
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

// referenceTOTP computes a code using the same RFC 6238 algorithm so the test
// does not merely compare the implementation with itself.
func referenceTOTP(t *testing.T, secret string, at time.Time) string {
	t.Helper()
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567"
	key := make([]byte, 0, 10)
	bits, value := 0, 0
	for i := 0; i < len(secret); i++ {
		ch := secret[i]
		idx := 0
		for i := range alphabet {
			if alphabet[i] == ch {
				idx = i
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
	msg := make([]byte, 8)
	counter := at.Unix() / 30
	for i := 7; i >= 0; i-- {
		msg[i] = byte(counter)
		counter >>= 8
	}
	mac := hmacSHA1(key, msg)
	bin := int(mac[19]&0x0f)<<24 | int(mac[18])<<16 | int(mac[17])<<8 | int(mac[16])
	return fmt.Sprintf("%06d", bin%1000000)
}

func hmacSHA1(key, msg []byte) []byte {
	mac := hmac.New(sha1.New, key)
	_, _ = mac.Write(msg)
	return mac.Sum(nil)
}
