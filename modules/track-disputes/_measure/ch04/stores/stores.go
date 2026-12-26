// Package stores has the two ways to change a dispute that aren't in the system.
// They exist to be measured.
package stores

import (
	"context"
	"sync/atomic"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/disputes"
	"meridian/internal/disputes/pgstore"
)

// Unlocked works as the service did in chapter 3: it reads, lets the rule decide,
// and overwrites the row. Between the three, anybody can do the same.
type Unlocked struct {
	*pgstore.Store
	Pool *pgxpool.Pool
}

func (s *Unlocked) Update(ctx context.Context, caller disputes.Caller, id string, change func(*disputes.Dispute) error) (disputes.Dispute, error) {
	d, err := s.Get(ctx, caller, id)
	if err != nil {
		return disputes.Dispute{}, err
	}
	if err := change(&d); err != nil {
		return disputes.Dispute{}, err
	}
	d.Version++
	_, err = s.Pool.Exec(ctx, overwrite, columns(d))
	return d, err
}

// Versions locks nothing. When it writes, it says which version it has read. If
// that's no longer the version of the row, it starts again.
type Versions struct {
	*pgstore.Store
	Pool  *pgxpool.Pool
	Again atomic.Int64 // how often it had to start again
}

func (s *Versions) Update(ctx context.Context, caller disputes.Caller, id string, change func(*disputes.Dispute) error) (disputes.Dispute, error) {
	for {
		d, err := s.Get(ctx, caller, id)
		if err != nil {
			return disputes.Dispute{}, err
		}
		if err := change(&d); err != nil {
			return disputes.Dispute{}, err
		}
		tag, err := s.Pool.Exec(ctx, overwrite+` AND version = @version`, columns(d))
		if err != nil {
			return disputes.Dispute{}, err
		}
		if tag.RowsAffected() == 1 {
			d.Version++
			return d, nil
		}
		s.Again.Add(1) // somebody was faster: read again, decide again
	}
}

const overwrite = `
UPDATE disputes SET
    merchant_id = @merchant_id, payment_id = @payment_id, amount_cents = @amount_cents,
    currency = @currency, reason = @reason, status = @status, opened_at = @opened_at,
    evidence_due_at = @evidence_due_at, evidence = @evidence, closed_at = @closed_at,
    version = version + 1
WHERE id = @id`

func columns(d disputes.Dispute) pgx.NamedArgs {
	args := pgx.NamedArgs{
		"id": d.ID, "merchant_id": d.MerchantID, "payment_id": d.PaymentID, "amount_cents": d.AmountCents,
		"currency": d.Currency, "reason": d.Reason, "status": string(d.Status), "opened_at": d.OpenedAt,
		"evidence_due_at": d.EvidenceDueAt, "evidence": nil, "closed_at": nil, "version": d.Version,
	}
	if d.Evidence != "" {
		args["evidence"] = d.Evidence
	}
	if !d.ClosedAt.IsZero() {
		args["closed_at"] = d.ClosedAt
	}
	return args
}
