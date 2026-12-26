package pgstore_test

import (
	"context"
	"fmt"
	"reflect"
	"sync"
	"testing"
	"time"

	"meridian/internal/disputes"
	"meridian/internal/disputes/pgstore"
	"meridian/internal/disputes/storetest"
)

// What both stores promise about early credits is in package storetest. Here is what
// only a store with two tables can get wrong.
func TestTwoTablesAsOne(t *testing.T) {
	credit := func(id string, cents int64) func(*disputes.Dispute) error {
		return func(d *disputes.Dispute) error {
			c, err := disputes.NewEarlyCredit(disputes.CreditDetails{ID: disputes.CreditID(id), AmountMinor: cents, Currency: "USD"}, opened)
			if err != nil {
				return err
			}
			return d.GiveEarlyCredit(c)
		}
	}
	// wantAsBefore checks that nothing of a change that failed is there.
	wantAsBefore := func(t *testing.T, store *pgstore.Store, before disputes.Dispute) {
		t.Helper()
		after, err := store.Get(t.Context(), staff, before.ID())
		if err != nil {
			t.Fatalf("after that, Get returned the error %v; want none", err)
		}
		if !reflect.DeepEqual(after, before) {
			t.Errorf("before that, %s had version %d and early credits: %d. Now it has version %d and early credits: %d; want no change",
				before.ID(), before.Version(), len(before.EarlyCredits()), after.Version(), len(after.EarlyCredits()))
		}
	}
	// start returns a dispute that has one credit.
	start := func(t *testing.T, store *pgstore.Store) disputes.Dispute {
		t.Helper()
		if _, err := store.Add(t.Context(), storetest.NewDispute(t)); err != nil {
			t.Fatal(err)
		}
		d, err := store.Update(t.Context(), staff, "D-1", credit("F-301", 1000))
		if err != nil {
			t.Fatalf("Update with a first credit returned the error %v; want none", err)
		}
		return d
	}

	t.Run("when Postgres can't keep the credit, the dispute hasn't changed either", func(t *testing.T) {
		pool := today(t)
		store := pgstore.New(pool)
		before := start(t, store)
		// From now on the table with the credits takes nothing new.
		if _, err := pool.Exec(t.Context(), `ALTER TABLE early_credits ADD CONSTRAINT full_up CHECK (false) NOT VALID`); err != nil {
			t.Fatal(err)
		}
		_, err := store.Update(t.Context(), staff, "D-1", credit("F-302", 1000))
		if err == nil || disputes.KindOf(err) != disputes.KindBroken {
			t.Errorf("Postgres refused the row of the credit, and Update returned the error %v; want one that is our own trouble", err)
		}
		wantAsBefore(t, store, before)
	})
	t.Run("a change that does more to the old credits than this store can keep is an error", func(t *testing.T) {
		store := pgstore.New(today(t))
		before := start(t, store)
		for what, spoil := range map[string]func(*disputes.Stored){
			"took a credit away": func(s *disputes.Stored) { s.EarlyCredits = nil },
			"changed an old one": func(s *disputes.Stored) { s.EarlyCredits[0].AmountMinor = 1 },
			"put a new one in front": func(s *disputes.Stored) {
				first := disputes.StoredCredit{ID: "F-300", AmountMinor: 100, Currency: "USD", GivenAt: opened}
				s.EarlyCredits = append([]disputes.StoredCredit{first}, s.EarlyCredits...)
			},
		} {
			_, err := store.Update(t.Context(), staff, "D-1", func(d *disputes.Dispute) (err error) {
				// No rule does such a thing today. Restore is the only way to it.
				s := d.Stored()
				spoil(&s)
				*d, err = disputes.Restore(s)
				return err
			})
			if err == nil {
				t.Errorf("a change %s, and Update returned no error; want one, because this store can only add credits at the end", what)
			}
			wantAsBefore(t, store, before)
		}
	})
	t.Run("whoever reads while credits are being given never gets half of a change", func(t *testing.T) {
		a, b := twoPrograms(t)
		if _, err := a.Add(t.Context(), storetest.NewDispute(t)); err != nil {
			t.Fatal(err)
		}
		// The limit only ends a test that hangs. A busy computer may need many seconds.
		ctx, stop := context.WithTimeout(t.Context(), 2*time.Minute)
		defer stop()
		var readers sync.WaitGroup
		for range 3 {
			readers.Go(func() {
				for ctx.Err() == nil {
					d, err := b.Get(ctx, staff, "D-1")
					// Each credit raises the version by one, and nothing else happens here.
					if err == nil && int(d.Version()) != 1+len(d.EarlyCredits()) {
						t.Errorf("Get returned version %d together with %d early credits; the version of that moment has %d", d.Version(), len(d.EarlyCredits()), d.Version()-1)
						return
					}
				}
			})
		}
		for i := range 100 {
			if _, err := a.Update(ctx, staff, "D-1", credit(fmt.Sprintf("F-%d", i), 1)); err != nil {
				t.Errorf("credit %d of one cent returned the error %v; want none", i, err)
				break
			}
		}
		stop()
		readers.Wait()
	})
}
