package search_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"meridian/internal/pgtest"
	"meridian/internal/search"
)

func TestStep28_4_ArchiveRestoreAndLiveView(t *testing.T) {
	t.Parallel()
	pool := pgtest.Pool(t)
	ctx := context.Background()
	if err := search.Migrate(ctx, pool); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	s := search.New(pool)
	opened := time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC)
	archivedAt := time.Date(2027, time.June, 1, 10, 0, 0, 0, time.UTC)

	for _, d := range []search.Document{
		{
			ID: "D-17", MerchantID: "M-4", PaymentID: "P-88", Status: "accepted",
			Reason: "goods_not_received", Summary: "Coffee machine delivery",
			AmountMinor: 4250, Currency: "USD", OpenedAt: opened,
		},
		{
			ID: "D-99", MerchantID: "M-9", PaymentID: "P-99", Status: "accepted",
			Reason: "goods_not_received", Summary: "Harbour coffee grinder",
			AmountMinor: 9100, Currency: "USD", OpenedAt: opened.Add(time.Hour),
		},
	} {
		if err := s.Upsert(ctx, d); err != nil {
			t.Fatalf("Upsert %s: %v", d.ID, err)
		}
	}

	acme := search.Caller{MerchantID: "M-4"}
	harbour := search.Caller{MerchantID: "M-9"}

	// 1. Archive D-17 -> vanishes from every live query, stays available when IncludeArchived is true.
	if err := s.Archive(ctx, acme, "D-17", archivedAt); err != nil {
		t.Fatalf("Archive D-17: %v", err)
	}
	if _, err := s.Get(ctx, acme, "D-17", false); !errors.Is(err, search.ErrNotFound) {
		t.Fatalf("Get(live) after Archive err=%v; want ErrNotFound", err)
	}
	got, err := s.Get(ctx, acme, "D-17", true)
	if err != nil || !got.ArchivedAt.Equal(archivedAt) {
		t.Fatalf("Get(includeArchived) = %+v, err=%v; want ArchivedAt=%v", got, err, archivedAt)
	}
	if hits, err := s.SearchWords(ctx, acme, "coffee machine", 10); err != nil || len(hits) != 0 {
		t.Fatalf("SearchWords after Archive returned %d hits (err=%v); want 0", len(hits), err)
	}
	if counts, err := s.Counts(ctx, acme); err != nil || len(counts) != 0 {
		t.Fatalf("Counts after Archive = %v (err=%v); want empty", counts, err)
	}
	if sugg, err := s.Suggest(ctx, acme, "Coffee", 10); err != nil || len(sugg) != 0 {
		t.Fatalf("Suggest after Archive = %q (err=%v); want empty", sugg, err)
	}
	if page, err := s.Find(ctx, acme, search.Query{}); err != nil || len(page.Items) != 0 {
		t.Fatalf("Find(live) after Archive returned %d items (err=%v); want 0", len(page.Items), err)
	}
	if page, err := s.Find(ctx, acme, search.Query{IncludeArchived: true}); err != nil || len(page.Items) != 1 || page.Items[0].ID != "D-17" {
		t.Fatalf("Find(IncludeArchived) = %+v (err=%v); want [D-17]", page.Items, err)
	}

	// 2. Archiving again preserves the first timestamp.
	if err := s.Archive(ctx, acme, "D-17", archivedAt.Add(24*time.Hour)); err != nil {
		t.Fatalf("second Archive: %v", err)
	}
	got, err = s.Get(ctx, acme, "D-17", true)
	if err != nil || !got.ArchivedAt.Equal(archivedAt) {
		t.Fatalf("second Archive overwrote timestamp: got %v, want %v", got.ArchivedAt, archivedAt)
	}

	// 3. M-4 cannot archive, restore, or inspect Harbour's D-99.
	if err := s.Archive(ctx, acme, "D-99", archivedAt); !errors.Is(err, search.ErrNotFound) {
		t.Fatalf("M-4 Archive(D-99) err=%v; want ErrNotFound", err)
	}
	if err := s.Restore(ctx, acme, "D-99"); !errors.Is(err, search.ErrNotFound) {
		t.Fatalf("M-4 Restore(D-99) err=%v; want ErrNotFound", err)
	}
	if _, err := s.Get(ctx, acme, "D-99", true); !errors.Is(err, search.ErrNotFound) {
		t.Fatalf("M-4 Get(D-99, includeArchived) err=%v; want ErrNotFound", err)
	}
	// Harbour's dispute is still live.
	if _, err := s.Get(ctx, harbour, "D-99", false); err != nil {
		t.Fatalf("Harbour D-99 should remain live: %v", err)
	}

	// 4. Restore brings D-17 back everywhere.
	if err := s.Restore(ctx, acme, "D-17"); err != nil {
		t.Fatalf("Restore D-17: %v", err)
	}
	got, err = s.Get(ctx, acme, "D-17", false)
	if err != nil || !got.ArchivedAt.IsZero() {
		t.Fatalf("Get(live) after Restore = %+v, err=%v; want zero ArchivedAt", got, err)
	}
	if hits, err := s.SearchWords(ctx, acme, "coffee machine", 10); err != nil || len(hits) != 1 {
		t.Fatalf("SearchWords after Restore = %d hits (err=%v); want 1", len(hits), err)
	}
}
