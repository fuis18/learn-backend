package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strings"
	"time"
)

const sessionTokenBytes = 32

// errInvalidSessionToken means the cookie was missing, malformed or its
// signature did not match. The service turns it into a generic 401.
var errInvalidSessionToken = errors.New("invalid session token")

// newSession creates a fresh opaque token, signs it for the cookie and
// returns the SHA-256 that will be stored in the sessions table.
func newSession(secret []byte, ttl time.Duration) (Session, []byte, error) {
	raw := make([]byte, sessionTokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return Session{}, nil, err
	}

	token := base64.RawURLEncoding.EncodeToString(raw)
	return Session{
		Token:     signSessionToken(secret, token),
		ExpiresAt: time.Now().UTC().Add(ttl),
	}, hashSessionToken(token), nil
}

// signSessionToken appends an HMAC-SHA256 signature to the raw token:
//
//	<token>.<base64url(hmac(secret, token))>
//
// The signature lets the backend reject forged cookies before touching the
// database. It is not a replacement for the server-side lookup: a valid
// signature with no row in sessions is still rejected.
func signSessionToken(secret []byte, token string) string {
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(token))
	return token + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// verifySessionToken checks the cookie signature in constant time and
// returns the raw token that indexes the sessions table.
func verifySessionToken(secret []byte, signed string) (string, error) {
	dot := strings.LastIndexByte(signed, '.')
	if dot <= 0 || dot == len(signed)-1 {
		return "", errInvalidSessionToken
	}

	token := signed[:dot]
	got, err := base64.RawURLEncoding.DecodeString(signed[dot+1:])
	if err != nil {
		return "", errInvalidSessionToken
	}

	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(token))
	if !hmac.Equal(got, mac.Sum(nil)) {
		return "", errInvalidSessionToken
	}
	return token, nil
}

// hashSessionToken is what the database stores: never the usable token.
func hashSessionToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}
