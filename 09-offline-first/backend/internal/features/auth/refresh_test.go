package auth

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

var (
	testAccessSecret  = []byte("0123456789abcdef0123456789abcdef")
	testRefreshSecret = []byte("fedcba9876543210fedcba9876543210")
)

func TestNewRefreshTokenSignsAndHashes(t *testing.T) {
	refresh, err := newRefreshToken(testRefreshSecret, time.Hour)
	if err != nil {
		t.Fatalf("newRefreshToken: %v", err)
	}
	if strings.Count(refresh.Token, ".") != 1 {
		t.Fatalf("cookie must be <token>.<signature>, got %q", refresh.Token)
	}
	if len(refresh.Hash) != 32 {
		t.Fatalf("refresh hash length = %d, want 32", len(refresh.Hash))
	}
	if bytes.Contains(refresh.Hash, []byte(refresh.Token)) {
		t.Fatal("stored hash must not contain the usable token")
	}
	if time.Until(refresh.ExpiresAt) <= 0 {
		t.Fatal("refresh token must expire in the future")
	}

	raw, err := verifyRefreshToken(testRefreshSecret, refresh.Token)
	if err != nil {
		t.Fatalf("verifyRefreshToken: %v", err)
	}
	if !bytes.Equal(hashRefreshToken(raw), refresh.Hash) {
		t.Fatal("verified token does not match the stored hash")
	}
}

func TestVerifyRefreshTokenRejectsTampering(t *testing.T) {
	refresh, err := newRefreshToken(testRefreshSecret, time.Hour)
	if err != nil {
		t.Fatalf("newRefreshToken: %v", err)
	}

	dot := strings.LastIndexByte(refresh.Token, '.')
	tampered := refresh.Token[:dot] + "." + strings.Repeat("A", len(refresh.Token)-dot-1)

	cases := map[string]struct {
		secret []byte
		value  string
	}{
		"tampered signature": {testRefreshSecret, tampered},
		"wrong secret":       {[]byte("ffffffffffffffffffffffffffffffff"), refresh.Token},
		"missing signature":  {testRefreshSecret, strings.Split(refresh.Token, ".")[0]},
		"empty":              {testRefreshSecret, ""},
		"trailing dot":       {testRefreshSecret, "token."},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := verifyRefreshToken(tc.secret, tc.value); err == nil {
				t.Fatalf("accepted invalid cookie %q", tc.value)
			}
		})
	}
}

func TestHashRefreshTokenIsStable(t *testing.T) {
	first := hashRefreshToken("same-token")
	second := hashRefreshToken("same-token")
	if !bytes.Equal(first, second) {
		t.Fatal("hashRefreshToken must be deterministic")
	}
	if bytes.Equal(first, hashRefreshToken("other-token")) {
		t.Fatal("different tokens must produce different hashes")
	}
}

func TestNewAccessTokenSignsAndParses(t *testing.T) {
	u := User{ID: 42, Username: "Ada", Email: "ada@example.com"}
	token, err := newAccessToken(testAccessSecret, u, time.Hour)
	if err != nil {
		t.Fatalf("newAccessToken: %v", err)
	}
	if strings.Count(token, ".") != 2 {
		t.Fatalf("JWT must be header.payload.signature, got %q", token)
	}
	claims, err := parseAccessToken(testAccessSecret, token)
	if err != nil {
		t.Fatalf("parseAccessToken: %v", err)
	}
	if claims.Sub != "42" {
		t.Fatalf("sub = %q, want 42", claims.Sub)
	}
	if claims.Email != "ada@example.com" {
		t.Fatalf("email = %q", claims.Email)
	}
}

func TestParseAccessTokenRejectsTamperingAndExpiry(t *testing.T) {
	u := User{ID: 1, Email: "ada@example.com"}
	token, err := newAccessToken(testAccessSecret, u, time.Hour)
	if err != nil {
		t.Fatalf("newAccessToken: %v", err)
	}

	// Wrong secret
	if _, err := parseAccessToken([]byte("ffffffffffffffffffffffffffffffff"), token); err == nil {
		t.Fatal("must reject wrong secret")
	}

	// Tampered signature
	parts := strings.Split(token, ".")
	tampered := parts[0] + "." + parts[1] + "." + strings.Repeat("A", len(parts[2]))
	if _, err := parseAccessToken(testAccessSecret, tampered); err == nil {
		t.Fatal("must reject tampered signature")
	}

	// Expired
	expired, _ := newAccessToken(testAccessSecret, u, -time.Minute)
	if _, err := parseAccessToken(testAccessSecret, expired); err == nil {
		t.Fatal("must reject expired token")
	}

	// Malformed
	for _, bad := range []string{"", "a.b", "a.b.c.d", "...", "a..c"} {
		if _, err := parseAccessToken(testAccessSecret, bad); err == nil {
			t.Fatalf("must reject malformed %q", bad)
		}
	}
}

func TestParseUserID(t *testing.T) {
	cases := []struct {
		in   string
		want int64
		ok   bool
	}{
		{"1", 1, true},
		{"42", 42, true},
		{"0", 0, false},
		{"", 0, false},
		{"abc", 0, false},
		{"-1", 0, false},
	}
	for _, tc := range cases {
		got, err := parseUserID(tc.in)
		if tc.ok {
			if err != nil || got != tc.want {
				t.Fatalf("parseUserID(%q) = %d, %v; want %d, nil", tc.in, got, err, tc.want)
			}
		} else if err == nil {
			t.Fatalf("parseUserID(%q) = %d; want error", tc.in, got)
		}
	}
}
