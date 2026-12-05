package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"time"
)

const sessionTokenBytes = 32

// newSession creates a fresh opaque token and returns the SHA-256 that will
// be stored in the sessions table. The cookie carries the raw token verbatim:
// phase 7 has no signature, so every authentication hits the database. Phase 8
// introduces an HMAC signature so forged cookies can be rejected without that
// lookup.
func newSession(ttl time.Duration) (Session, []byte, error) {
	raw := make([]byte, sessionTokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return Session{}, nil, err
	}

	token := base64.RawURLEncoding.EncodeToString(raw)
	return Session{
		Token:     token,
		ExpiresAt: time.Now().UTC().Add(ttl),
	}, hashSessionToken(token), nil
}

// hashSessionToken is what the database stores: never the usable token. The
// service hashes the cookie value the same way before looking it up, so the
// database is the only authority on whether a session exists.
func hashSessionToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}
