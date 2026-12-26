package pgstore_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/disputes"
	"meridian/internal/disputes/pgstore"
	"meridian/internal/disputes/storetest"
	"meridian/internal/pgtest"
)

var staff = disputes.Caller{Staff: true}

func TestOneAtATime(t *testing.T) {
	t.Run("two copies of the program with one database: only one of two people is accepted", func(t *testing.T) {
		a, b := twoPrograms(t)
		storetest.OnlyOneSends(t, a, b)
	})
	t.Run("while one dispute is being changed, it can be read, and another one can be changed", func(t *testing.T) {
		a, b := twoPrograms(t)
		opened := time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC)
		for range 2 {
			if _, err := a.Add(t.Context(), disputes.Dispute{
				MerchantID: "M-4", PaymentID: "P-88", AmountCents: 4250, Currency: "USD", Reason: "goods_not_received",
				Status: disputes.NeedsEvidence, OpenedAt: opened, EvidenceDueAt: opened.Add(disputes.EvidenceWindow),
			}); err != nil {
				t.Fatal(err)
			}
		}
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		defer cancel()
		nothing := func(*disputes.Dispute) error { return nil }
		_, err := a.Update(ctx, staff, "D-1", func(*disputes.Dispute) error {
			ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
			defer cancel()
			if _, err := b.Get(ctx, staff, "D-1"); err != nil {
				t.Errorf("while D-1 is being changed, Get of D-1 returned the error %v; reading shouldn't wait", err)
			}
			if _, err := b.Update(ctx, staff, "D-2", nothing); err != nil {
				t.Errorf("while D-1 is being changed, Update of D-2 returned the error %v; only D-1 is taken", err)
			}
			return nil
		})
		if err != nil {
			t.Errorf("Update of D-1 returned the error %v; want none", err)
		}
	})
}

// twoPrograms returns two stores with one database. Each has connections of its
// own, as two copies of the program have.
func twoPrograms(t *testing.T) (a, b *pgstore.Store) {
	t.Helper()
	address := pgtest.URL(t)
	stores := make([]*pgstore.Store, 2)
	for i := range stores {
		pool, err := pgxpool.New(t.Context(), address)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(pool.Close)
		if err := pgstore.Migrate(t.Context(), pool); err != nil {
			t.Fatal(err)
		}
		stores[i] = pgstore.New(pool)
	}
	return stores[0], stores[1]
}
