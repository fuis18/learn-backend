package auth

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

var testSecret = []byte("0123456789abcdef0123456789abcdef")

func TestNewSessionSignsAndHashesToken(t *testing.T) {
	session, hash, err := newSession(testSecret, time.Hour)
	if err != nil {
		t.Fatalf("newSession: %v", err)
	}

	if strings.Count(session.Token, ".") != 1 {
		t.Fatalf("cookie must be <token>.<signature>, got %q", session.Token)
	}
	if len(hash) != 32 {
		t.Fatalf("session hash length = %d, want 32", len(hash))
	}
	if bytes.Contains(hash, []byte(session.Token)) {
		t.Fatal("stored hash must not contain the usable token")
	}
	if time.Until(session.ExpiresAt) <= 0 {
		t.Fatal("session must expire in the future")
	}

	raw, err := verifySessionToken(testSecret, session.Token)
	if err != nil {
		t.Fatalf("verifySessionToken: %v", err)
	}
	if !bytes.Equal(hashSessionToken(raw), hash) {
		t.Fatal("verified token does not match the stored hash")
	}
}

func TestVerifySessionTokenRejectsTampering(t *testing.T) {
	session, _, err := newSession(testSecret, time.Hour)
	if err != nil {
		t.Fatalf("newSession: %v", err)
	}

	dot := strings.LastIndexByte(session.Token, '.')
	tampered := session.Token[:dot] + "." + strings.Repeat("A", len(session.Token)-dot-1)

	cases := map[string]struct {
		secret []byte
		value  string
	}{
		"tampered signature": {testSecret, tampered},
		"wrong secret":       {[]byte("ffffffffffffffffffffffffffffffff"), session.Token},
		"missing signature":  {testSecret, strings.Split(session.Token, ".")[0]},
		"empty":              {testSecret, ""},
		"trailing dot":       {testSecret, "token."},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := verifySessionToken(tc.secret, tc.value); err == nil {
				t.Fatalf("accepted invalid cookie %q", tc.value)
			}
		})
	}
}

func TestHashSessionTokenIsStable(t *testing.T) {
	first := hashSessionToken("same-token")
	second := hashSessionToken("same-token")
	if !bytes.Equal(first, second) {
		t.Fatal("hashSessionToken must be deterministic")
	}
	if bytes.Equal(first, hashSessionToken("other-token")) {
		t.Fatal("different tokens must produce different hashes")
	}
}
