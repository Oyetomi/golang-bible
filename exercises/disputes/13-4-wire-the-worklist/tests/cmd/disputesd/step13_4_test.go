package main

import (
	"slices"
	"sync"
	"testing"
	"time"

	"meridian/api"
)

func TestWorklistEndToEnd(t *testing.T) {
	t.Parallel()
	var (
		mu   sync.Mutex
		seen []string
	)
	s := startService(t, func(with *setup) {
		with.observe = func(name string, _ time.Duration, _ error) {
			mu.Lock()
			seen = append(seen, name)
			mu.Unlock()
		}
	})

	d1 := s.open(t) // M-4 at 09:00
	s.credit(t, d1.ID, "F-301", 2000)

	s.clock.set(s.clock.now().Add(time.Hour))
	gotM9, err := s.staff.OpenDisputeWithResponse(t.Context(), api.NewDispute{
		MerchantID: "M-9", PaymentID: "P-99", AmountCents: 9000, Currency: "USD", Reason: "goods_not_received",
	})
	if err != nil || gotM9.JSON201 == nil {
		t.Fatalf("open M-9: %v, %s", err, said(gotM9))
	}
	d2 := gotM9.JSON201

	// Open a third dispute for M-4 and close it so it drops off the default open worklist.
	s.clock.set(s.clock.now().Add(time.Hour))
	d3 := s.open(t)
	if acc, err := s.acme.AcceptDisputeWithResponse(t.Context(), d3.ID); err != nil || acc.JSON200 == nil {
		t.Fatalf("accept %s: %v, %s", d3.ID, err, said(acc))
	}

	// Staff sees both open disputes in urgency order, with early credit summary on d1.
	limit := 1
	p1, err := s.staff.ListDisputesWithResponse(t.Context(), &api.ListDisputesParams{Limit: &limit})
	if err != nil || p1.JSON200 == nil {
		t.Fatalf("staff page 1: %v, %s", err, said(p1))
	}
	if len(p1.JSON200.Items) != 1 || p1.JSON200.Items[0].ID != d1.ID || p1.JSON200.Items[0].EarlyCreditCount != 1 || p1.JSON200.Items[0].EarlyCreditCents != 2000 {
		t.Fatalf("staff page 1 = %+v; want %s with 1 credit of 2000", p1.JSON200, d1.ID)
	}
	if p1.JSON200.NextCursor == nil || *p1.JSON200.NextCursor == "" {
		t.Fatal("staff page 1 missing next_cursor")
	}

	p2, err := s.staff.ListDisputesWithResponse(t.Context(), &api.ListDisputesParams{Limit: &limit, Cursor: p1.JSON200.NextCursor})
	if err != nil || p2.JSON200 == nil {
		t.Fatalf("staff page 2: %v, %s", err, said(p2))
	}
	if len(p2.JSON200.Items) != 1 || p2.JSON200.Items[0].ID != d2.ID || p2.JSON200.NextCursor != nil {
		t.Fatalf("staff page 2 = %+v; want only %s and nil next_cursor", p2.JSON200, d2.ID)
	}

	// Acme tries passing merchant_id=M-9 and still sees only its own open dispute d1.
	m9 := "M-9"
	acmeRes, err := s.acme.ListDisputesWithResponse(t.Context(), &api.ListDisputesParams{MerchantID: &m9})
	if err != nil || acmeRes.JSON200 == nil {
		t.Fatalf("acme worklist: %v, %s", err, said(acmeRes))
	}
	if len(acmeRes.JSON200.Items) != 1 || acmeRes.JSON200.Items[0].ID != d1.ID {
		t.Errorf("acme worklist = %+v; want only %s", acmeRes.JSON200.Items, d1.ID)
	}

	// Verify CQRS Metrics decorator ran for both commands and queries.
	mu.Lock()
	ops := slices.Clone(seen)
	mu.Unlock()
	for _, want := range []string{"disputes.open", "disputes.give_early_credit", "disputes.accept", "disputes.worklist"} {
		if !slices.Contains(ops, want) {
			t.Errorf("CQRS observer did not record %q (recorded: %v)", want, ops)
		}
	}
}
