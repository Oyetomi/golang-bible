// Package pgstore keeps disputes in PostgreSQL. They're still there when the
// program has stopped, and when it was killed.
//
// The tables are made by migrations/. The SQL is in queries.sql, and db/ is Go
// code that sqlc generates from both. After a change to either of them, run
//
//	go tool -modfile=tools.mod sqlc generate
package pgstore

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/disputes"
	"meridian/internal/disputes/pgstore/db"
)

// A Store is safe for many goroutines. The pool gives each of them a connection
// of its own.
type Store struct{ queries *db.Queries }

// New returns a store that uses pool. The tables must be there; see Migrate.
func New(pool *pgxpool.Pool) *Store {
	return &Store{db.New(pool)}
}

// Add keeps a new dispute and returns it with its id.
func (s *Store) Add(ctx context.Context, d disputes.Dispute) (disputes.Dispute, error) {
	row, err := s.queries.InsertDispute(ctx, db.InsertDisputeParams{
		MerchantID:    d.MerchantID,
		PaymentID:     d.PaymentID,
		AmountCents:   d.AmountCents,
		Currency:      d.Currency,
		Reason:        d.Reason,
		Status:        string(d.Status),
		OpenedAt:      d.OpenedAt,
		EvidenceDueAt: d.EvidenceDueAt,
		Evidence:      textOrNull(d.Evidence),
	})
	if err != nil {
		return disputes.Dispute{}, fmt.Errorf("add a dispute: %w", err)
	}
	d.ID = row.ID
	return d, nil
}

// Get returns the dispute with this id.
func (s *Store) Get(ctx context.Context, id string) (disputes.Dispute, error) {
	row, err := s.queries.GetDispute(ctx, id)
	if err != nil {
		return disputes.Dispute{}, fmt.Errorf("get dispute %s: %w", id, err)
	}
	return fromRow(row), nil
}

// Save overwrites every column of the dispute with the same id.
func (s *Store) Save(ctx context.Context, d disputes.Dispute) error {
	_, err := s.queries.UpdateDispute(ctx, db.UpdateDisputeParams{
		ID:            d.ID,
		MerchantID:    d.MerchantID,
		PaymentID:     d.PaymentID,
		AmountCents:   d.AmountCents,
		Currency:      d.Currency,
		Reason:        d.Reason,
		Status:        string(d.Status),
		OpenedAt:      d.OpenedAt,
		EvidenceDueAt: d.EvidenceDueAt,
		Evidence:      textOrNull(d.Evidence),
	})
	if err != nil {
		return fmt.Errorf("save dispute %s: %w", d.ID, err)
	}
	return nil
}

// fromRow turns a row into what the rules work with.
func fromRow(r db.Dispute) disputes.Dispute {
	return disputes.Dispute{
		ID:            r.ID,
		MerchantID:    r.MerchantID,
		PaymentID:     r.PaymentID,
		AmountCents:   r.AmountCents,
		Currency:      r.Currency,
		Reason:        r.Reason,
		Status:        disputes.Status(r.Status),
		OpenedAt:      r.OpenedAt,
		EvidenceDueAt: r.EvidenceDueAt,
		Evidence:      r.Evidence.String, // "" when the column is NULL
	}
}

// textOrNull says "nothing was sent" the way the table does. In Go that's an empty
// text, and in the table it's NULL.
func textOrNull(s string) pgtype.Text {
	return pgtype.Text{String: s, Valid: s != ""}
}
