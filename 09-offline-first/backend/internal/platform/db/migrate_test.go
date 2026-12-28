package db

import (
	"context"
	"errors"
	"io/fs"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/pashagolub/pgxmock/v6"
)

// SQL fragments matched by pgxmock (its default matcher uses regexp).
var (
	sqlCreateMigrations = regexp.QuoteMeta("CREATE TABLE IF NOT EXISTS schema_migrations")
	sqlSelectVersions   = regexp.QuoteMeta("SELECT version FROM schema_migrations")
	sqlInsertVersion    = regexp.QuoteMeta("INSERT INTO schema_migrations (version) VALUES ($1)")
	sqlCreateProducts   = regexp.QuoteMeta("CREATE TABLE IF NOT EXISTS products")
)

// stubFS replaces migrationFS for the duration of the test.
func stubFS(t *testing.T, fsys fs.FS) {
	t.Helper()
	prev := migrationFS
	migrationFS = fsys
	t.Cleanup(func() { migrationFS = prev })
}

// expectBootstrap queues the schema_migrations creation and the read of
// the already applied versions.
func expectBootstrap(mock pgxmock.PgxPoolIface, applied ...string) {
	mock.ExpectExec(sqlCreateMigrations).WillReturnResult(pgxmock.NewResult("CREATE TABLE", 0))
	rows := mock.NewRows([]string{"version"})
	for _, v := range applied {
		rows.AddRow(v)
	}
	mock.ExpectQuery(sqlSelectVersions).WillReturnRows(rows)
}

func TestMigrateWithoutConnect(t *testing.T) {
	Pool = nil
	if err := Migrate(context.Background()); err == nil {
		t.Fatal("expected error when Pool is nil")
	}
}

func TestMigrateCreateTableFails(t *testing.T) {
	mock := newMock(t)
	mock.ExpectExec(sqlCreateMigrations).WillReturnError(errBoom)
	Pool = mock

	err := Migrate(context.Background())
	if !errors.Is(err, errBoom) || !strings.Contains(err.Error(), "creating schema_migrations") {
		t.Fatalf("err = %v", err)
	}
}

func TestMigrateAppliedVersionsErrors(t *testing.T) {
	cases := map[string]struct {
		expect func(pgxmock.PgxPoolIface)
		want   string
	}{
		"query": {
			expect: func(m pgxmock.PgxPoolIface) {
				m.ExpectQuery(sqlSelectVersions).WillReturnError(errBoom)
			},
			want: "reading schema_migrations",
		},
		"scan": {
			expect: func(m pgxmock.PgxPoolIface) {
				// NULL cannot be scanned into a string
				m.ExpectQuery(sqlSelectVersions).WillReturnRows(m.NewRows([]string{"version"}).AddRow(nil))
			},
			want: "scanning version",
		},
		"rows.Err": {
			expect: func(m pgxmock.PgxPoolIface) {
				m.ExpectQuery(sqlSelectVersions).WillReturnRows(
					m.NewRows([]string{"version"}).AddRow("001.sql").CloseError(errBoom))
			},
			want: "boom",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			mock := newMock(t)
			mock.ExpectExec(sqlCreateMigrations).WillReturnResult(pgxmock.NewResult("CREATE TABLE", 0))
			tc.expect(mock)
			Pool = mock

			err := Migrate(context.Background())
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestMigrateReadDirFails(t *testing.T) {
	stubFS(t, fstest.MapFS{}) // no "migrations" directory
	mock := newMock(t)
	expectBootstrap(mock)
	Pool = mock

	err := Migrate(context.Background())
	if err == nil || !strings.Contains(err.Error(), "reading embedded migrations") {
		t.Fatalf("err = %v", err)
	}
}

func TestMigrateAppliesEmbeddedMigrations(t *testing.T) {
	mock := newMock(t)
	expectBootstrap(mock)

	// The real FS ships every migration, each in its own transaction.
	entries, err := fs.ReadDir(embeddedMigrations, "migrations")
	if err != nil {
		t.Fatalf("reading embedded migrations: %v", err)
	}
	applied := 0
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".sql") {
			continue
		}
		mock.ExpectBegin()
		mock.ExpectExec(regexp.QuoteMeta("CREATE")).WillReturnResult(pgxmock.NewResult("CREATE", 0))
		mock.ExpectExec(sqlInsertVersion).WithArgs(e.Name()).WillReturnResult(pgxmock.NewResult("INSERT", 1))
		mock.ExpectCommit()
		applied++
	}
	if applied == 0 {
		t.Fatal("no embedded migrations found")
	}
	// The deferred Rollback after Commit gets pgx.ErrTxClosed and is ignored.
	Pool = mock

	if err := Migrate(context.Background()); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
}

func TestMigrateSkipsAppliedAndDirectories(t *testing.T) {
	stubFS(t, fstest.MapFS{
		"migrations/001_a.sql":    {Data: []byte("SELECT 1")},
		"migrations/002_b.sql":    {Data: []byte("SELECT 2")},
		"migrations/sub/keep.txt": {Data: []byte("")},
	})
	mock := newMock(t)
	expectBootstrap(mock, "001_a.sql")
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("SELECT 2")).WillReturnResult(pgxmock.NewResult("SELECT", 1))
	mock.ExpectExec(sqlInsertVersion).WithArgs("002_b.sql").WillReturnResult(pgxmock.NewResult("INSERT", 1))
	mock.ExpectCommit()
	Pool = mock

	if err := Migrate(context.Background()); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
}

func TestMigrateUpToDate(t *testing.T) {
	stubFS(t, fstest.MapFS{"migrations/001_a.sql": {Data: []byte("SELECT 1")}})
	mock := newMock(t)
	expectBootstrap(mock, "001_a.sql") // no Begin expected
	Pool = mock

	if err := Migrate(context.Background()); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
}

func TestMigrateBeginFails(t *testing.T) {
	mock := newMock(t)
	expectBootstrap(mock)
	mock.ExpectBegin().WillReturnError(errBoom)
	Pool = mock

	err := Migrate(context.Background())
	if !errors.Is(err, errBoom) || !strings.Contains(err.Error(), "beginning transaction") {
		t.Fatalf("err = %v", err)
	}
}

// brokenFS lists files but fails to read them.
type brokenFS struct{ fstest.MapFS }

func (b brokenFS) ReadFile(string) ([]byte, error) { return nil, errBoom }

func TestApplyOneReadFails(t *testing.T) {
	stubFS(t, brokenFS{fstest.MapFS{"migrations/001_a.sql": {Data: []byte("x")}}})
	Pool = newMock(t) // nothing must reach the database
	err := applyOne(context.Background(), "001_a.sql")
	if !errors.Is(err, errBoom) || !strings.Contains(err.Error(), "reading 001_a.sql") {
		t.Fatalf("err = %v", err)
	}
}

func TestApplyOneTransactionErrors(t *testing.T) {
	cases := map[string]struct {
		expect func(pgxmock.PgxPoolIface)
		want   string
	}{
		"sql": {
			expect: func(m pgxmock.PgxPoolIface) {
				m.ExpectExec(sqlCreateProducts).WillReturnError(errBoom)
				m.ExpectRollback()
			},
			want: "applying SQL",
		},
		"record version": {
			expect: func(m pgxmock.PgxPoolIface) {
				m.ExpectExec(sqlCreateProducts).WillReturnResult(pgxmock.NewResult("CREATE TABLE", 0))
				m.ExpectExec(sqlInsertVersion).WithArgs("001_create_products.sql").WillReturnError(errBoom)
				m.ExpectRollback()
			},
			want: "recording version",
		},
		"commit": {
			expect: func(m pgxmock.PgxPoolIface) {
				m.ExpectExec(sqlCreateProducts).WillReturnResult(pgxmock.NewResult("CREATE TABLE", 0))
				m.ExpectExec(sqlInsertVersion).WithArgs("001_create_products.sql").WillReturnResult(pgxmock.NewResult("INSERT", 1))
				m.ExpectCommit().WillReturnError(errBoom)
				m.ExpectRollback()
			},
			want: "committing transaction",
		},
		"commit and rollback": {
			// The rollback failure is only logged; the commit error is returned.
			expect: func(m pgxmock.PgxPoolIface) {
				m.ExpectExec(sqlCreateProducts).WillReturnResult(pgxmock.NewResult("CREATE TABLE", 0))
				m.ExpectExec(sqlInsertVersion).WithArgs("001_create_products.sql").WillReturnResult(pgxmock.NewResult("INSERT", 1))
				m.ExpectCommit().WillReturnError(errBoom)
				m.ExpectRollback().WillReturnError(errors.New("conn lost"))
			},
			want: "committing transaction",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			// applyOne reads the file first: stub it so the name and DDL of
			// the test do not depend on the embedded set of phase 7.
			stubFS(t, fstest.MapFS{
				"migrations/001_create_products.sql": {Data: []byte("CREATE TABLE IF NOT EXISTS products")},
			})
			mock := newMock(t)
			mock.ExpectBegin()
			tc.expect(mock)
			Pool = mock

			err := applyOne(context.Background(), "001_create_products.sql")
			if !errors.Is(err, errBoom) || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
		})
	}
}
