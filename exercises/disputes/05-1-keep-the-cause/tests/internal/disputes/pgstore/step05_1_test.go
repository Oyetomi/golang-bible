package pgstore_test

import (
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/disputes"
	"meridian/internal/disputes/pgstore"
	"meridian/internal/pgtest"
)

func TestDatabaseErrors(t *testing.T) {
	// open returns a store whose changes wait a tenth of a second for their turn, and
	// one dispute in it.
	open := func(t *testing.T) (*pgxpool.Pool, *pgstore.Store) {
		t.Helper()
		pool, err := pgxpool.New(t.Context(), pgtest.URL(t)+"&lock_timeout=100ms")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(pool.Close)
		if err := pgstore.Migrate(t.Context(), pool); err != nil {
			t.Fatal(err)
		}
		store := pgstore.New(pool)
		opened := time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC)
		if _, err := store.Add(t.Context(), disputes.Dispute{
			MerchantID: "M-4", PaymentID: "P-88", AmountCents: 4250, Currency: "USD", Reason: "goods_not_received",
			Status: disputes.NeedsEvidence, OpenedAt: opened, EvidenceDueAt: opened.Add(disputes.EvidenceWindow),
		}); err != nil {
			t.Fatal(err)
		}
		return pool, store
	}
	nothing := func(*disputes.Dispute) error { return nil }

	t.Run("a change that waits too long for its turn is ErrBusy, and Postgres's own words are the cause", func(t *testing.T) {
		t.Parallel()
		pool, store := open(t)
		tx, err := pool.Begin(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(t.Context())
		if _, err := tx.Exec(t.Context(), "SELECT * FROM disputes WHERE id = 'D-1' FOR UPDATE"); err != nil {
			t.Fatal(err)
		}
		_, err = store.Update(t.Context(), staff, "D-1", nothing)
		if !errors.Is(err, disputes.ErrBusy) {
			t.Errorf("somebody else had D-1, and Update returned the error %v; want ErrBusy", err)
		}
		if pg, ok := errors.AsType[*pgconn.PgError](err); !ok || pg.Code != "55P03" {
			t.Errorf("Update returned the error %v, and there is no *pgconn.PgError with the code 55P03 in it; want it as the cause", err)
		}
		if err := tx.Rollback(t.Context()); err != nil {
			t.Fatal(err)
		}
		if _, err := store.Update(t.Context(), staff, "D-1", nothing); err != nil {
			t.Errorf("when D-1 was free again, Update returned the error %v; want none", err)
		}
	})
	t.Run("any other trouble of the database is ours, and says what we were doing", func(t *testing.T) {
		t.Parallel()
		pool, store := open(t)
		if _, err := pool.Exec(t.Context(), "ALTER TABLE disputes RENAME TO moved"); err != nil {
			t.Fatal(err)
		}
		_, err := store.Get(t.Context(), staff, "D-1")
		const want = `get dispute D-1: ERROR: relation "disputes" does not exist (SQLSTATE 42P01)`
		if err == nil || err.Error() != want || disputes.KindOf(err) != disputes.KindBroken {
			t.Errorf("without its table, Get returned the error\n%v\nof the kind %q; want\n%s\nof the kind %q", err, disputes.KindOf(err), want, disputes.KindBroken)
		}
	})
	t.Run("a program that starts while another one is migrating waits for it, however short the limit for changes is", func(t *testing.T) {
		t.Parallel()
		url := pgtest.URL(t) + "&lock_timeout=100ms"
		pool, err := pgxpool.New(t.Context(), url)
		if err != nil {
			t.Fatal(err)
		}
		defer pool.Close()
		other, err := pool.Begin(t.Context()) // the other program is in the middle of a migration
		if err != nil {
			t.Fatal(err)
		}
		defer other.Rollback(t.Context())
		if _, err := other.Exec(t.Context(), "SET LOCAL lock_timeout = 0; SELECT pg_advisory_xact_lock(7310003)"); err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { done <- pgstore.Migrate(t.Context(), pool) }()
		select {
		case err := <-done:
			t.Fatalf("another program was still migrating, and Migrate returned %v; want it to wait", err)
		case <-time.After(500 * time.Millisecond): // five times the limit
		}
		if err := other.Rollback(t.Context()); err != nil {
			t.Fatal(err)
		}
		if err := <-done; err != nil {
			t.Errorf("the other program was done, and Migrate returned the error %v; want none", err)
		}
	})
}
