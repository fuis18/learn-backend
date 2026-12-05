package auth

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	// defaultAccessTTL is short by design: a leaked access token is only
	// good for 15 minutes, and the SPA refreshes it silently via the
	// HttpOnly refresh cookie before it expires.
	defaultAccessTTL = 15 * time.Minute
	// defaultRefreshTTL is one week: long enough for a learning app, short
	// enough that an abandoned refresh token eventually disappears.
	defaultRefreshTTL = 7 * 24 * time.Hour
	// defaultRefreshCookieName is the cookie read by RequireAuth (for the
	// refresh endpoint) and the logout handler.
	defaultRefreshCookieName = "refresh_token"
	// minSecretLen keeps the JWT/cookie signing keys from being a
	// one-word placeholder. 32 bytes = 256 bits, the HS256 key size.
	minSecretLen = 32
)

// ConfigFromEnv builds the auth configuration from the environment:
//
//	JWT_ACCESS_SECRET          required, at least 32 characters
//	JWT_ACCESS_TTL             optional Go duration, default 15m
//	REFRESH_SECRET             required, at least 32 characters
//	REFRESH_TTL                optional Go duration, default 168h
//	REFRESH_COOKIE_NAME        optional, default "refresh_token"
//	REFRESH_COOKIE_DOMAIN      optional; leave it empty for a host-only
//	                           cookie. A "localhost" domain is rejected
//	                           by browsers on subdomains (see handler.go)
//	REFRESH_COOKIE_SECURE      optional bool, default false (true in prod)
//
// JWT_ACCESS_SECRET and REFRESH_SECRET MAY be the same value, but using
// two different secrets means a compromise of one does not immediately
// compromise the other.
func ConfigFromEnv() (Config, error) {
	cfg := Config{
		AccessTTL:           defaultAccessTTL,
		RefreshTTL:          defaultRefreshTTL,
		RefreshCookieName:   defaultRefreshCookieName,
		RefreshCookieDomain: strings.TrimSpace(os.Getenv("REFRESH_COOKIE_DOMAIN")),
	}

	accessSecret := strings.TrimSpace(os.Getenv("JWT_ACCESS_SECRET"))
	if len(accessSecret) < minSecretLen {
		return Config{}, fmt.Errorf("JWT_ACCESS_SECRET must be at least %d characters", minSecretLen)
	}
	cfg.AccessSecret = []byte(accessSecret)

	if raw := strings.TrimSpace(os.Getenv("JWT_ACCESS_TTL")); raw != "" {
		parsed, err := time.ParseDuration(raw)
		if err != nil {
			return Config{}, fmt.Errorf("invalid JWT_ACCESS_TTL %q: %w", raw, err)
		}
		if parsed <= 0 {
			return Config{}, fmt.Errorf("JWT_ACCESS_TTL must be positive")
		}
		cfg.AccessTTL = parsed
	}

	refreshSecret := strings.TrimSpace(os.Getenv("REFRESH_SECRET"))
	if len(refreshSecret) < minSecretLen {
		return Config{}, fmt.Errorf("REFRESH_SECRET must be at least %d characters", minSecretLen)
	}
	cfg.RefreshSecret = []byte(refreshSecret)

	if raw := strings.TrimSpace(os.Getenv("REFRESH_TTL")); raw != "" {
		parsed, err := time.ParseDuration(raw)
		if err != nil {
			return Config{}, fmt.Errorf("invalid REFRESH_TTL %q: %w", raw, err)
		}
		if parsed <= 0 {
			return Config{}, fmt.Errorf("REFRESH_TTL must be positive")
		}
		cfg.RefreshTTL = parsed
	}

	if name := strings.TrimSpace(os.Getenv("REFRESH_COOKIE_NAME")); name != "" {
		cfg.RefreshCookieName = name
	}

	if raw := strings.TrimSpace(os.Getenv("REFRESH_COOKIE_SECURE")); raw != "" {
		parsed, err := strconv.ParseBool(raw)
		if err != nil {
			return Config{}, fmt.Errorf("invalid REFRESH_COOKIE_SECURE %q: %w", raw, err)
		}
		cfg.Secure = parsed
	}

	return cfg, nil
}
