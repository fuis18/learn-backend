package auth

import (
	"strings"
	"testing"
)

func TestHashPasswordRoundTrip(t *testing.T) {
	const password = "correct horse battery staple"

	hash, err := hashPassword(password)
	if err != nil {
		t.Fatalf("hashPassword: %v", err)
	}
	if !strings.HasPrefix(hash, "$argon2id$v=19$m=65536,t=3,p=2$") {
		t.Fatalf("unexpected PHC format: %s", hash)
	}
	if strings.Contains(hash, password) {
		t.Fatal("hash must not contain the plaintext password")
	}
	if !verifyPassword(hash, password) {
		t.Fatal("verifyPassword rejected the correct password")
	}
	if verifyPassword(hash, password+"x") {
		t.Fatal("verifyPassword accepted a wrong password")
	}
}

func TestHashPasswordUsesFreshSalt(t *testing.T) {
	first, err := hashPassword("same-password")
	if err != nil {
		t.Fatalf("first hash: %v", err)
	}
	second, err := hashPassword("same-password")
	if err != nil {
		t.Fatalf("second hash: %v", err)
	}
	if first == second {
		t.Fatal("two hashes of the same password must differ (random salt)")
	}
	if !verifyPassword(first, "same-password") || !verifyPassword(second, "same-password") {
		t.Fatal("both hashes must verify the password")
	}
}

func TestVerifyPasswordRejectsMalformedHashes(t *testing.T) {
	cases := map[string]string{
		"empty":              "",
		"not PHC":            "plain-text-password",
		"wrong algorithm":    "$argon2i$v=19$m=65536,t=3,p=2$c2FsdHNhbHQ$aGFzaA",
		"missing parts":      "$argon2id$v=19$m=65536,t=3,p=2$c2FsdA",
		"bad version":        "$argon2id$v=18$m=65536,t=3,p=2$c2FsdHNhbHQ$aGFzaA",
		"dangerous memory":   "$argon2id$v=19$m=999999999,t=3,p=2$c2FsdHNhbHQ$aGFzaA",
		"invalid salt":       "$argon2id$v=19$m=65536,t=3,p=2$***$aGFzaA",
		"short decoded hash": "$argon2id$v=19$m=65536,t=3,p=2$c2FsdHNhbHQ$aGFzaA",
	}
	for name, encoded := range cases {
		t.Run(name, func(t *testing.T) {
			if verifyPassword(encoded, "anything") {
				t.Fatalf("malformed hash accepted: %q", encoded)
			}
		})
	}
}
