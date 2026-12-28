package db

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pashagolub/pgxmock/v6"
)

var errBoom = errors.New("boom")

func TestMain(m *testing.M) {
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
	os.Exit(m.Run())
}

// newMock returns a pgxmock pool. When the test ends it checks that every
// expectation was met and resets the global Pool.
func newMock(t *testing.T) pgxmock.PgxPoolIface {
	t.Helper()
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock.NewPool: %v", err)
	}
	t.Cleanup(func() {
		Pool = nil
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})
	return mock
}

// stubNewPool replaces openPool for the duration of the test.
func stubNewPool(t *testing.T, fn func(context.Context, string) (PgxPool, error)) {
	t.Helper()
	prev := openPool
	openPool = fn
	t.Cleanup(func() { openPool = prev })
}

func TestEnv(t *testing.T) {
	t.Setenv("DB_TEST_KEY", "value")
	if got := env("DB_TEST_KEY", "fallback"); got != "value" {
		t.Fatalf("env = %q, want value", got)
	}
	t.Setenv("DB_TEST_KEY", "")
	if got := env("DB_TEST_KEY", "fallback"); got != "fallback" {
		t.Fatalf("env = %q, want fallback", got)
	}
}

func TestBuildDSNDefaults(t *testing.T) {
	for _, k := range []string{"DB_HOST", "DB_PORT", "DB_USER", "DB_PASSWORD", "DB_NAME", "DB_SSLMODE"} {
		t.Setenv(k, "")
	}
	target, dsn := buildDSN()
	if target != "localhost:5432/app (sslmode=disable)" {
		t.Fatalf("target = %q", target)
	}
	if dsn != "postgres://app:app123@localhost:5432/app?sslmode=disable" {
		t.Fatalf("dsn = %q", dsn)
	}
}

func TestBuildDSNEscapesCredentials(t *testing.T) {
	t.Setenv("DB_HOST", "postgres")
	t.Setenv("DB_PORT", "6543")
	t.Setenv("DB_USER", "us@r")
	t.Setenv("DB_PASSWORD", "p@ss:w/rd")
	t.Setenv("DB_NAME", "shop")
	t.Setenv("DB_SSLMODE", "require")

	target, dsn := buildDSN()
	if strings.Contains(target, "p@ss") {
		t.Fatalf("target leaks password: %q", target)
	}
	if target != "postgres:6543/shop (sslmode=require)" {
		t.Fatalf("target = %q", target)
	}
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatalf("dsn not parseable: %v", err)
	}
	pass, _ := u.User.Password()
	if u.User.Username() != "us@r" || pass != "p@ss:w/rd" {
		t.Fatalf("credentials not round-tripped: %q", dsn)
	}
}

func TestConnectIsIdempotent(t *testing.T) {
	Pool = newMock(t) // no expectations: nothing must be called
	stubNewPool(t, func(context.Context, string) (PgxPool, error) {
		t.Fatal("openPool must not be called when Pool is set")
		return nil, nil
	})
	if err := Connect(context.Background()); err != nil {
		t.Fatalf("Connect: %v", err)
	}
}

func TestConnectInvalidConfig(t *testing.T) {
	// The real openPool rejects an unknown sslmode without touching the network.
	t.Setenv("DB_SSLMODE", "bogus")
	Pool = nil
	err := Connect(context.Background())
	if err == nil || !strings.Contains(err.Error(), "invalid config") {
		t.Fatalf("err = %v, want invalid config", err)
	}
	if Pool != nil {
		t.Fatal("Pool must stay nil on error")
	}
}

func TestConnectPingFails(t *testing.T) {
	mock := newMock(t)
	mock.ExpectPing().WillReturnError(errBoom)
	mock.ExpectClose()
	stubNewPool(t, func(context.Context, string) (PgxPool, error) { return mock, nil })

	err := Connect(context.Background())
	if !errors.Is(err, errBoom) || !strings.Contains(err.Error(), "no answer from") {
		t.Fatalf("err = %v, want no answer", err)
	}
	if Pool != nil {
		t.Fatal("Pool must stay nil on error")
	}
}

func TestConnectAndClose(t *testing.T) {
	mock := newMock(t)
	mock.ExpectPing()
	mock.ExpectClose()
	var gotDSN string
	stubNewPool(t, func(_ context.Context, dsn string) (PgxPool, error) {
		gotDSN = dsn
		return mock, nil
	})

	if err := Connect(context.Background()); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	if Pool == nil || !strings.HasPrefix(gotDSN, "postgres://") {
		t.Fatalf("Pool not set or bad dsn %q", gotDSN)
	}

	Close()
	if Pool != nil {
		t.Fatal("Close must reset Pool")
	}
	Close() // no-op when already closed: a second ExpectClose is not needed
}

func TestNewPoolAttachesTracer(t *testing.T) {
	// pgxpool connects lazily, so no database is needed here.
	pool, err := newPool(context.Background(), "postgres://u:p@127.0.0.1:1/db?sslmode=disable")
	if err != nil {
		t.Fatalf("newPool: %v", err)
	}
	defer pool.Close()

	real, ok := pool.(*pgxpool.Pool)
	if !ok {
		t.Fatalf("newPool returned %T, want *pgxpool.Pool", pool)
	}
	if _, ok := real.Config().ConnConfig.Tracer.(queryTracer); !ok {
		t.Fatalf("tracer = %T, want queryTracer", real.Config().ConnConfig.Tracer)
	}
}

func TestNewPoolInvalidDSN(t *testing.T) {
	if _, err := newPool(context.Background(), "postgres://u:p@localhost/db?sslmode=bogus"); err == nil {
		t.Fatal("expected error for an invalid sslmode")
	}
}

func TestLoadDevEnv(t *testing.T) {
	const key = "DB_TEST_DOTENV"
	t.Setenv(key, "") // registers the restore of the original value
	if err := os.Unsetenv(key); err != nil {
		t.Fatal(err)
	}

	// ../.env.dev is tried first, then .env.dev in the working directory.
	dir := t.TempDir()
	work := filepath.Join(dir, "backend")
	if err := os.Mkdir(work, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(work, ".env.dev"), []byte(key+"=from-dotenv\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(work)

	loadDevEnv()
	if got := os.Getenv(key); got != "from-dotenv" {
		t.Fatalf("%s = %q, want from-dotenv", key, got)
	}

	// godotenv never overrides variables that are already set.
	t.Setenv(key, "from-env")
	loadDevEnv()
	if got := os.Getenv(key); got != "from-env" {
		t.Fatalf("%s = %q, want from-env", key, got)
	}
}

func TestLoadDevEnvWithoutFiles(t *testing.T) {
	t.Chdir(t.TempDir())
	loadDevEnv() // a missing .env.dev is not an error
}
