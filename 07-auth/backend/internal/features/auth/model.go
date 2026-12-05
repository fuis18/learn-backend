// Package auth implements registration, login and server-side sessions.
//
// The slice follows the same three layers as the rest of the project:
// handler → service → repository. Passwords are hashed with argon2id and
// never leave the service; the browser only receives an opaque session token
// whose SHA-256 is stored in the sessions table.
package auth

import "time"

// User is the public representation of an account. The password hash is
// deliberately absent: no handler can serialize it by accident.
type User struct {
	ID        int64     `json:"id"`
	Username  string    `json:"username"`
	Email     string    `json:"email"`
	CreatedAt time.Time `json:"created_at"`
}

// RegisterInput is the body of POST /api/auth/register.
type RegisterInput struct {
	Username string `json:"username"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

// LoginInput is the body of POST /api/auth/login.
type LoginInput struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// Session is what the service returns after a successful register or login:
// the opaque token that goes into the cookie and its absolute expiry.
type Session struct {
	Token     string
	ExpiresAt time.Time
}

// Config carries the session settings shared by the service and the handler.
// TTL is the absolute session lifetime, CookieName is the cookie used on the
// wire and Secure marks it HTTPS-only. Phase 7 has no signing key: the cookie
// carries the raw token and the database is the session authority. Phase 8
// adds Secret to sign the cookie with HMAC.
type Config struct {
	TTL        time.Duration
	CookieName string
	Secure     bool
}
