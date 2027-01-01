package memstore

import (
	"cmp"
	"context"
	"slices"
	"time"

	"meridian/internal/disputes"
	"meridian/internal/money"
)

// ListWorklist implements disputes.WorklistReader in memory, matching pgstore's
// filtering, sorting and keyset pagination rules.
func (s *Store) ListWorklist(_ context.Context, q disputes.GetWorklistQuery) (disputes.WorklistPage, error) {
	norm, err := disputes.NormalizeWorklist(q)
	if err != nil {
		return disputes.WorklistPage{}, err
	}
	if norm.Empty {
		return disputes.WorklistPage{}, nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	var items []disputes.WorklistItem
	for _, r := range s.rows {
		if !norm.AllowAllMerchants && r.MerchantID != norm.MerchantID {
			continue
		}
		if !matchesStatus(r, norm.Status) {
			continue
		}
		if norm.Cursor != nil && !afterCursor(r, norm.Sort, *norm.Cursor) {
			continue
		}
		status, ok := disputes.ParseStatus(r.Status)
		if !ok {
			continue
		}
		amt, err := money.Restore(r.AmountMinor, r.Currency)
		if err != nil {
			return disputes.WorklistPage{}, err
		}
		var creditSum int64
		for _, c := range r.EarlyCredits {
			creditSum += c.AmountMinor
		}
		round := 1
		if !r.SecondAt.IsZero() {
			round = 2
		}
		items = append(items, disputes.WorklistItem{
			ID:               r.ID,
			MerchantID:       r.MerchantID,
			PaymentID:        r.PaymentID,
			Amount:           amt,
			Reason:           r.Reason,
			Status:           status,
			OpenedAt:         r.OpenedAt.UTC(),
			EvidenceDueAt:    r.EvidenceDueAt.UTC(),
			Round:            round,
			EarlyCreditCount: len(r.EarlyCredits),
			EarlyCreditMinor: creditSum,
			Version:          r.Version,
		})
	}

	slices.SortFunc(items, func(a, b disputes.WorklistItem) int {
		if norm.Sort == disputes.SortByOpened {
			if c := b.OpenedAt.Compare(a.OpenedAt); c != 0 {
				return c
			}
			return cmp.Compare(string(b.ID), string(a.ID))
		}
		if c := a.EvidenceDueAt.Compare(b.EvidenceDueAt); c != 0 {
			return c
		}
		return cmp.Compare(string(a.ID), string(b.ID))
	})

	var next string
	if len(items) > norm.Limit {
		items = items[:norm.Limit]
		last := items[len(items)-1]
		at := last.EvidenceDueAt
		if norm.Sort == disputes.SortByOpened {
			at = last.OpenedAt
		}
		next = disputes.EncodeCursor(norm.Sort, at, last.ID)
	}
	return disputes.WorklistPage{Items: items, NextCursor: next}, nil
}

func matchesStatus(r disputes.Stored, want string) bool {
	switch want {
	case "all":
		return true
	case "open":
		return r.ClosedAt.IsZero()
	default:
		return r.Status == want
	}
}

func afterCursor(r disputes.Stored, sortBy string, cur disputes.WorklistCursor) bool {
	var at time.Time
	if sortBy == disputes.SortByOpened {
		at = r.OpenedAt.UTC()
		if at.Before(cur.At) {
			return true
		}
		return at.Equal(cur.At) && string(r.ID) < string(cur.ID)
	}
	at = r.EvidenceDueAt.UTC()
	if at.After(cur.At) {
		return true
	}
	return at.Equal(cur.At) && string(r.ID) > string(cur.ID)
}
