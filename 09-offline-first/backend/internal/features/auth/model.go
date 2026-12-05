// Package auth implements registration, login and JWT-based authentication
// with rotating refresh tokens.
//
// The slice follows the same three layers as the rest of the project:
// handler → service → repository. Passwords are hashed with argon2id and
// never leave the service. The browser receives two credentials:
//
//   - A short-lived HS256 JWT access token returned in the JSON body. It
//     is stateless: RequireAuth verifies only its signature and expiry,
//     never the database.
//   - A long-lived rotating refresh token stored in an HttpOnly, Secure,
//     SameSite=Lax cookie signed with HMAC-SHA256. Its SHA-256 is stored
//     in the refresh_tokens table; rotating it on every /api/auth/refresh
//     and detecting reuse (the same token presented twice) revokes the
//     entire family, so a stolen refresh cookie cannot be shared with the
//     legitimate user for long.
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

// AuthResponse is the body returned by register, login and refresh. The
// access token is the credential the SPA sends as Authorization: Bearer;
// the refresh token travels only in the HttpOnly cookie and never here.
type AuthResponse struct {
	User        User   `json:"user"`
	AccessToken string `json:"access_token"`
	ExpiresIn   int64  `json:"expires_in"` // seconds until the access token expires
}

// Config carries the auth settings shared by the service and the handler.
//
//   - AccessSecret signs the JWT (HS256). AccessTTL is its lifetime.
//   - RefreshSecret signs the cookie (HMAC-SHA256). RefreshTTL is the
//     refresh token lifetime (the cookie's Max-Age matches it).
//   - RefreshCookieName is the cookie used on the wire; RefreshCookieDomain
//     is the optional Domain attribute. It is empty by default, which makes
//     the cookie host-only: "localhost" is a public suffix, so a domain
//     cookie is rejected on subdomains and would leave admin.localhost with
//     no session cookie at all (see handler.setRefreshCookie).
//   - Secure marks the cookie HTTPS-only (true in production).
type Config struct {
	AccessSecret        []byte
	AccessTTL           time.Duration
	RefreshSecret       []byte
	RefreshTTL          time.Duration
	RefreshCookieName   string
	RefreshCookieDomain string
	Secure              bool
}
