package acl

// Shared test-database plumbing for the range.
//
// The DB-backed tests need the local Postgres described in README.md (port
// 55432, database acl). The DSN can be overridden with DATABASE_URL (owner /
// superuser role) and APP_DATABASE_URL (the limited meridian_app role). When
// no database is reachable the tests skip instead of failing, so
// `go test ./...` stays green on a machine without Postgres.

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	defaultOwnerDSN = "postgres://abbey@127.0.0.1:55432/acl"
	defaultAppDSN   = "postgres://meridian_app:app@127.0.0.1:55432/acl"
)

// ownerDSN returns the DSN for the owner/superuser role: DATABASE_URL when set,
// otherwise the local default.
func ownerDSN() string {
	if v := os.Getenv("DATABASE_URL"); v != "" {
		return v
	}
	return defaultOwnerDSN
}

// appDSN returns the DSN for the limited meridian_app role: APP_DATABASE_URL
// when set, otherwise the local default.
func appDSN() string {
	if v := os.Getenv("APP_DATABASE_URL"); v != "" {
		return v
	}
	return defaultAppDSN
}

// testPool connects to dsn and skips the test when Postgres is unreachable.
// A malformed DSN is still a fatal error — that is a configuration mistake, not
// a missing database.
func testPool(t *testing.T, dsn string) *pgxpool.Pool {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("bad Postgres DSN %q: %v", dsn, err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		t.Skipf("Postgres not reachable at %s (%v); skipping DB-backed test. See README.md for setup, or set DATABASE_URL.", dsn, err)
	}
	t.Cleanup(pool.Close)
	return pool
}
