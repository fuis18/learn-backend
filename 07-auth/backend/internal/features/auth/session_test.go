package auth

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func TestNewSessionReturnsOpaqueTokenAndHash(t *testing.T) {
	session, hash, err := newSession(time.Hour)
	if err != nil {
		t.Fatalf("newSession: %v", err)
	}

	// Phase 7 cookie is just the opaque token: no dot, no signature.
	if session.Token == "" || strings.Contains(session.Token, ".") {
		t.Fatalf("cookie must be a bare opaque token, got %q", session.Token)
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

	// The stored hash is exactly SHA-256(token): that is what Authenticate and
	// Logout use to look the session up, so it must round-trip.
	if !bytes.Equal(hashSessionToken(session.Token), hash) {
		t.Fatal("hashSessionToken(token) must match the hash returned by newSession")
	}
}

func TestNewSessionProducesUniqueTokens(t *testing.T) {
	first, firstHash, err := newSession(time.Hour)
	if err != nil {
		t.Fatalf("first newSession: %v", err)
	}
	second, secondHash, err := newSession(time.Hour)
	if err != nil {
		t.Fatalf("second newSession: %v", err)
	}
	if first.Token == second.Token {
		t.Fatal("two sessions must not share a token")
	}
	if bytes.Equal(firstHash, secondHash) {
		t.Fatal("two sessions must not share a hash")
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
