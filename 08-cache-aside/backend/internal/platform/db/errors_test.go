package db

import (
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestIsUniqueViolation(t *testing.T) {
	cases := map[string]struct {
		err        error
		wantOK     bool
		wantConstr string
	}{
		"unique": {
			&pgconn.PgError{Code: "23505", ConstraintName: "products_code_key"},
			true, "products_code_key",
		},
		"wrapped": {
			fmt.Errorf("insert: %w", &pgconn.PgError{Code: "23505", ConstraintName: "products_name_lower_key"}),
			true, "products_name_lower_key",
		},
		"other pg":    {&pgconn.PgError{Code: "23503"}, false, ""},
		"plain error": {errBoom, false, ""},
		"nil":         {nil, false, ""},
	}
	for name, tc := range cases {
		constraint, ok := IsUniqueViolation(tc.err)
		if ok != tc.wantOK || constraint != tc.wantConstr {
			t.Errorf("%s: IsUniqueViolation = (%q, %v), want (%q, %v)",
				name, constraint, ok, tc.wantConstr, tc.wantOK)
		}
	}
}

func TestIsForeignKeyViolation(t *testing.T) {
	cases := map[string]error{
		"unique":     &pgconn.PgError{Code: "23505"},
		"fk":         &pgconn.PgError{Code: "23503"},
		"wrapped fk": fmt.Errorf("delete: %w", &pgconn.PgError{Code: "23503"}),
		"plain":      errBoom,
		"nil":        nil,
	}
	want := map[string]bool{"unique": false, "fk": true, "wrapped fk": true, "plain": false, "nil": false}
	for name, err := range cases {
		if got := IsForeignKeyViolation(err); got != want[name] {
			t.Errorf("%s: IsForeignKeyViolation = %v, want %v", name, got, want[name])
		}
	}
}
