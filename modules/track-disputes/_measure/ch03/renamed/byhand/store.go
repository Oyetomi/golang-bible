// Package pgstore is chapter 3's store once more, with its SQL in Go strings and
// its rows scanned by hand. Only the measurement "renamed" uses it. It puts this
// file in the place of pgstore.go, db/ and queries.sql.
package pgstore

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/disputes"
)

// A Store keeps disputes in PostgreSQL.
type Store struct{ pool *pgxpool.Pool }

// New returns a store that uses pool.
func New(pool *pgxpool.Pool) *Store { return &Store{pool} }

const columns = `id, merchant_id, payment_id, amount_cents, currency, reason, status, opened_at, evidence_due_at, evidence`

// Add keeps a new dispute and returns the row that Postgres kept.
func (s *Store) Add(ctx context.Context, d disputes.Dispute) (disputes.Dispute, error) {
	kept, err := scan(s.pool.QueryRow(ctx, `
		INSERT INTO disputes (merchant_id, payment_id, amount_cents, currency, reason,
			status, opened_at, evidence_due_at, evidence)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING `+columns,
		d.MerchantID, d.PaymentID, d.AmountCents, d.Currency, d.Reason,
		d.Status, d.OpenedAt, d.EvidenceDueAt, textOrNull(d.Evidence)))
	if err != nil {
		return disputes.Dispute{}, fmt.Errorf("add a dispute: %w", err)
	}
	return kept, nil
}

// Get returns the dispute with this id, or disputes.ErrNotFound.
func (s *Store) Get(ctx context.Context, id string) (disputes.Dispute, error) {
	d, err := scan(s.pool.QueryRow(ctx, `SELECT `+columns+` FROM disputes WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return disputes.Dispute{}, disputes.ErrNotFound
	}
	if err != nil {
		return disputes.Dispute{}, fmt.Errorf("get dispute %s: %w", id, err)
	}
	return d, nil
}

// Save overwrites every column of the dispute with the same id.
func (s *Store) Save(ctx context.Context, d disputes.Dispute) error {
	done, err := s.pool.Exec(ctx, `
		UPDATE disputes SET merchant_id = $2, payment_id = $3, amount_cents = $4,
			currency = $5, reason = $6, status = $7, opened_at = $8,
			evidence_due_at = $9, evidence = $10
		WHERE id = $1`,
		d.ID, d.MerchantID, d.PaymentID, d.AmountCents,
		d.Currency, d.Reason, d.Status, d.OpenedAt,
		d.EvidenceDueAt, textOrNull(d.Evidence))
	if err != nil {
		return fmt.Errorf("save dispute %s: %w", d.ID, err)
	}
	if done.RowsAffected() == 0 {
		return disputes.ErrNotFound
	}
	return nil
}

func scan(row pgx.Row) (disputes.Dispute, error) {
	var (
		d        disputes.Dispute
		evidence *string // nil when the column is NULL
	)
	err := row.Scan(&d.ID, &d.MerchantID, &d.PaymentID, &d.AmountCents, &d.Currency,
		&d.Reason, &d.Status, &d.OpenedAt, &d.EvidenceDueAt, &evidence)
	if err != nil {
		return disputes.Dispute{}, err
	}
	if evidence != nil {
		d.Evidence = *evidence
	}
	d.OpenedAt, d.EvidenceDueAt = d.OpenedAt.UTC(), d.EvidenceDueAt.UTC()
	return d, nil
}

func textOrNull(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
