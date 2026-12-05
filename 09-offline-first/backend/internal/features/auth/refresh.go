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

const refreshTokenBytes = 32

// errInvalidRefreshToken means the cookie was missing, malformed or its
// signature did not match. The service turns it into a generic 401.
var errInvalidRefreshToken = errors.New("invalid refresh token")

// RefreshToken is what the service returns after a successful register,
// login or refresh: the signed value that goes into the cookie, its
// absolute expiry and the token hash the repository stores.
type RefreshToken struct {
	Token     string
	Hash      []byte
	ExpiresAt time.Time
}

// newRefreshToken creates a fresh opaque token, signs it for the cookie
// and returns the SHA-256 that will be stored in the refresh_tokens table.
func newRefreshToken(secret []byte, ttl time.Duration) (RefreshToken, error) {
	raw := make([]byte, refreshTokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return RefreshToken{}, err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	return RefreshToken{
		Token:     signRefreshToken(secret, token),
		Hash:      hashRefreshToken(token),
		ExpiresAt: time.Now().UTC().Add(ttl),
	}, nil
}

// signRefreshToken appends an HMAC-SHA256 signature to the raw token:
//
//	<token>.<base64url(hmac(secret, token))>
//
// The signature lets the backend reject forged cookies before touching
// the database. It is not a replacement for the server-side lookup: a
// valid signature with no row in refresh_tokens is still rejected (and,
// in that case, treated as reuse so the whole family is revoked).
func signRefreshToken(secret []byte, token string) string {
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(token))
	return token + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// verifyRefreshToken checks the cookie signature in constant time and
// returns the raw token that indexes the refresh_tokens table.
func verifyRefreshToken(secret []byte, signed string) (string, error) {
	dot := strings.LastIndexByte(signed, '.')
	if dot <= 0 || dot == len(signed)-1 {
		return "", errInvalidRefreshToken
	}
	token := signed[:dot]
	got, err := base64.RawURLEncoding.DecodeString(signed[dot+1:])
	if err != nil {
		return "", errInvalidRefreshToken
	}
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(token))
	if !hmac.Equal(got, mac.Sum(nil)) {
		return "", errInvalidRefreshToken
	}
	return token, nil
}

// hashRefreshToken is what the database stores: never the usable token.
// SHA-256 is enough because the token is 256 bits of crypto/rand and
// exists only to be looked up, not to resist offline brute force against
// a stolen DB dump.
func hashRefreshToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}
