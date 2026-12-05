package db

import (
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

// The two codes that must be recognised, and the neighbours that must not
// be swallowed: 23505 (unique) has its own helper, and a plain Go error
// means the database never answered.
func TestIsForeignKeyViolation(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{name: "nil", err: nil, want: false},
		{name: "non-postgres error", err: errors.New("connection refused"), want: false},
		{
			name: "foreign_key_violation (NO ACTION)",
			err:  &pgconn.PgError{Code: "23503"},
			want: true,
		},
		{
			name: "restrict_violation (ON DELETE RESTRICT)",
			err:  &pgconn.PgError{Code: "23001"},
			want: true,
		},
		{
			name: "unique_violation is not a foreign key",
			err:  &pgconn.PgError{Code: "23505"},
			want: false,
		},
		{
			name: "wrapped by fmt.Errorf",
			err:  fmt.Errorf("delete ingredient: %w", &pgconn.PgError{Code: "23001"}),
			want: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsForeignKeyViolation(tt.err); got != tt.want {
				t.Fatalf("IsForeignKeyViolation(%v) = %v, want %v", tt.err, got, tt.want)
			}
		})
	}
}
