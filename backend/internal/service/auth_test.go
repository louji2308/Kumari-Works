package service

import (
	"crypto/rand"
	"testing"
	"time"
)

// RFC 6238 Appendix B, SHA-1 test secret, six digits (the last six of the eight-digit vectors).
var rfcSecret = []byte("12345678901234567890")

func TestTOTPRFCVectors(t *testing.T) {
	for _, v := range []struct {
		step int64
		want string
	}{{1, "287082"}, {37037036, "081804"}} {
		if got := totpCode(rfcSecret, v.step); got != v.want {
			t.Fatalf("step %d: got %s want %s", v.step, got, v.want)
		}
	}
}

func TestMatchStepWindowAndReplay(t *testing.T) {
	now := time.Unix(59, 0) // step 1
	code := totpCode(rfcSecret, 1)
	step, ok := matchStep(rfcSecret, now, -1, code)
	if !ok || step != 1 {
		t.Fatal("current code rejected")
	}
	if _, ok := matchStep(rfcSecret, now, 1, code); ok {
		t.Fatal("replayed code accepted")
	}
	if _, ok := matchStep(rfcSecret, now, 0, totpCode(rfcSecret, 2)); !ok {
		t.Fatal("next step rejected after an earlier step was used")
	}
	if _, ok := matchStep(rfcSecret, time.Unix(59+90, 0), -1, code); ok {
		t.Fatal("code outside the one-step window accepted")
	}
}

func TestSealBindsOfficer(t *testing.T) {
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	sealed, err := seal(key, "officer-a", []byte("secret"))
	if err != nil {
		t.Fatal(err)
	}
	if plain, err := unseal(key, "officer-a", sealed); err != nil || string(plain) != "secret" {
		t.Fatal("round trip failed")
	}
	if _, err := unseal(key, "officer-b", sealed); err == nil {
		t.Fatal("sealed secret moved to another officer")
	}
}

func TestPasswordHash(t *testing.T) {
	h, err := hashPassword("correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	if !verifyPassword(h, "correct horse battery") {
		t.Fatal("right password rejected")
	}
	if verifyPassword(h, "wrong horse battery staple") {
		t.Fatal("wrong password accepted")
	}
	if verifyPassword("not-a-hash", "anything") {
		t.Fatal("malformed hash accepted")
	}
}

func TestParseSecretKey(t *testing.T) {
	if k, err := parseSecretKey(""); k != nil || err != nil {
		t.Fatal("empty key should mean sign-in disabled")
	}
	if _, err := parseSecretKey("c2hvcnQ="); err == nil {
		t.Fatal("short key accepted")
	}
}
