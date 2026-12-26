package versions_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/pgtest"
	"meridian/internal/versions"
)

func newTable(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := pgtest.Pool(t)
	if err := versions.Create(t.Context(), pool); err != nil {
		t.Fatalf("Create: %v", err)
	}
	return pool
}

// A question is Newer or InTurn.
type question func(ctx context.Context, tx pgx.Tx, listener, about string, version int64) (bool, error)

// ask asks in a transaction of its own, and commits.
func ask(ctx context.Context, pool *pgxpool.Pool, q question, listener, about string, version int64) (use bool, err error) {
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		use, err = q(ctx, tx, listener, about, version)
		return err
	})
	return use, err
}

// want asks, and compares the answer.
func want(t *testing.T, pool *pgxpool.Pool, q question, listener, about string, version int64, use bool, why string) {
	t.Helper()
	got, err := ask(t.Context(), pool, q, listener, about, version)
	if err != nil {
		t.Fatalf("version %d of %s for %s: the error is %v, want none", version, about, listener, err)
	}
	if got != use {
		t.Errorf("version %d of %s for %s: got %v, want %v, because %s", version, about, listener, got, use, why)
	}
}

// both begins two transactions about D-17. The first one asks about its version and stays
// open until the second one has its answer or waits for the first. Then it commits.
func both(t *testing.T, pool *pgxpool.Pool, q question, first, second int64) (useFirst, useSecond bool, errSecond error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	answered := make(chan struct{})
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) (err error) {
		if useFirst, err = q(ctx, tx, "notify", "D-17", first); err != nil {
			close(answered)
			return err
		}
		go func() {
			defer close(answered)
			useSecond, errSecond = ask(ctx, pool, q, "notify", "D-17", second)
		}()
		for !waits(ctx, t, pool) {
			select {
			case <-answered:
				return nil
			case <-time.After(5 * time.Millisecond): // look again
			}
		}
		return nil
	})
	<-answered
	if err != nil {
		t.Fatalf("the first of two at the same moment got the error %v, want none", err)
	}
	return useFirst, useSecond, errSecond
}

// waits reports whether a transaction on this test's database stands in a queue.
func waits(ctx context.Context, t *testing.T, pool *pgxpool.Pool) (yes bool) {
	t.Helper()
	if err := pool.QueryRow(ctx, `
		SELECT EXISTS (SELECT FROM pg_stat_activity
			WHERE application_name = current_setting('application_name') AND cardinality(pg_blocking_pids(pid)) > 0)`).Scan(&yes); err != nil {
		t.Errorf("asking who waits: %v", err)
		return true
	}
	return yes
}

func TestNewer(t *testing.T) {
	t.Run("what is newer is used", func(t *testing.T) {
		pool := newTable(t)
		want(t, pool, versions.Newer, "notify", "D-17", 1, true, "it's the first that notify hears of D-17")
		want(t, pool, versions.Newer, "notify", "D-17", 2, true, "notify knows version 1")
		want(t, pool, versions.Newer, "notify", "D-17", 5, true, "notify knows version 2, and what lies between doesn't matter to it")
	})
	t.Run("old news is dropped, and doesn't change what the listener knows", func(t *testing.T) {
		pool := newTable(t)
		want(t, pool, versions.Newer, "notify", "D-17", 5, true, "it's the first that notify hears of D-17")
		want(t, pool, versions.Newer, "notify", "D-17", 1, false, "notify knows version 5")
		want(t, pool, versions.Newer, "notify", "D-17", 4, false, "notify knows version 5")
	})
	t.Run("a repeat is dropped", func(t *testing.T) {
		pool := newTable(t)
		want(t, pool, versions.Newer, "notify", "D-17", 2, true, "it's the first that notify hears of D-17")
		want(t, pool, versions.Newer, "notify", "D-17", 2, false, "notify knows version 2 already")
	})
	t.Run("another dispute and another listener have a note of their own", func(t *testing.T) {
		pool := newTable(t)
		want(t, pool, versions.Newer, "notify", "D-17", 5, true, "it's the first that notify hears of D-17")
		want(t, pool, versions.Newer, "notify", "D-22", 1, true, "only D-17 is at version 5")
		want(t, pool, versions.Newer, "worklist", "D-17", 1, true, "only notify is at version 5")
	})
	t.Run("when the work fails, the note is gone too", func(t *testing.T) {
		pool := newTable(t)
		down := errors.New("the disk is full")
		if err := pgx.BeginFunc(t.Context(), pool, func(tx pgx.Tx) error {
			if _, err := versions.Newer(t.Context(), tx, "notify", "D-17", 2); err != nil {
				t.Fatal(err)
			}
			return down
		}); !errors.Is(err, down) {
			t.Fatal(err)
		}
		want(t, pool, versions.Newer, "notify", "D-17", 2, true, "the transaction of the first try was rolled back")
	})
	t.Run("when two copies come at the same moment, the older event doesn't win", func(t *testing.T) {
		first, second, err := both(t, newTable(t), versions.Newer, 5, 1)
		if err != nil {
			t.Fatalf("version 1 came while a copy worked on version 5, and got the error %v, want none", err)
		}
		if !first || second {
			t.Errorf("version 5 came first and got %v; version 1 came before that was committed and got %v; want true and false", first, second)
		}
	})
}
