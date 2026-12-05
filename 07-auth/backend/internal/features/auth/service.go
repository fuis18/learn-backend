package auth

import (
	"context"
	"log/slog"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"auth/internal/platform/apperr"
	"auth/internal/platform/logger"
	"auth/internal/platform/metrics"
)

// repository is the narrow surface the service needs. The concrete
// *Repository implements it; tests can use an in-memory fake without a
// PostgreSQL server.
type repository interface {
	EmailTaken(ctx context.Context, email string) (bool, error)
	CreateUser(ctx context.Context, username, email, passwordHash string) (User, error)
	UserByEmail(ctx context.Context, email string) (User, string, error)
	CreateSession(ctx context.Context, tokenHash []byte, userID int64, expiresAt time.Time) error
	UserBySession(ctx context.Context, tokenHash []byte) (User, error)
	DeleteSession(ctx context.Context, tokenHash []byte) error
	DeleteExpiredSessions(ctx context.Context) error
}

// Service owns the auth rules: validation, argon2id, session creation and
// the generic login failure. It never sees an *http.Request or a cookie.
type Service struct {
	repo       repository
	ttl        time.Duration
	cookieName string
	secure     bool
	dummyHash  string
}

// NewService wires the service to its repository and session config.
func NewService(repo repository, cfg Config) *Service {
	if cfg.TTL <= 0 {
		cfg.TTL = defaultSessionTTL
	}
	if cfg.CookieName == "" {
		cfg.CookieName = defaultCookieName
	}

	// A valid hash used when the email does not exist, so an unknown account
	// costs roughly the same as a wrong password.
	dummyHash, _ := hashPassword("timing-equalizer-not-a-real-password")

	return &Service{
		repo:       repo,
		ttl:        cfg.TTL,
		cookieName: cfg.CookieName,
		secure:     cfg.Secure,
		dummyHash:  dummyHash,
	}
}

// Register validates the payload, hashes the password, creates the account
// and logs the user in with a new server-side session.
func (s *Service) Register(ctx context.Context, in RegisterInput) (User, Session, error) {
	username, email, password, msg := validateRegister(in)
	if msg != "" {
		return User{}, Session{}, apperr.Invalid(msg)
	}

	taken, err := s.repo.EmailTaken(ctx, email)
	if err != nil {
		return User{}, Session{}, err
	}
	if taken {
		return User{}, Session{}, apperr.Conflict("email already registered")
	}

	passwordHash, err := hashPassword(password)
	if err != nil {
		return User{}, Session{}, apperr.Internal("hash password", err)
	}

	u, err := s.repo.CreateUser(ctx, username, email, passwordHash)
	if err != nil {
		return User{}, Session{}, err
	}

	session, sessionHash, err := newSession(s.ttl)
	if err != nil {
		return User{}, Session{}, apperr.Internal("create session token", err)
	}
	if err := s.repo.CreateSession(ctx, sessionHash, u.ID, session.ExpiresAt); err != nil {
		return User{}, Session{}, err
	}
	_ = s.repo.DeleteExpiredSessions(ctx)

	logger.From(ctx).Info("user registered", slog.Int64("user_id", u.ID))
	metrics.AuthRegistrations.Inc()

	return u, session, nil
}

// Login checks the credentials and opens a new session. Every credential
// failure is the same 401 message, and an unknown email still runs a dummy
// hash so response time does not reveal whether the account exists.
func (s *Service) Login(ctx context.Context, in LoginInput) (User, Session, error) {
	email := strings.TrimSpace(in.Email)
	if email == "" || in.Password == "" {
		return User{}, Session{}, apperr.Invalid("email and password are required")
	}

	u, passwordHash, err := s.repo.UserByEmail(ctx, email)
	if err != nil {
		if apperr.KindOf(err) == apperr.KindNotFound {
			verifyPassword(s.dummyHash, in.Password)
			s.failedLogin(ctx)
			return User{}, Session{}, apperr.Unauthorized("invalid email or password")
		}
		return User{}, Session{}, err
	}

	if !verifyPassword(passwordHash, in.Password) {
		s.failedLogin(ctx)
		return User{}, Session{}, apperr.Unauthorized("invalid email or password")
	}

	session, sessionHash, err := newSession(s.ttl)
	if err != nil {
		return User{}, Session{}, apperr.Internal("create session token", err)
	}
	if err := s.repo.CreateSession(ctx, sessionHash, u.ID, session.ExpiresAt); err != nil {
		return User{}, Session{}, err
	}
	_ = s.repo.DeleteExpiredSessions(ctx)

	logger.From(ctx).Info("user logged in", slog.Int64("user_id", u.ID))
	metrics.AuthLogins.Inc()

	return u, session, nil
}

// Authenticate hashes the opaque cookie token and resolves its server-side
// session to a user. Phase 7 has no cookie signature, so the database is the
// only authority on whether a session exists: a forged or expired token
// simply matches no row and comes back as a 401.
func (s *Service) Authenticate(ctx context.Context, cookieValue string) (User, error) {
	if cookieValue == "" {
		return User{}, apperr.Unauthorized("invalid or expired session")
	}
	return s.repo.UserBySession(ctx, hashSessionToken(cookieValue))
}

// Logout removes the session behind the cookie. An absent or already deleted
// session is not an error: the browser cookie is cleared anyway, and a
// DELETE that matches no row is a no-op at the database level.
func (s *Service) Logout(ctx context.Context, cookieValue string) error {
	if cookieValue == "" {
		return nil
	}
	if err := s.repo.DeleteSession(ctx, hashSessionToken(cookieValue)); err != nil {
		return err
	}
	logger.From(ctx).Info("user logged out")
	return nil
}

func (s *Service) failedLogin(ctx context.Context) {
	metrics.AuthFailedLogins.Inc()
	logger.From(ctx).Warn("login failed", slog.String("reason", "invalid credentials"))
}

// validateRegister normalizes the input and returns a client-safe message
// when it is invalid.
func validateRegister(in RegisterInput) (username, email, password, msg string) {
	username = strings.TrimSpace(in.Username)
	email = strings.ToLower(strings.TrimSpace(in.Email))
	password = in.Password

	switch {
	case username == "":
		return "", "", "", "username is required"
	case utf8.RuneCountInString(username) > 80:
		return "", "", "", "username must be at most 80 characters"
	case email == "":
		return "", "", "", "email is required"
	case !validEmail(email):
		return "", "", "", "email must be a valid address"
	case utf8.RuneCountInString(password) < 8:
		return "", "", "", "password must be at least 8 characters"
	case utf8.RuneCountInString(password) > 128:
		return "", "", "", "password must be at most 128 characters"
	}
	return username, email, password, ""
}

func validEmail(email string) bool {
	if len(email) > 254 {
		return false
	}
	addr, err := mail.ParseAddress(email)
	return err == nil && addr.Name == "" && addr.Address == email
}
