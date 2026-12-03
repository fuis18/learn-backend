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

// IsForeignKeyViolation reports whether err is a PostgreSQL
// foreign_key_violation (23503), used to answer 409 when a product still has
// sale items referencing it.
func IsForeignKeyViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23503"
}
