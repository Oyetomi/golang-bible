package search_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"meridian/internal/pgtest"
	"meridian/internal/search"
)

func TestStep28_2_CountsAndSuggestStayScoped(t *testing.T) {
	t.Parallel()
	pool := pgtest.Pool(t)
	ctx := context.Background()
	if err := search.Migrate(ctx, pool); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	s := search.New(pool)
	base := time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC)

	for _, d := range []search.Document{
		{ID: "D-1", MerchantID: "M-4", PaymentID: "P-1", Status: "needs_evidence", Reason: "goods_not_received", Summary: "Espresso cup order", AmountMinor: 1500, Currency: "USD", OpenedAt: base},
		{ID: "D-2", MerchantID: "M-4", PaymentID: "P-2", Status: "evidence_sent", Reason: "goods_not_received", Summary: "Espresso tamper set", AmountMinor: 2500, Currency: "USD", OpenedAt: base.Add(time.Hour)},
		{ID: "D-3", MerchantID: "M-4", PaymentID: "P-3", Status: "accepted", Reason: "goods_not_received", Summary: "Espresso archived old", AmountMinor: 3500, Currency: "USD", OpenedAt: base.Add(-time.Hour), ArchivedAt: base},
		{ID: "D-4", MerchantID: "M-9", PaymentID: "P-9", Status: "won", Reason: "goods_not_received", Summary: "Espresso commercial roaster", AmountMinor: 99000, Currency: "USD", OpenedAt: base.Add(2 * time.Hour)},
		{ID: "D-5", MerchantID: "M-9", PaymentID: "P-10", Status: "needs_evidence", Reason: "goods_not_received", Summary: "Espresso secret VIP client", AmountMinor: 50000, Currency: "USD", OpenedAt: base.Add(3 * time.Hour)},
	} {
		if err := s.Upsert(ctx, d); err != nil {
			t.Fatalf("Upsert %s: %v", d.ID, err)
		}
	}

	acme := search.Caller{MerchantID: "M-4"}
	staff := search.Caller{Staff: true}

	t.Run("Counts isolates merchant and skips archived disputes", func(t *testing.T) {
		got, err := s.Counts(ctx, acme)
		if err != nil {
			t.Fatalf("Counts(M-4): %v", err)
		}
		if got["needs_evidence"] != 1 || got["evidence_sent"] != 1 || len(got) != 2 {
			t.Fatalf("Counts(M-4) = %v; want {needs_evidence:1, evidence_sent:1} (no M-9 statuses, no archived)", got)
		}
		if _, leaked := got["won"]; leaked {
			t.Errorf("Counts(M-4) leaked M-9's 'won' status key")
		}

		all, err := s.Counts(ctx, staff)
		if err != nil {
			t.Fatalf("Counts(staff): %v", err)
		}
		if all["needs_evidence"] != 2 || all["evidence_sent"] != 1 || all["won"] != 1 || len(all) != 3 {
			t.Fatalf("Counts(staff) = %v; want 4 live disputes across 3 statuses", all)
		}

		empty, err := s.Counts(ctx, search.Caller{})
		if err != nil || len(empty) != 0 {
			t.Fatalf("Counts(zero) = %v, err=%v; want empty map", empty, err)
		}
	})

	t.Run("Suggest never leaks foreign or archived summaries and escapes wildcards", func(t *testing.T) {
		got, err := s.Suggest(ctx, acme, "esp", 10)
		if err != nil {
			t.Fatalf("Suggest(M-4, esp): %v", err)
		}
		want := []string{"Espresso cup order", "Espresso tamper set"}
		if !slices.Equal(got, want) {
			t.Fatalf("Suggest(M-4, esp) = %q; want %q", got, want)
		}

		wild, err := s.Suggest(ctx, acme, "%", 10)
		if err != nil {
			t.Fatalf("Suggest(M-4, %%): %v", err)
		}
		if len(wild) != 0 {
			t.Fatalf("Suggest(M-4, '%%') returned %q; wildcards must be escaped", wild)
		}

		none, err := s.Suggest(ctx, search.Caller{}, "esp", 10)
		if err != nil || len(none) != 0 {
			t.Fatalf("Suggest(zero) = %q, err=%v; want empty", none, err)
		}
	})
}
