package storetest

import (
	"slices"
	"testing"
	"time"

	"meridian/internal/disputes"
)

// RunWorklist checks every promise of disputes.WorklistReader against one store.
// Both memstore and pgstore run the exact same suite.
func RunWorklist(t *testing.T, newStore func(t *testing.T) (disputes.Store, disputes.WorklistReader)) {
	staff := disputes.Caller{Staff: true}
	acme := disputes.Caller{MerchantID: "M-4"}
	harbour := disputes.Caller{MerchantID: "M-9"}

	openAt := func(t *testing.T, store disputes.Store, merchant disputes.MerchantID, payment disputes.PaymentID, cents int64, reason string, at time.Time) disputes.Dispute {
		t.Helper()
		d, err := disputes.Open(disputes.Details{
			MerchantID: merchant, PaymentID: payment, AmountMinor: cents, Currency: "USD", Reason: reason, CaseAt: at,
		}, at)
		if err != nil {
			t.Fatal(err)
		}
		kept, err := store.Add(t.Context(), d)
		if err != nil {
			t.Fatal(err)
		}
		return kept
	}

	t.Run("default worklist returns only open disputes sorted by urgency, with early credit totals", func(t *testing.T) {
		store, reader := newStore(t)
		base := time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC)

		d1 := openAt(t, store, "M-4", "P-1", 4250, "goods_not_received", base.Add(2*time.Hour))
		d2 := openAt(t, store, "M-9", "P-2", 9000, "goods_not_received", base) // earliest due
		d3 := openAt(t, store, "M-4", "P-3", 1500, "goods_not_received", base.Add(time.Hour))
		dClosed := openAt(t, store, "M-4", "P-4", 3000, "goods_not_received", base.Add(-time.Hour))

		// Give two early credits on d1 and close dClosed.
		if _, err := store.Update(t.Context(), staff, d1.ID(), func(d *disputes.Dispute) error {
			c1, err := disputes.NewEarlyCredit(disputes.CreditDetails{ID: "F-1", AmountMinor: 1000, Currency: "USD"}, base.Add(3*time.Hour))
			if err != nil {
				return err
			}
			c2, err := disputes.NewEarlyCredit(disputes.CreditDetails{ID: "F-2", AmountMinor: 500, Currency: "USD"}, base.Add(4*time.Hour))
			if err != nil {
				return err
			}
			if err := d.GiveEarlyCredit(c1); err != nil {
				return err
			}
			return d.GiveEarlyCredit(c2)
		}); err != nil {
			t.Fatal(err)
		}
		if _, err := store.Update(t.Context(), staff, dClosed.ID(), func(d *disputes.Dispute) error {
			return d.Accept(base.Add(time.Hour))
		}); err != nil {
			t.Fatal(err)
		}

		page, err := reader.ListWorklist(t.Context(), disputes.GetWorklistQuery{Caller: staff})
		if err != nil {
			t.Fatalf("ListWorklist: %v", err)
		}
		gotIDs := idsOf(page.Items)
		wantIDs := []disputes.ID{d2.ID(), d3.ID(), d1.ID()}
		if !slices.Equal(gotIDs, wantIDs) {
			t.Fatalf("open worklist IDs = %v; want %v (closed %s excluded, sorted by evidence_due_at ASC)", gotIDs, wantIDs, dClosed.ID())
		}
		last := page.Items[2]
		if last.EarlyCreditCount != 2 || last.EarlyCreditMinor != 1500 {
			t.Errorf("early credits on %s = (%d, %d); want (2, 1500)", last.ID, last.EarlyCreditCount, last.EarlyCreditMinor)
		}

		// status=all includes the closed dispute too.
		all, err := reader.ListWorklist(t.Context(), disputes.GetWorklistQuery{Caller: staff, Status: "all"})
		if err != nil || len(all.Items) != 4 {
			t.Errorf("status=all returned %d items (err=%v); want 4", len(all.Items), err)
		}
	})

	t.Run("a merchant sees only its own disputes even if it passes another merchant_id filter", func(t *testing.T) {
		store, reader := newStore(t)
		base := time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC)
		dAcme := openAt(t, store, "M-4", "P-1", 4250, "goods_not_received", base)
		dHarbour := openAt(t, store, "M-9", "P-2", 9000, "goods_not_received", base.Add(time.Hour))

		// M-9 tries to filter by M-4; must still see only M-9's disputes.
		page, err := reader.ListWorklist(t.Context(), disputes.GetWorklistQuery{Caller: harbour, MerchantID: "M-4"})
		if err != nil {
			t.Fatal(err)
		}
		if got := idsOf(page.Items); !slices.Equal(got, []disputes.ID{dHarbour.ID()}) {
			t.Errorf("M-9 asking for merchant_id=M-4 saw %v; want only [%s] (never %s)", got, dHarbour.ID(), dAcme.ID())
		}

		// Staff filtering by M-4 sees only M-4.
		staffPage, err := reader.ListWorklist(t.Context(), disputes.GetWorklistQuery{Caller: staff, MerchantID: "M-4"})
		if err != nil {
			t.Fatal(err)
		}
		if got := idsOf(staffPage.Items); !slices.Equal(got, []disputes.ID{dAcme.ID()}) {
			t.Errorf("staff filtering by M-4 saw %v; want [%s]", got, dAcme.ID())
		}

		// Empty caller sees nothing.
		empty, err := reader.ListWorklist(t.Context(), disputes.GetWorklistQuery{})
		if err != nil || len(empty.Items) != 0 {
			t.Errorf("empty caller saw %d items (err=%v); want 0", len(empty.Items), err)
		}
		_ = acme
	})

	t.Run("keyset pagination by opened DESC does not duplicate rows when a newer dispute arrives mid-walk", func(t *testing.T) {
		store, reader := newStore(t)
		base := time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC)
		d1 := openAt(t, store, "M-4", "P-1", 1000, "goods_not_received", base)
		d2 := openAt(t, store, "M-4", "P-2", 2000, "goods_not_received", base.Add(time.Hour))
		d3 := openAt(t, store, "M-4", "P-3", 3000, "goods_not_received", base.Add(2*time.Hour))
		d4 := openAt(t, store, "M-4", "P-4", 4000, "goods_not_received", base.Add(3*time.Hour))

		p1, err := reader.ListWorklist(t.Context(), disputes.GetWorklistQuery{
			Caller: acme, Sort: disputes.SortByOpened, Limit: 2,
		})
		if err != nil {
			t.Fatal(err)
		}
		if got := idsOf(p1.Items); !slices.Equal(got, []disputes.ID{d4.ID(), d3.ID()}) || p1.NextCursor == "" {
			t.Fatalf("page 1 = (%v, cursor=%q); want ([%s %s], non-empty cursor)", got, p1.NextCursor, d4.ID(), d3.ID())
		}

		// A brand-new dispute arrives at the top of the list between page 1 and page 2.
		// OFFSET 2 would repeat d3 here; keyset cursor must continue cleanly at d2, d1.
		openAt(t, store, "M-4", "P-5", 5000, "goods_not_received", base.Add(4*time.Hour))

		p2, err := reader.ListWorklist(t.Context(), disputes.GetWorklistQuery{
			Caller: acme, Sort: disputes.SortByOpened, Limit: 2, Cursor: p1.NextCursor,
		})
		if err != nil {
			t.Fatal(err)
		}
		if got := idsOf(p2.Items); !slices.Equal(got, []disputes.ID{d2.ID(), d1.ID()}) || p2.NextCursor != "" {
			t.Errorf("page 2 after concurrent insert = (%v, cursor=%q); want ([%s %s], empty cursor)", got, p2.NextCursor, d2.ID(), d1.ID())
		}
	})

	t.Run("invalid status, sort, limit or cursor is refused with KindInvalid", func(t *testing.T) {
		_, reader := newStore(t)
		for name, q := range map[string]disputes.GetWorklistQuery{
			"bad status": {Caller: staff, Status: "flying"},
			"bad sort":   {Caller: staff, Sort: "random"},
			"limit >200": {Caller: staff, Limit: 201},
			"limit <0":   {Caller: staff, Limit: -5},
			"bad cursor": {Caller: staff, Cursor: "not-a-cursor"},
			"cursor from wrong sort": {
				Caller: staff,
				Sort:   disputes.SortByOpened,
				Cursor: disputes.EncodeCursor(disputes.SortByDue, time.Date(2027, time.March, 8, 9, 0, 0, 0, time.UTC), "D-1"),
			},
		} {
			if _, err := reader.ListWorklist(t.Context(), q); disputes.KindOf(err) != disputes.KindInvalid {
				t.Errorf("%s: got err=%v (kind %q); want KindInvalid", name, err, disputes.KindOf(err))
			}
		}
	})
}

func idsOf(items []disputes.WorklistItem) []disputes.ID {
	out := make([]disputes.ID, len(items))
	for i, it := range items {
		out[i] = it.ID
	}
	return out
}
