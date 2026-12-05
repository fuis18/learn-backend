package db

import (
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
)

// PostgreSQL error codes the repository layer reacts to. They live here,
// with the rest of the pgx/pgconn knowledge, so repositories only have to
// ask "which constraint fired?" instead of unwrapping pgconn themselves.

// IsUniqueViolation reports whether err is a PostgreSQL unique_violation
// (23505) and returns the name of the constraint that fired
// (products_code_key / sale_reports_sale_id_key / ...), so callers can
// answer 409 with the right message.
func IsUniqueViolation(err error) (constraint string, ok bool) {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return pgErr.ConstraintName, true
	}
	return "", false
}

// IsForeignKeyViolation reports whether err is a PostgreSQL foreign-key
// constraint failure, used to answer 409 when a row is still referenced.
// Two SQLSTATEs mean "the foreign key fired":
//
//   - 23503 foreign_key_violation: the default (NO ACTION) behaviour, and
//     also an INSERT/UPDATE pointing at a parent row that does not exist
//     (repositories turn that into 400 "not found").
//   - 23001 restrict_violation: raised by an ON DELETE RESTRICT clause,
//     which is what inventory.ingredients_id, recipes.ingredients_id and
//     recipes/ingredients units_id declare. Without this code a DELETE on
//     a still-referenced row fell through to apperr.Internal (500) instead
//     of the Conflict the callers already return.
func IsForeignKeyViolation(err error) bool {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return false
	}
	return pgErr.Code == "23503" || pgErr.Code == "23001"
}
