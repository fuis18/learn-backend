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
// stores password hashes (never plaintext) and refresh token hashes
// (never the usable token a browser could replay).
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

// UserByID returns the public row for an authenticated request. RequireAuth
// calls this after parsing the access JWT: the JWT only proves "the bearer
// is user id X"; this lookup turns that into the current username and
// email so handlers and the SPA see fresh values rather than the snapshot
// baked into the token at login time.
func (r *Repository) UserByID(ctx context.Context, id int64) (User, error) {
	var u User
	err := r.pool.QueryRow(ctx,
		`SELECT id, username, email, created_at
		 FROM users
		 WHERE id = $1`,
		id).
		Scan(&u.ID, &u.Username, &u.Email, &u.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, apperr.Unauthorized("user not found")
	}
	if err != nil {
		return User{}, apperr.Internal("get user by id", err)
	}
	return u, nil
}

// CreateRefreshToken stores a new refresh token. rotatedFrom is the hash
// of the previous token this one rotated from (nil for a brand new
// session), kept for forensic queries; it does not affect lookups, which
// are keyed by token_hash.
func (r *Repository) CreateRefreshToken(ctx context.Context, tokenHash []byte, userID int64, rotatedFrom []byte, expiresAt time.Time) error {
	_, err := r.pool.Exec(ctx,
		`INSERT INTO refresh_tokens (token_hash, user_id, rotated_from, expires_at)
		 VALUES ($1, $2, $3, $4)`,
		tokenHash, userID, nullableBytes(rotatedFrom), expiresAt)
	if err != nil {
		return apperr.Internal("create refresh token", err)
	}
	return nil
}

// FindRefreshToken resolves a non-expired refresh token hash to its user.
// A row that does not exist (or is expired) returns the standard
// NotFound sentinel so the service can turn it into a 401.
func (r *Repository) FindRefreshToken(ctx context.Context, tokenHash []byte) (User, error) {
	var u User
	err := r.pool.QueryRow(ctx,
		`SELECT u.id, u.username, u.email, u.created_at
		 FROM refresh_tokens s
		 JOIN users u ON u.id = s.user_id
		 WHERE s.token_hash = $1 AND s.expires_at > now()`,
		tokenHash).
		Scan(&u.ID, &u.Username, &u.Email, &u.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, apperr.NotFound("refresh token not found")
	}
	if err != nil {
		return User{}, apperr.Internal("find refresh token", err)
	}
	return u, nil
}

// RotateRefreshToken atomically deletes the presented token and inserts
// a fresh one for the same user. If the presented token is no longer in
// the table (already rotated or revoked), the function returns
// ErrTokenReuse so the service can answer 401 and clear the cookie.
// rotatedFrom records the chain of rotations for a forensic query.
func (r *Repository) RotateRefreshToken(ctx context.Context, presentedHash, newHash []byte, userID int64, expiresAt time.Time) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return apperr.Internal("begin rotate refresh token", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tag, err := tx.Exec(ctx,
		`DELETE FROM refresh_tokens WHERE token_hash = $1`,
		presentedHash)
	if err != nil {
		return apperr.Internal("delete presented refresh token", err)
	}
	if tag.RowsAffected() == 0 {
		// The presented token is unknown to us. Either it was already
		// rotated (and the legitimate client is using the new one) or
		// it was revoked. Either way, refuse the refresh.
		return ErrTokenReuse
	}

	if _, err := tx.Exec(ctx,
		`INSERT INTO refresh_tokens (token_hash, user_id, rotated_from, expires_at)
		 VALUES ($1, $2, $3, $4)`,
		newHash, userID, nullableBytes(presentedHash), expiresAt); err != nil {
		return apperr.Internal("insert rotated refresh token", err)
	}
	return tx.Commit(ctx)
}

// DeleteRefreshToken removes one refresh token. Deleting a token that is
// already gone is not an error: logout stays idempotent.
func (r *Repository) DeleteRefreshToken(ctx context.Context, tokenHash []byte) error {
	if _, err := r.pool.Exec(ctx,
		`DELETE FROM refresh_tokens WHERE token_hash = $1`, tokenHash); err != nil {
		return apperr.Internal("delete refresh token", err)
	}
	return nil
}

// DeleteExpiredRefreshTokens performs opportunistic housekeeping so
// abandoned refresh tokens do not accumulate forever.
func (r *Repository) DeleteExpiredRefreshTokens(ctx context.Context) error {
	if _, err := r.pool.Exec(ctx,
		`DELETE FROM refresh_tokens WHERE expires_at <= now()`); err != nil {
		return apperr.Internal("delete expired refresh tokens", err)
	}
	return nil
}

// nullableBytes converts a nil or empty slice into a NULL for BYTEA
// columns. A zero-length rotated_from means "this is the first token in
// the session".
func nullableBytes(b []byte) any {
	if len(b) == 0 {
		return nil
	}
	return b
}
