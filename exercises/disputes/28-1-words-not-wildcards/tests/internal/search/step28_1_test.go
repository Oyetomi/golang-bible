package search_test

import (
	"context"
	"testing"
	"time"

	"meridian/internal/pgtest"
	"meridian/internal/search"
)

func seedSearch(t *testing.T) (*search.Store, time.Time) {
	t.Helper()
	pool := pgtest.Pool(t)
	ctx := context.Background()
	if err := search.Migrate(ctx, pool); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	s := search.New(pool)
	base := time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC)

	docs := []search.Document{
		{
			ID: "D-17", MerchantID: "M-4", PaymentID: "P-88", Status: "needs_evidence",
			Reason: "goods_not_received", Summary: "Coffee machine delivery dispute",
			Evidence: "Courier signed at 14 High Street", AmountMinor: 4250, Currency: "USD",
			OpenedAt: base,
		},
		{
			ID: "D-18", MerchantID: "M-4", PaymentID: "P-89", Status: "evidence_sent",
			Reason: "item_not_as_described", Summary: "Ceramic mug box damaged",
			Evidence: "Customer asked about the coffee machine warranty inside the note", AmountMinor: 1800, Currency: "USD",
			OpenedAt: base.Add(24 * time.Hour),
		},
		{
			ID: "D-19", MerchantID: "M-4", PaymentID: "P-90", Status: "needs_evidence",
			Reason: "goods_not_received", Summary: "Kaffeemaschine Versand aus Berlin",
			Evidence: "DHL Paket tracking 9912", AmountMinor: 12900, Currency: "EUR",
			OpenedAt: base.Add(48 * time.Hour),
		},
		{
			ID: "D-20", MerchantID: "M-9", PaymentID: "P-501", Status: "needs_evidence",
			Reason: "goods_not_received", Summary: "Commercial coffee machine order",
			Evidence: "Harbour warehouse pallet 4", AmountMinor: 89000, Currency: "USD",
			OpenedAt: base.Add(72 * time.Hour),
		},
		{
			ID: "D-21", MerchantID: "M-4", PaymentID: "P-91", Status: "accepted",
			Reason: "goods_not_received", Summary: "Archived coffee machine dispute",
			Evidence: "Closed last year", AmountMinor: 5000, Currency: "USD",
			OpenedAt: base.Add(-48 * time.Hour), ArchivedAt: base.Add(-24 * time.Hour),
		},
	}
	for _, d := range docs {
		if err := s.Upsert(ctx, d); err != nil {
			t.Fatalf("Upsert %s: %v", d.ID, err)
		}
	}
	return s, base
}

func TestStep28_1_WordsRankingTyposAndIsolation(t *testing.T) {
	t.Parallel()
	s, _ := seedSearch(t)
	ctx := context.Background()
	acme := search.Caller{MerchantID: "M-4"}
	staff := search.Caller{Staff: true}

	t.Run("stemming and summary weight outrank evidence mention", func(t *testing.T) {
		hits, err := s.SearchWords(ctx, acme, "coffee machines", 10)
		if err != nil {
			t.Fatalf("SearchWords: %v", err)
		}
		if len(hits) != 2 {
			t.Fatalf("got %d hits for M-4 'coffee machines', want 2 (D-17 summary + D-18 evidence; not M-9 or archived D-21): %+v", len(hits), hits)
		}
		if hits[0].Doc.ID != "D-17" || hits[1].Doc.ID != "D-18" {
			t.Fatalf("ranking order = [%s (%.3f), %s (%.3f)]; want D-17 (summary match) before D-18 (evidence-only match)",
				hits[0].Doc.ID, hits[0].Rank, hits[1].Doc.ID, hits[1].Rank)
		}
		if hits[0].Fuzzy {
			t.Errorf("exact stemmed match should have Fuzzy=false")
		}
	})

	t.Run("non-English words and payment IDs match via simple tokens", func(t *testing.T) {
		hits, err := s.SearchWords(ctx, acme, "Kaffeemaschine", 10)
		if err != nil {
			t.Fatalf("SearchWords German: %v", err)
		}
		if len(hits) != 1 || hits[0].Doc.ID != "D-19" {
			t.Fatalf("got %+v for Kaffeemaschine; want [D-19]", hits)
		}
		idHits, err := s.SearchWords(ctx, acme, "P-88", 10)
		if err != nil {
			t.Fatalf("SearchWords P-88: %v", err)
		}
		if len(idHits) != 1 || idHits[0].Doc.ID != "D-17" {
			t.Fatalf("got %+v for P-88; want [D-17]", idHits)
		}
	})

	t.Run("typo falls back to trigram similarity and keeps merchant scope", func(t *testing.T) {
		hits, err := s.SearchWords(ctx, acme, "cofee mashine", 10)
		if err != nil {
			t.Fatalf("SearchWords typo: %v", err)
		}
		if len(hits) == 0 || hits[0].Doc.ID != "D-17" || !hits[0].Fuzzy {
			t.Fatalf("typo search 'cofee mashine' = %+v; want D-17 first with Fuzzy=true", hits)
		}
		for _, h := range hits {
			if h.Doc.MerchantID != "M-4" {
				t.Fatalf("typo fallback leaked foreign dispute %s owned by %s to M-4", h.Doc.ID, h.Doc.MerchantID)
			}
			if !h.Doc.ArchivedAt.IsZero() {
				t.Fatalf("typo fallback returned archived dispute %s", h.Doc.ID)
			}
		}
	})

	t.Run("empty caller sees nothing and staff sees all live merchants", func(t *testing.T) {
		none, err := s.SearchWords(ctx, search.Caller{}, "coffee machine", 10)
		if err != nil || len(none) != 0 {
			t.Fatalf("zero Caller got %d hits, err=%v; must see nothing", len(none), err)
		}
		all, err := s.SearchWords(ctx, staff, "coffee machine", 10)
		if err != nil || len(all) != 3 {
			t.Fatalf("staff got %d hits, err=%v; want 3 live disputes (D-17, D-18, D-20)", len(all), err)
		}
	})

	t.Run("unmatched quotes and operators never cause a SQL syntax error", func(t *testing.T) {
		if _, err := s.SearchWords(ctx, acme, `"coffee & (machine | !!`, 10); err != nil {
			t.Fatalf("hostile query punctuation caused error: %v", err)
		}
	})
}
