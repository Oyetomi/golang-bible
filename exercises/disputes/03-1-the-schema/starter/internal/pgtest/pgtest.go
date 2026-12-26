// Package pgtest gives a test a real PostgreSQL to work with.
//
//	pool := pgtest.Pool(t) // an empty database, only for this test
//
// The first test of a package that asks starts a server. It comes from the first
// of these that is there:
//
//  1. DISPUTES_TEST_DATABASE_URL, the address of a server that you run yourself
//  2. the programs of PostgreSQL 15 or later that are installed on this computer
//  3. docker run postgres:17
//
// A server from 2 or 3 is private: it has a random password, a free port and a
// folder of its own, and it's thrown away when the package's tests have ended,
// also when they were killed. A PostgreSQL that is already running is never
// touched, unless you name it in 1.
package pgtest

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// patience is how long one piece of cleaning up may take.
const patience = 10 * time.Second

// URL returns the address of an empty database that only this test uses. When the
// test ends, everything in it is removed.
func URL(t testing.TB) string {
	t.Helper()
	address, remove, err := Open(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := remove(); err != nil {
			t.Errorf("pgtest: cleaning up: %v", err)
		}
	})
	return address
}

// Pool returns connections to an empty database that only this test uses.
func Pool(t testing.TB) *pgxpool.Pool {
	t.Helper()
	pool, err := pgxpool.New(context.Background(), URL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		closed := make(chan struct{})
		go func() {
			pool.Close() // waits until every connection was given back
			close(closed)
		}()
		select {
		case <-closed:
		case <-time.After(patience):
			t.Error("a connection was never given back to the pool; look for a transaction without Commit or Rollback, or rows without Close")
		}
	})
	return pool
}

// Open is URL for a program that isn't a test, such as one that measures. The
// caller calls remove at the end.
//
// The "database" is really a schema: a named group of tables inside one database.
// The address makes it the only one that a connection sees. Making a schema takes
// far less time than making a database.
func Open(ctx context.Context) (address string, remove func() error, err error) {
	s, err := theServer()
	if err != nil {
		return "", nil, fmt.Errorf("pgtest: %w", err)
	}
	schema := fmt.Sprintf("%s%d", s.prefix, schemas.Add(1))
	if err := s.exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		return "", nil, fmt.Errorf("pgtest: %w", err)
	}
	at := *s.url
	q := at.Query()
	q.Set("search_path", schema)
	q.Set("application_name", schema) // so that drop can find these connections
	at.RawQuery = q.Encode()
	return at.String(), func() error { return s.drop(schema) }, nil
}

var schemas atomic.Int64 // how many this process has made

// A server is where the schemas are, and how to reach it.
type server struct {
	url    *url.URL
	prefix string // starts the name of every schema of this run
}

func newServer(address, run string) (server, error) {
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "postgres" && u.Scheme != "postgresql" {
		return server{}, errors.New("the address of the test server must look like postgres://user:password@host:5432/name")
	}
	return server{u, "pgtest_" + run + "_"}, nil
}

func (s server) exec(ctx context.Context, sql string, args ...any) error {
	conn, err := pgx.Connect(ctx, s.url.String())
	if err != nil {
		return err
	}
	defer conn.Close(ctx)
	_, err = conn.Exec(ctx, sql, args...)
	return err
}

// drop removes a schema with everything in it. A connection that is still open can
// hold a lock on one of its tables, so those are ended first.
func (s server) drop(schema string) error {
	ctx, cancel := context.WithTimeout(context.Background(), patience)
	defer cancel()
	if err := s.exec(ctx, "SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE application_name = $1", schema); err != nil {
		return err
	}
	return s.exec(ctx, "DROP SCHEMA IF EXISTS "+schema+" CASCADE")
}

// dropAll removes every schema of this run.
func (s server) dropAll() error {
	ctx, cancel := context.WithTimeout(context.Background(), patience)
	defer cancel()
	conn, err := pgx.Connect(ctx, s.url.String())
	if err != nil {
		return err
	}
	defer conn.Close(ctx)
	rows, _ := conn.Query(ctx, "SELECT nspname FROM pg_namespace WHERE starts_with(nspname, $1)", s.prefix)
	left, err := pgx.CollectRows(rows, pgx.RowTo[string]) // this also returns the error of Query
	for _, schema := range left {
		err = errors.Join(err, s.drop(schema))
	}
	return err
}
