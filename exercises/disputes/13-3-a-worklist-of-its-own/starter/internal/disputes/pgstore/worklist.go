package pgstore

import (
	"context"
	"fmt"
	"time"

	"meridian/internal/disputes"
	"meridian/internal/money"
)

// ListWorklist reads one page of the disputes worklist directly from PostgreSQL
// without loading evidence blobs or reconstructing full Dispute aggregates.
//
// This draft misses three rules: it trusts q.MerchantID from any caller, ignores
// cursor pagination, and leaves early credit totals at zero.
func (s *Store) ListWorklist(ctx context.Context, q disputes.GetWorklistQuery) (disputes.WorklistPage, error) {
	norm, err := disputes.NormalizeWorklist(q)
	if err != nil {
		return disputes.WorklistPage{}, err
	}
	if norm.Empty {
		return disputes.WorklistPage{}, nil
	}

	sql := `SELECT id, merchant_id, payment_id, amount_cents, currency, reason, status,
		opened_at, evidence_due_at, second_opened_at, version
		FROM disputes`
	var args []any
	if q.MerchantID != "" {
		args = append(args, string(q.MerchantID))
		sql += fmt.Sprintf(" WHERE merchant_id = $%d", len(args))
	}
	args = append(args, norm.Limit)
	sql += fmt.Sprintf(" ORDER BY id ASC LIMIT $%d", len(args))

	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return disputes.WorklistPage{}, trouble("list worklist", err)
	}
	defer rows.Close()

	var items []disputes.WorklistItem
	for rows.Next() {
		var (
			id, merchantID, paymentID, currency, reason, statusName string
			amountCents, version                                    int64
			openedAt, dueAt                                         time.Time
			secondAt                                                *time.Time
		)
		if err := rows.Scan(&id, &merchantID, &paymentID, &amountCents, &currency, &reason, &statusName, &openedAt, &dueAt, &secondAt, &version); err != nil {
			return disputes.WorklistPage{}, trouble("scan worklist row", err)
		}
		status, ok := disputes.ParseStatus(statusName)
		if !ok {
			return disputes.WorklistPage{}, fmt.Errorf("worklist row %s has unknown status %q", id, statusName)
		}
		amt, err := money.Restore(amountCents, currency)
		if err != nil {
			return disputes.WorklistPage{}, err
		}
		round := 1
		if secondAt != nil {
			round = 2
		}
		items = append(items, disputes.WorklistItem{
			ID:            disputes.ID(id),
			MerchantID:    disputes.MerchantID(merchantID),
			PaymentID:     disputes.PaymentID(paymentID),
			Amount:        amt,
			Reason:        reason,
			Status:        status,
			OpenedAt:      openedAt.UTC(),
			EvidenceDueAt: dueAt.UTC(),
			Round:         round,
			Version:       version,
		})
	}
	return disputes.WorklistPage{Items: items}, rows.Err()
}
