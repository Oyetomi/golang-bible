package main

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/sourced"
)

// loadRow reads a dispute the normal way.
func loadRow(ctx context.Context, pool *pgxpool.Pool, id sourced.ID) (sourced.Dispute, error) {
	var (
		d        sourced.Dispute
		cents    int64
		currency string
		evidence *string
	)
	err := pool.QueryRow(ctx, `
		SELECT version, merchant_id, payment_id, amount_cents, currency, reason,
		       status, round, evidence_due_at, evidence, credited_cents
		FROM dispute_rows WHERE id = $1`, id).Scan(
		&d.Version, &d.Merchant, &d.Payment, &cents, &currency, &d.Reason,
		&d.Status, &d.Round, &d.EvidenceDueAt, &evidence, &d.Credited)
	if err != nil {
		return d, err
	}
	if evidence != nil {
		d.Evidence = *evidence
	}
	d.Amount, err = sourced.NewMoney(cents, currency)
	return d, err
}
