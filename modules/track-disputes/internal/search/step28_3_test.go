package search_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"meridian/internal/pgtest"
	"meridian/internal/search"
)

func TestStep28_3_AllowlistFiltersAndStablePaging(t *testing.T) {
	t.Parallel()
	pool := pgtest.Pool(t)
	ctx := context.Background()
	if err := search.Migrate(ctx, pool); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	s := search.New(pool)
	base := time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC)

	// Insert 12 disputes for M-4 (with some equal amounts to test tie-breaking) and 2 for M-9.
	for i := 1; i <= 12; i++ {
		status := "needs_evidence"
		if i%3 == 0 {
			status = "evidence_sent"
		}
		amt := int64(2000 + (i%4)*1000) // repeated amounts test id COLLATE "C" tie-breaking
		summary := fmt.Sprintf("Order %02d regular parcel", i)
		if i%2 == 0 {
			summary = fmt.Sprintf("Coffee machine order %02d", i)
		}
		if err := s.Upsert(ctx, search.Document{
			ID:          fmt.Sprintf("D-%02d", i),
			MerchantID:  "M-4",
			PaymentID:   fmt.Sprintf("P-%02d", i),
			Status:      status,
			Reason:      "goods_not_received",
			Summary:     summary,
			AmountMinor: amt,
			Currency:    "USD",
			OpenedAt:    base.Add(time.Duration(i) * time.Hour),
		}); err != nil {
			t.Fatalf("Upsert D-%02d: %v", i, err)
		}
	}
	if err := s.Upsert(ctx, search.Document{
		ID: "D-99", MerchantID: "M-9", PaymentID: "P-99", Status: "needs_evidence",
		Reason: "goods_not_received", Summary: "Coffee machine Harbour", AmountMinor: 5000, Currency: "USD",
		OpenedAt: base.Add(20 * time.Hour),
	}); err != nil {
		t.Fatalf("Upsert D-99: %v", err)
	}

	acme := search.Caller{MerchantID: "M-4"}

	t.Run("rejects unknown or hostile sort values", func(t *testing.T) {
		for _, bad := range []search.Sort{
			"opened_at; DROP TABLE search_disputes--",
			"merchant_id",
			"1",
		} {
			_, err := s.Find(ctx, acme, search.Query{Sort: bad})
			if !errors.Is(err, search.ErrBadSort) {
				t.Errorf("Find(Sort=%q) err=%v; want ErrBadSort", bad, err)
			}
		}
	})

	t.Run("rejects bad ranges and bad or mismatched cursors", func(t *testing.T) {
		if _, err := s.Find(ctx, acme, search.Query{From: base.Add(2 * time.Hour), To: base}); !errors.Is(err, search.ErrBadRange) {
			t.Errorf("From > To err=%v; want ErrBadRange", err)
		}
		if _, err := s.Find(ctx, acme, search.Query{MinAmount: 5000, MaxAmount: 1000}); !errors.Is(err, search.ErrBadRange) {
			t.Errorf("MinAmount > MaxAmount err=%v; want ErrBadRange", err)
		}
		if _, err := s.Find(ctx, acme, search.Query{Cursor: "not-a-cursor"}); !errors.Is(err, search.ErrBadCursor) {
			t.Errorf("garbage cursor err=%v; want ErrBadCursor", err)
		}
		p1, err := s.Find(ctx, acme, search.Query{Sort: search.SortNewest, Limit: 3})
		if err != nil || p1.NextCursor == "" {
			t.Fatalf("page 1: err=%v next=%q", err, p1.NextCursor)
		}
		if _, err := s.Find(ctx, acme, search.Query{Sort: search.SortAmountDesc, Cursor: p1.NextCursor}); !errors.Is(err, search.ErrBadCursor) {
			t.Errorf("cursor from opened_desc passed to amount_desc err=%v; want ErrBadCursor", err)
		}
	})

	t.Run("combined filters stay scoped to caller", func(t *testing.T) {
		page, err := s.Find(ctx, acme, search.Query{
			Text:      "coffee machine",
			Status:    "needs_evidence",
			From:      base.Add(3 * time.Hour),
			To:        base.Add(11 * time.Hour),
			MinAmount: 3000,
			MaxAmount: 5000,
			Sort:      search.SortAmountDesc,
			Limit:     10,
		})
		if err != nil {
			t.Fatalf("Find filtered: %v", err)
		}
		for _, d := range page.Items {
			if d.MerchantID != "M-4" {
				t.Fatalf("leaked foreign dispute %s", d.ID)
			}
			if d.Status != "needs_evidence" || d.AmountMinor < 3000 || d.AmountMinor > 5000 {
				t.Fatalf("dispute %s broke filter: %+v", d.ID, d)
			}
		}
		if len(page.Items) == 0 {
			t.Fatalf("expected matching filtered disputes, got 0")
		}
	})

	t.Run("keyset paging neither duplicates nor skips rows when new disputes arrive at the top", func(t *testing.T) {
		var seen []string
		p1, err := s.Find(ctx, acme, search.Query{Sort: search.SortNewest, Limit: 3})
		if err != nil {
			t.Fatalf("page 1: %v", err)
		}
		for _, d := range p1.Items {
			seen = append(seen, d.ID)
		}
		// Two brand-new disputes arrive at the top while the merchant is reading page 1.
		for k := 1; k <= 2; k++ {
			if err := s.Upsert(ctx, search.Document{
				ID:          fmt.Sprintf("D-NEW-%d", k),
				MerchantID:  "M-4",
				PaymentID:   fmt.Sprintf("P-NEW-%d", k),
				Status:      "needs_evidence",
				Reason:      "goods_not_received",
				Summary:     "New arrival",
				AmountMinor: 4250,
				Currency:    "USD",
				OpenedAt:    base.Add(time.Duration(30+k) * time.Hour),
			}); err != nil {
				t.Fatalf("insert new arrival: %v", err)
			}
		}
		cur := p1.NextCursor
		for cur != "" {
			p, err := s.Find(ctx, acme, search.Query{Sort: search.SortNewest, Limit: 3, Cursor: cur})
			if err != nil {
				t.Fatalf("next page: %v", err)
			}
			for _, d := range p.Items {
				seen = append(seen, d.ID)
			}
			cur = p.NextCursor
		}
		want := []string{"D-12", "D-11", "D-10", "D-09", "D-08", "D-07", "D-06", "D-05", "D-04", "D-03", "D-02", "D-01"}
		if !slices.Equal(seen, want) {
			t.Fatalf("paged IDs with live inserts = %v; want %v (OFFSET repeats rows instead of continuing cleanly)", seen, want)
		}
	})

	t.Run("amount_desc keyset paging handles equal amounts cleanly", func(t *testing.T) {
		var seen []string
		cur := ""
		for {
			p, err := s.Find(ctx, acme, search.Query{Sort: search.SortAmountDesc, Limit: 4, Cursor: cur})
			if err != nil {
				t.Fatalf("amount page: %v", err)
			}
			for _, d := range p.Items {
				seen = append(seen, d.ID)
			}
			if p.NextCursor == "" {
				break
			}
			cur = p.NextCursor
		}
		if len(seen) != 14 { // 12 original + 2 inserted above
			t.Fatalf("amount_desc walked %d items; want 14 without duplicates or drops: %v", len(seen), seen)
		}
		sorted := slices.Clone(seen)
		slices.Sort(sorted)
		if len(slices.Compact(sorted)) != 14 {
			t.Fatalf("amount_desc returned duplicate IDs: %v", seen)
		}
	})
}
