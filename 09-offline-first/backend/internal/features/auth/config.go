package auth

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	// defaultSessionTTL is one week: long enough for a learning app, short
	// enough that an abandoned session eventually disappears.
	defaultSessionTTL = 7 * 24 * time.Hour
	// defaultCookieName is the cookie read by RequireAuth and the handlers.
	defaultCookieName = "session"
	// minSecretLen keeps SESSION_SECRET from being a one-word placeholder.
	minSecretLen = 32
)

// ConfigFromEnv builds the session configuration from the environment:
//
//	SESSION_SECRET          required, at least 32 characters
//	SESSION_TTL             optional Go duration, default 168h
//	SESSION_COOKIE_NAME     optional, default "session"
//	SESSION_COOKIE_SECURE   optional bool, default false (true in production)
func ConfigFromEnv() (Config, error) {
	secret := strings.TrimSpace(os.Getenv("SESSION_SECRET"))
	if len(secret) < minSecretLen {
		return Config{}, fmt.Errorf("SESSION_SECRET must be at least %d characters", minSecretLen)
	}

	ttl := defaultSessionTTL
	if raw := strings.TrimSpace(os.Getenv("SESSION_TTL")); raw != "" {
		parsed, err := time.ParseDuration(raw)
		if err != nil {
			return Config{}, fmt.Errorf("invalid SESSION_TTL %q: %w", raw, err)
		}
		if parsed <= 0 {
			return Config{}, fmt.Errorf("SESSION_TTL must be positive")
		}
		ttl = parsed
	}

	name := strings.TrimSpace(os.Getenv("SESSION_COOKIE_NAME"))
	if name == "" {
		name = defaultCookieName
	}

	secure := false
	if raw := strings.TrimSpace(os.Getenv("SESSION_COOKIE_SECURE")); raw != "" {
		parsed, err := strconv.ParseBool(raw)
		if err != nil {
			return Config{}, fmt.Errorf("invalid SESSION_COOKIE_SECURE %q: %w", raw, err)
		}
		secure = parsed
	}

	return Config{
		Secret:     []byte(secret),
		TTL:        ttl,
		CookieName: name,
		Secure:     secure,
	}, nil
}
