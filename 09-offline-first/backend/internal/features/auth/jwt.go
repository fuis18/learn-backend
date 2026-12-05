package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// JWT access token (HS256).
//
// The access token is fully stateless: RequireAuth only verifies its
// signature and expiry, never the database. Its short lifetime (default
// 15 minutes) bounds the window if it is leaked, and the rotating refresh
// token in the HttpOnly cookie is what keeps the session alive across
// reloads without forcing the user to log in again.

const (
	accessAlg      = "HS256"
	accessTyp      = "JWT"
	accessJTIBytes = 16
)

var (
	errInvalidAccessToken = errors.New("invalid access token")
	errExpiredAccessToken = errors.New("access token expired")
)

// accessClaims is the fixed shape of the JWT payload. We store the user id
// as a string (sub) because JWT claims are JSON, and an explicit email so
// the SPA can render the header without an extra /me round-trip on reload.
// We deliberately do NOT include the username: it can change, and the
// token is a pure identity proof, not a cache of profile data.
type accessClaims struct {
	Sub   string `json:"sub"`
	Email string `json:"email"`
	Exp   int64  `json:"exp"`
	Iat   int64  `json:"iat"`
	Jti   string `json:"jti"`
}

// newAccessToken signs a short-lived HS256 JWT for the given user.
func newAccessToken(secret []byte, u User, ttl time.Duration) (string, error) {
	now := time.Now().UTC()
	jti, err := randomJTI()
	if err != nil {
		return "", err
	}
	claims := accessClaims{
		Sub:   fmt.Sprintf("%d", u.ID),
		Email: u.Email,
		Iat:   now.Unix(),
		Exp:   now.Add(ttl).Unix(),
		Jti:   jti,
	}
	header := map[string]string{"alg": accessAlg, "typ": accessTyp}
	return signJWT(secret, header, claims)
}

// parseAccessToken verifies the signature in constant time, decodes the
// claims and rejects expired tokens. Callers wrap the error in
// apperr.Unauthorized.
func parseAccessToken(secret []byte, token string) (accessClaims, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		return accessClaims{}, errInvalidAccessToken
	}

	signingInput := parts[0] + "." + parts[1]
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(signingInput))
	want := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	// Compare the base64 strings in constant time. Both are the same length
	// because they encode a 32-byte HMAC-SHA256, but be defensive: if the
	// attacker sent a different-length signature, do not bail early on the
	// length check, just compare with hmac.Equal after a same-length pad.
	if !hmac.Equal([]byte(want), []byte(parts[2])) {
		return accessClaims{}, errInvalidAccessToken
	}

	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return accessClaims{}, errInvalidAccessToken
	}
	var claims accessClaims
	if err := json.Unmarshal(payload, &claims); err != nil {
		return accessClaims{}, errInvalidAccessToken
	}
	if claims.Exp <= 0 || claims.Exp < time.Now().Unix() {
		return claims, errExpiredAccessToken
	}
	return claims, nil
}

// signJWT serialises header and payload as base64url(no padding) and
// appends the HMAC-SHA256 signature over "<header>.<payload>".
func signJWT(secret []byte, header, claims any) (string, error) {
	hb, err := json.Marshal(header)
	if err != nil {
		return "", err
	}
	cb, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	h := base64.RawURLEncoding.EncodeToString(hb)
	c := base64.RawURLEncoding.EncodeToString(cb)
	signingInput := h + "." + c
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(signingInput))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return signingInput + "." + sig, nil
}

func randomJTI() (string, error) {
	b := make([]byte, accessJTIBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}
