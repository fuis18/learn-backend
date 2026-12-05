package auth

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"offline-first/internal/platform/apperr"
	"offline-first/internal/platform/db"
)

// Repository is the only file of the slice that knows pgx and SQL. It
// stores password hashes, never plaintext passwords, and session hashes,
// never the token a browser could replay.
type Repository struct {
	pool *pgxpool.Pool
}

// NewRepository binds the repository to the shared connection pool.
func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

// EmailTaken reports whether an account already uses this email,
// case-insensitively.
func (r *Repository) EmailTaken(ctx context.Context, email string) (bool, error) {
	var taken bool
	err := r.pool.QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM users WHERE lower(email) = lower($1))`,
		email).Scan(&taken)
	if err != nil {
		return false, apperr.Internal("check user email", err)
	}
	return taken, nil
}

// CreateUser inserts an account and returns the public row.
func (r *Repository) CreateUser(ctx context.Context, username, email, passwordHash string) (User, error) {
	var u User
	err := r.pool.QueryRow(ctx,
		`INSERT INTO users (username, email, password_hash)
		 VALUES ($1, $2, $3)
		 RETURNING id, username, email, created_at`,
		username, email, passwordHash).
		Scan(&u.ID, &u.Username, &u.Email, &u.CreatedAt)
	if _, ok := db.IsUniqueViolation(err); ok {
		return User{}, apperr.Conflict("email already registered")
	}
	if err != nil {
		return User{}, apperr.Internal("create user", err)
	}
	return u, nil
}

// UserByEmail returns the account plus its password hash for the login
// check. The hash is only ever used by the service.
func (r *Repository) UserByEmail(ctx context.Context, email string) (User, string, error) {
	var u User
	var passwordHash string
	err := r.pool.QueryRow(ctx,
		`SELECT id, username, email, created_at, password_hash
		 FROM users
		 WHERE lower(email) = lower($1)`,
		email).
		Scan(&u.ID, &u.Username, &u.Email, &u.CreatedAt, &passwordHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, "", apperr.NotFound("user not found")
	}
	if err != nil {
		return User{}, "", apperr.Internal("get user by email", err)
	}
	return u, passwordHash, nil
}

// CreateSession stores a new server-side session.
func (r *Repository) CreateSession(ctx context.Context, tokenHash []byte, userID int64, expiresAt time.Time) error {
	_, err := r.pool.Exec(ctx,
		`INSERT INTO sessions (token_hash, user_id, expires_at) VALUES ($1, $2, $3)`,
		tokenHash, userID, expiresAt)
	if err != nil {
		return apperr.Internal("create session", err)
	}
	return nil
}

// UserBySession resolves a non-expired session hash back to its account.
func (r *Repository) UserBySession(ctx context.Context, tokenHash []byte) (User, error) {
	var u User
	err := r.pool.QueryRow(ctx,
		`SELECT u.id, u.username, u.email, u.created_at
		 FROM sessions s
		 JOIN users u ON u.id = s.user_id
		 WHERE s.token_hash = $1 AND s.expires_at > now()`,
		tokenHash).
		Scan(&u.ID, &u.Username, &u.Email, &u.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, apperr.Unauthorized("invalid or expired session")
	}
	if err != nil {
		return User{}, apperr.Internal("get user by session", err)
	}
	return u, nil
}

// DeleteSession removes one session. Deleting a session that is already
// gone is not an error: logout stays idempotent.
func (r *Repository) DeleteSession(ctx context.Context, tokenHash []byte) error {
	if _, err := r.pool.Exec(ctx,
		`DELETE FROM sessions WHERE token_hash = $1`, tokenHash); err != nil {
		return apperr.Internal("delete session", err)
	}
	return nil
}

// DeleteExpiredSessions performs opportunistic housekeeping so abandoned
// sessions do not accumulate forever.
func (r *Repository) DeleteExpiredSessions(ctx context.Context) error {
	if _, err := r.pool.Exec(ctx,
		`DELETE FROM sessions WHERE expires_at <= now()`); err != nil {
		return apperr.Internal("delete expired sessions", err)
	}
	return nil
}
