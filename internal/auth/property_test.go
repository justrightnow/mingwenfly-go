package auth

import (
	"fmt"
	"math/rand"
	"testing"
	"time"
)

// Property: MatchTOTPAt/VerifyTOTPAt agree with an independent RFC 6238
// implementation for random secrets and times, and reject wrong/stale codes.
func TestPropertyTOTPMatchesRFCReference(t *testing.T) {
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567"
	r := rand.New(rand.NewSource(6238))
	for i := 0; i < 200; i++ {
		secret := make([]byte, 32)
		for j := range secret {
			secret[j] = alphabet[r.Intn(len(alphabet))]
		}
		sec := string(secret)
		at := time.Unix(int64(r.Intn(2_000_000_000)), int64(r.Intn(1_000_000_000))).UTC()
		code := referenceTOTP(t, sec, at)
		step, ok := MatchTOTPAt(sec, code, at)
		if !ok || step != at.Unix()/30 {
			t.Fatalf("case %d: MatchTOTPAt(%s, %s, %s) = %d,%v", i, sec, code, at, step, ok)
		}
		if !VerifyTOTPAt(sec, code, at) {
			t.Fatalf("case %d: valid code rejected", i)
		}
		// A code outside the +/-1 step window must be rejected.
		if VerifyTOTPAt(sec, code, at.Add(90*time.Second)) {
			t.Fatalf("case %d: stale code accepted", i)
		}
		// Pick a code that differs from all accepted neighboring steps.
		neighbors := map[string]bool{
			referenceTOTP(t, sec, at.Add(-30*time.Second)): true,
			code: true,
			referenceTOTP(t, sec, at.Add(30*time.Second)): true,
		}
		wrong := ""
		for d := 1; d < 10; d++ {
			candidate := fmt.Sprintf("%d%s", (int(code[0]-'0')+d)%10, code[1:])
			if !neighbors[candidate] {
				wrong = candidate
				break
			}
		}
		if wrong == "" {
			continue
		}
		if VerifyTOTPAt(sec, wrong, at) {
			t.Fatalf("case %d: wrong code %s accepted", i, wrong)
		}
		if _, ok := MatchTOTPAt(sec, wrong, at); ok {
			t.Fatalf("case %d: MatchTOTPAt accepted wrong code %s", i, wrong)
		}
	}
}
