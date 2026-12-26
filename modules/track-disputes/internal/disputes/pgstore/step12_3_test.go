package pgstore_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/disputes"
	"meridian/internal/disputes/pgstore"
	"meridian/internal/disputes/storetest"
)

// These tests know nothing about money. A hook here writes a line into a table of notes,
// and it could be anybody's.
func TestHooks(t *testing.T) {
	answer := func(d *disputes.Dispute) error { return d.SendEvidence("courier record", opened) }

	// withNotes returns a database with a table for the hooks.
	withNotes := func(t *testing.T) *pgxpool.Pool {
		t.Helper()
		pool := today(t)
		if _, err := pool.Exec(t.Context(), `CREATE TABLE notes (n int GENERATED ALWAYS AS IDENTITY, text text NOT NULL)`); err != nil {
			t.Fatal(err)
		}
		return pool
	}
	keep := func(ctx context.Context, tx pgx.Tx, before, after disputes.Dispute) error {
		_, err := tx.Exec(ctx, `INSERT INTO notes (text) VALUES ($1)`, strings.TrimSpace(before.Status().String()+" -> "+after.Status().String()))
		return err
	}
	wantNotes := func(t *testing.T, pool *pgxpool.Pool, want ...string) {
		t.Helper()
		rows, _ := pool.Query(t.Context(), `SELECT text FROM notes ORDER BY n`)
		got, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(got, want) {
			t.Errorf("the hooks have written %q; want %q", got, want)
		}
	}
	add := func(t *testing.T, store *pgstore.Store) disputes.Dispute {
		t.Helper()
		d, err := store.Add(t.Context(), storetest.NewDispute(t))
		if err != nil {
			t.Fatalf("Add returned the error %v; want none", err)
		}
		return d
	}

	t.Run("a hook hears of each change, with the dispute before and after it", func(t *testing.T) {
		pool := today(t)
		var before, after []disputes.Dispute
		store := pgstore.New(pool, func(_ context.Context, _ pgx.Tx, b, a disputes.Dispute) error {
			before, after = append(before, b), append(after, a)
			return nil
		})
		d := add(t, store)
		if _, err := store.Update(t.Context(), staff, d.ID(), answer); err != nil {
			t.Fatal(err)
		}
		if len(after) != 2 {
			t.Fatalf("after a new dispute and one change, the hook ran %d times; want 2", len(after))
		}
		if before[0].ID() != "" || after[0].ID() != d.ID() || after[0].Version() != 1 {
			t.Errorf("for the new dispute, the hook got %q, and then %q with version %d; want the empty dispute, and %s with version 1", before[0].ID(), after[0].ID(), after[0].Version(), d.ID())
		}
		if before[1].Status() != disputes.NeedsEvidence || before[1].Version() != 1 || after[1].Status() != disputes.EvidenceSent || after[1].Version() != 2 {
			t.Errorf("for the evidence, the hook got the dispute with the status %q, version %d, and then %q, version %d; want needs_evidence, 1, and evidence_sent, 2",
				before[1].Status(), before[1].Version(), after[1].Status(), after[1].Version())
		}
	})
	t.Run("what a hook writes is kept with the dispute", func(t *testing.T) {
		pool := withNotes(t)
		store := pgstore.New(pool, keep)
		d := add(t, store)
		if _, err := store.Update(t.Context(), staff, d.ID(), answer); err != nil {
			t.Fatal(err)
		}
		wantNotes(t, pool, "-> needs_evidence", "needs_evidence -> evidence_sent")
	})
	t.Run("when a hook says no, there's no new dispute, and the caller hears why", func(t *testing.T) {
		pool := withNotes(t)
		full := errors.New("the notebook is full")
		store := pgstore.New(pool, keep, func(context.Context, pgx.Tx, disputes.Dispute, disputes.Dispute) error { return full })
		if _, err := store.Add(t.Context(), storetest.NewDispute(t)); !errors.Is(err, full) {
			t.Errorf("the hook refused, and Add returned the error %v; want the one of the hook", err)
		}
		if _, err := store.Get(t.Context(), staff, "D-1"); !errors.Is(err, disputes.ErrNotFound) {
			t.Errorf("the hook refused the new dispute, and looking for it returned the error %v; want ErrNotFound", err)
		}
		wantNotes(t, pool)
	})
	t.Run("when a hook says no, a change isn't kept either", func(t *testing.T) {
		pool := withNotes(t)
		d := add(t, pgstore.New(pool))
		full := errors.New("the notebook is full")
		store := pgstore.New(pool, keep, func(context.Context, pgx.Tx, disputes.Dispute, disputes.Dispute) error { return full })
		if _, err := store.Update(t.Context(), staff, d.ID(), answer); !errors.Is(err, full) {
			t.Errorf("the hook refused, and Update returned the error %v; want the one of the hook", err)
		}
		now, err := store.Get(t.Context(), staff, d.ID())
		if err != nil {
			t.Fatal(err)
		}
		if now.Status() != disputes.NeedsEvidence || now.Version() != 1 {
			t.Errorf("the hook refused the change, and the dispute has the status %q and version %d; want needs_evidence and 1, as before", now.Status(), now.Version())
		}
		wantNotes(t, pool)
	})
	t.Run("a hook sees the change, and nobody else does until it's kept", func(t *testing.T) {
		pool := today(t)
		var inside, outside string
		store := pgstore.New(pool, func(ctx context.Context, tx pgx.Tx, before, after disputes.Dispute) error {
			if before.ID() == "" {
				return nil
			}
			const look = `SELECT status FROM disputes WHERE id = $1`
			return errors.Join(tx.QueryRow(ctx, look, after.ID()).Scan(&inside), pool.QueryRow(ctx, look, after.ID()).Scan(&outside))
		})
		d := add(t, store)
		if _, err := store.Update(t.Context(), staff, d.ID(), answer); err != nil {
			t.Fatal(err)
		}
		if inside != "evidence_sent" || outside != "needs_evidence" {
			t.Errorf("while the hook runs, its own transaction reads %q and everybody else reads %q; want evidence_sent and needs_evidence", inside, outside)
		}
	})
	t.Run("a change that the rules refuse runs no hook", func(t *testing.T) {
		pool := withNotes(t)
		store := pgstore.New(pool, keep)
		d := add(t, store)
		if _, err := store.Update(t.Context(), staff, d.ID(), func(d *disputes.Dispute) error { return d.Win(opened) }); err == nil {
			t.Fatal("a dispute without evidence was won")
		}
		wantNotes(t, pool, "-> needs_evidence")
	})
	t.Run("hooks run in their order, and after a no, no other one runs", func(t *testing.T) {
		pool := today(t)
		var ran []string
		say := func(name string, err error) pgstore.Hook {
			return func(context.Context, pgx.Tx, disputes.Dispute, disputes.Dispute) error {
				ran = append(ran, name)
				return err
			}
		}
		store := pgstore.New(pool, say("books", nil), say("events", errors.New("no")), say("letters", nil))
		if _, err := store.Add(t.Context(), storetest.NewDispute(t)); err == nil {
			t.Error("the second of three hooks refused, and Add returned no error")
		}
		if !slices.Equal(ran, []string{"books", "events"}) {
			t.Errorf("the hooks books, events and letters ran as %q; want books and events, because events refused", ran)
		}
	})
	t.Run("a hook that waits too long for somebody else's lock is trouble that passes", func(t *testing.T) {
		pool := withNotes(t)
		store := pgstore.New(pool, func(ctx context.Context, tx pgx.Tx, before, after disputes.Dispute) error {
			if _, err := tx.Exec(ctx, `SET LOCAL lock_timeout = '100ms'`); err != nil {
				return err
			}
			return keep(ctx, tx, before, after)
		})
		if err := pgx.BeginFunc(t.Context(), pool, func(tx pgx.Tx) error {
			if _, err := tx.Exec(t.Context(), `LOCK TABLE notes`); err != nil {
				return err
			}
			ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
			defer cancel()
			if _, err := store.Add(ctx, storetest.NewDispute(t)); !errors.Is(err, disputes.ErrBusy) {
				t.Errorf("a hook waited in vain for a lock, and Add returned the error %v; want ErrBusy", err)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	})
}
