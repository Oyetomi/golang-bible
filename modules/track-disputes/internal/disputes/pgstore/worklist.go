package pgstore

import (
	"context"
	"fmt"
	"strings"
	"time"

	"meridian/internal/disputes"
	"meridian/internal/money"
)

// ListWorklist reads one page of the disputes worklist directly from PostgreSQL
// without loading evidence blobs or reconstructing full Dispute aggregates.
//
// It keeps merchant visibility inside the SQL WHERE clause, matches the partial
// indexes on open rows (closed_at IS NULL), uses keyset pagination so concurrent
// inserts never skip or repeat rows, and aggregates early credits only for the
// selected page.
func (s *Store) ListWorklist(ctx context.Context, q disputes.GetWorklistQuery) (disputes.WorklistPage, error) {
	norm, err := disputes.NormalizeWorklist(q)
	if err != nil {
		return disputes.WorklistPage{}, err
	}
	if norm.Empty {
		return disputes.WorklistPage{}, nil
	}

	var (
		where []string
		args  []any
	)
	arg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}

	// Merchant scoping always lives in SQL. When AllowAllMerchants is false,
	// norm.MerchantID is either the merchant's own token or staff's explicit filter.
	if !norm.AllowAllMerchants {
		where = append(where, "d.merchant_id = "+arg(string(norm.MerchantID)))
	}

	switch norm.Status {
	case "open":
		where = append(where, "d.closed_at IS NULL")
	case "all":
		// no status filter
	case "needs_evidence", "evidence_sent":
		// Adding closed_at IS NULL lets Postgres use the partial open indexes.
		where = append(where, "d.closed_at IS NULL", "d.status = "+arg(norm.Status))
	default:
		where = append(where, "d.status = "+arg(norm.Status))
	}

	orderBy := `d.evidence_due_at ASC, d.id COLLATE "C" ASC`
	outerOrder := `p.evidence_due_at ASC, p.id COLLATE "C" ASC`
	if norm.Sort == disputes.SortByOpened {
		orderBy = `d.opened_at DESC, d.id COLLATE "C" DESC`
		outerOrder = `p.opened_at DESC, p.id COLLATE "C" DESC`
	}

	if norm.Cursor != nil {
		atArg := arg(norm.Cursor.At)
		idArg := arg(string(norm.Cursor.ID))
		if norm.Sort == disputes.SortByOpened {
			where = append(where, fmt.Sprintf(`(d.opened_at, d.id COLLATE "C") < (%s, %s COLLATE "C")`, atArg, idArg))
		} else {
			where = append(where, fmt.Sprintf(`(d.evidence_due_at, d.id COLLATE "C") > (%s, %s COLLATE "C")`, atArg, idArg))
		}
	}

	whereSQL := ""
	if len(where) > 0 {
		whereSQL = "WHERE " + strings.Join(where, " AND ")
	}
	limitArg := arg(norm.Limit + 1)

	// Select only the page first inside the CTE so the LATERAL sum over early_credits
	// runs for at most Limit+1 rows, never for the entire table.
	query := fmt.Sprintf(`
		WITH page AS (
			SELECT d.id, d.merchant_id, d.payment_id, d.amount_cents, d.currency,
			       d.reason, d.status, d.opened_at, d.evidence_due_at,
			       d.second_opened_at, d.version
			FROM disputes d
			%s
			ORDER BY %s
			LIMIT %s
		)
		SELECT p.id, p.merchant_id, p.payment_id, p.amount_cents, p.currency,
		       p.reason, p.status, p.opened_at, p.evidence_due_at,
		       p.second_opened_at, p.version,
		       COALESCE(c.cnt, 0)::int       AS early_credit_count,
		       COALESCE(c.total, 0)::bigint  AS early_credit_cents
		FROM page p
		LEFT JOIN LATERAL (
			SELECT count(*) AS cnt, sum(ec.amount_cents) AS total
			FROM early_credits ec
			WHERE ec.dispute_id = p.id
		) c ON true
		ORDER BY %s`, whereSQL, orderBy, limitArg, outerOrder)

	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return disputes.WorklistPage{}, trouble("list worklist", err)
	}
	defer rows.Close()

	var items []disputes.WorklistItem
	for rows.Next() {
		var (
			id, merchantID, paymentID, currency, reason, statusName string
			amountCents, version, creditMinor                       int64
			creditCount                                             int
			openedAt, dueAt                                         time.Time
			secondAt                                                *time.Time
		)
		if err := rows.Scan(
			&id, &merchantID, &paymentID, &amountCents, &currency,
			&reason, &statusName, &openedAt, &dueAt,
			&secondAt, &version, &creditCount, &creditMinor,
		); err != nil {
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
			ID:               disputes.ID(id),
			MerchantID:       disputes.MerchantID(merchantID),
			PaymentID:        disputes.PaymentID(paymentID),
			Amount:           amt,
			Reason:           reason,
			Status:           status,
			OpenedAt:         openedAt.UTC(),
			EvidenceDueAt:    dueAt.UTC(),
			Round:            round,
			EarlyCreditCount: creditCount,
			EarlyCreditMinor: creditMinor,
			Version:          version,
		})
	}
	if err := rows.Err(); err != nil {
		return disputes.WorklistPage{}, trouble("read worklist rows", err)
	}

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
