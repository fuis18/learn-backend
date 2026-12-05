package auth

import (
	"context"
	"errors"
	"log/slog"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"offline-first/internal/platform/apperr"
	"offline-first/internal/platform/logger"
	"offline-first/internal/platform/metrics"
)

// repository is the narrow surface the service needs. The concrete
// *Repository implements it; tests can use an in-memory fake without a
// PostgreSQL server.
type repository interface {
	EmailTaken(ctx context.Context, email string) (bool, error)
	CreateUser(ctx context.Context, username, email, passwordHash string) (User, error)
	UserByEmail(ctx context.Context, email string) (User, string, error)
	UserByID(ctx context.Context, id int64) (User, error)

	CreateRefreshToken(ctx context.Context, tokenHash []byte, userID int64, rotatedFrom []byte, expiresAt time.Time) error
	FindRefreshToken(ctx context.Context, tokenHash []byte) (User, error)
	RotateRefreshToken(ctx context.Context, presentedHash, newHash []byte, userID int64, expiresAt time.Time) error
	DeleteRefreshToken(ctx context.Context, tokenHash []byte) error
	DeleteExpiredRefreshTokens(ctx context.Context) error
}

// Service owns the auth rules: validation, argon2id, access JWT issuance,
// refresh token rotation and the generic login failure. It never sees an
// *http.Request or a cookie.
type Service struct {
	repo       repository
	accessSK   []byte
	accessTTL  time.Duration
	refreshSK  []byte
	refreshTTL time.Duration
	dummyHash  string
}

// NewService wires the service to its repository and auth config.
func NewService(repo repository, cfg Config) *Service {
	if cfg.AccessTTL <= 0 {
		cfg.AccessTTL = defaultAccessTTL
	}
	if cfg.RefreshTTL <= 0 {
		cfg.RefreshTTL = defaultRefreshTTL
	}

	// A valid hash used when the email does not exist, so an unknown
	// account costs roughly the same as a wrong password.
	dummyHash, _ := hashPassword("timing-equalizer-not-a-real-password")

	return &Service{
		repo:       repo,
		accessSK:   cfg.AccessSecret,
		accessTTL:  cfg.AccessTTL,
		refreshSK:  cfg.RefreshSecret,
		refreshTTL: cfg.RefreshTTL,
		dummyHash:  dummyHash,
	}
}

// Register validates the payload, hashes the password, creates the
// account and opens a new session (access JWT + refresh token).
func (s *Service) Register(ctx context.Context, in RegisterInput) (AuthResponse, RefreshToken, error) {
	username, email, password, msg := validateRegister(in)
	if msg != "" {
		return AuthResponse{}, RefreshToken{}, apperr.Invalid(msg)
	}

	taken, err := s.repo.EmailTaken(ctx, email)
	if err != nil {
		return AuthResponse{}, RefreshToken{}, err
	}
	if taken {
		return AuthResponse{}, RefreshToken{}, apperr.Conflict("email already registered")
	}

	passwordHash, err := hashPassword(password)
	if err != nil {
		return AuthResponse{}, RefreshToken{}, apperr.Internal("hash password", err)
	}

	u, err := s.repo.CreateUser(ctx, username, email, passwordHash)
	if err != nil {
		return AuthResponse{}, RefreshToken{}, err
	}

	refresh, err := s.issueRefresh(ctx, u.ID, nil)
	if err != nil {
		return AuthResponse{}, RefreshToken{}, err
	}

	access, err := newAccessToken(s.accessSK, u, s.accessTTL)
	if err != nil {
		return AuthResponse{}, RefreshToken{}, apperr.Internal("sign access token", err)
	}

	logger.From(ctx).Info("user registered", slog.Int64("user_id", u.ID))
	metrics.AuthRegistrations.Inc()

	return AuthResponse{User: u, AccessToken: access, ExpiresIn: int64(s.accessTTL.Seconds())}, refresh, nil
}

// Login checks the credentials and opens a new session. Every credential
// failure is the same 401 message, and an unknown email still runs a
// dummy hash so response time does not reveal whether the account exists.
func (s *Service) Login(ctx context.Context, in LoginInput) (AuthResponse, RefreshToken, error) {
	email := strings.TrimSpace(in.Email)
	if email == "" || in.Password == "" {
		return AuthResponse{}, RefreshToken{}, apperr.Invalid("email and password are required")
	}

	u, passwordHash, err := s.repo.UserByEmail(ctx, email)
	if err != nil {
		if apperr.KindOf(err) == apperr.KindNotFound {
			verifyPassword(s.dummyHash, in.Password)
			s.failedLogin(ctx)
			return AuthResponse{}, RefreshToken{}, apperr.Unauthorized("invalid email or password")
		}
		return AuthResponse{}, RefreshToken{}, err
	}

	if !verifyPassword(passwordHash, in.Password) {
		s.failedLogin(ctx)
		return AuthResponse{}, RefreshToken{}, apperr.Unauthorized("invalid email or password")
	}

	refresh, err := s.issueRefresh(ctx, u.ID, nil)
	if err != nil {
		return AuthResponse{}, RefreshToken{}, err
	}

	access, err := newAccessToken(s.accessSK, u, s.accessTTL)
	if err != nil {
		return AuthResponse{}, RefreshToken{}, apperr.Internal("sign access token", err)
	}

	logger.From(ctx).Info("user logged in", slog.Int64("user_id", u.ID))
	metrics.AuthLogins.Inc()

	return AuthResponse{User: u, AccessToken: access, ExpiresIn: int64(s.accessTTL.Seconds())}, refresh, nil
}

// Refresh validates the signed refresh cookie, rotates it (the old
// token_hash is deleted and a fresh one is inserted atomically) and
// returns a new access JWT plus the new refresh cookie value.
//
// Reuse: if the presented token is no longer in the table (already
// rotated or revoked), the service answers 401 and the handler clears
// the cookie. The legitimate client must log in again.
func (s *Service) Refresh(ctx context.Context, signedCookie string) (AuthResponse, RefreshToken, error) {
	raw, err := verifyRefreshToken(s.refreshSK, signedCookie)
	if err != nil {
		return AuthResponse{}, RefreshToken{}, apperr.Unauthorized("invalid or expired refresh token")
	}
	presentedHash := hashRefreshToken(raw)

	u, err := s.repo.FindRefreshToken(ctx, presentedHash)
	if err != nil {
		if apperr.KindOf(err) == apperr.KindNotFound {
			return AuthResponse{}, RefreshToken{}, apperr.Unauthorized("invalid or expired refresh token")
		}
		return AuthResponse{}, RefreshToken{}, err
	}

	newRefresh, err := newRefreshToken(s.refreshSK, s.refreshTTL)
	if err != nil {
		return AuthResponse{}, RefreshToken{}, apperr.Internal("create refresh token", err)
	}

	if err := s.repo.RotateRefreshToken(ctx, presentedHash, newRefresh.Hash, u.ID, newRefresh.ExpiresAt); err != nil {
		if errors.Is(err, ErrTokenReuse) {
			return AuthResponse{}, RefreshToken{}, apperr.Unauthorized("invalid or expired refresh token")
		}
		return AuthResponse{}, RefreshToken{}, err
	}
	_ = s.repo.DeleteExpiredRefreshTokens(ctx)

	// Re-read the user so the access JWT carries fresh email/username
	// rather than the snapshot baked in at login time.
	fresh, err := s.repo.UserByID(ctx, u.ID)
	if err != nil {
		return AuthResponse{}, RefreshToken{}, err
	}
	access, err := newAccessToken(s.accessSK, fresh, s.accessTTL)
	if err != nil {
		return AuthResponse{}, RefreshToken{}, apperr.Internal("sign access token", err)
	}

	return AuthResponse{User: fresh, AccessToken: access, ExpiresIn: int64(s.accessTTL.Seconds())}, newRefresh, nil
}

// Authenticate validates the access JWT signature and expiry and resolves
// its subject to a current user via the database. The JWT itself is
// stateless (no DB lookup to verify the signature), but the user lookup
// keeps the username/email fresh in case they changed since login.
func (s *Service) Authenticate(ctx context.Context, bearer string) (User, error) {
	claims, err := parseAccessToken(s.accessSK, bearer)
	if err != nil {
		return User{}, apperr.Unauthorized("invalid or expired access token")
	}
	id, err := parseUserID(claims.Sub)
	if err != nil {
		return User{}, apperr.Unauthorized("invalid or expired access token")
	}
	return s.repo.UserByID(ctx, id)
}

// Logout removes the refresh token behind the cookie. An absent, forged
// or already deleted token is not an error: the browser cookie is cleared
// anyway.
func (s *Service) Logout(ctx context.Context, signedCookie string) error {
	if signedCookie == "" {
		return nil
	}
	raw, err := verifyRefreshToken(s.refreshSK, signedCookie)
	if err != nil {
		return nil
	}
	if err := s.repo.DeleteRefreshToken(ctx, hashRefreshToken(raw)); err != nil {
		return err
	}
	logger.From(ctx).Info("user logged out")
	return nil
}

// issueRefresh creates a new refresh token for userID and stores its hash.
// rotatedFrom is the hash of the token being replaced (nil for the first
// token in a session). It also opportunistically sweeps expired tokens.
func (s *Service) issueRefresh(ctx context.Context, userID int64, rotatedFrom []byte) (RefreshToken, error) {
	refresh, err := newRefreshToken(s.refreshSK, s.refreshTTL)
	if err != nil {
		return RefreshToken{}, apperr.Internal("create refresh token", err)
	}
	if err := s.repo.CreateRefreshToken(ctx, refresh.Hash, userID, rotatedFrom, refresh.ExpiresAt); err != nil {
		return RefreshToken{}, err
	}
	_ = s.repo.DeleteExpiredRefreshTokens(ctx)
	return refresh, nil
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

// parseUserID parses the JWT "sub" claim (a decimal user id as a string).
// Anything that is not a positive integer fails as an invalid token.
func parseUserID(sub string) (int64, error) {
	var id int64
	for _, r := range sub {
		if r < '0' || r > '9' {
			return 0, errInvalidAccessToken
		}
		id = id*10 + int64(r-'0')
		if id <= 0 {
			return 0, errInvalidAccessToken
		}
	}
	if id <= 0 {
		return 0, errInvalidAccessToken
	}
	return id, nil
}
