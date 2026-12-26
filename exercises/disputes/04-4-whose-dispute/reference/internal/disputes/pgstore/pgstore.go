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
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/disputes"
	"meridian/internal/disputes/pgstore/db"
)

// A Store is safe for many goroutines. The pool gives each of them a connection
// of its own.
type Store struct {
	pool    *pgxpool.Pool
	queries *db.Queries
}

// New returns a store that uses pool. The tables must be there; see Migrate.
func New(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool, queries: db.New(pool)}
}

// Add keeps a new dispute. It returns the row that Postgres kept and not d,
// because the two can differ: Postgres keeps times to the microsecond.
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
	return fromRow(row), nil
}

// Get returns the dispute with this id, or disputes.ErrNotFound when this caller
// has none.
func (s *Store) Get(ctx context.Context, caller disputes.Caller, id string) (disputes.Dispute, error) {
	row, err := s.queries.GetDispute(ctx, db.GetDisputeParams{
		ID: id, MerchantID: caller.MerchantID, Staff: caller.Staff,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return disputes.Dispute{}, disputes.ErrNotFound
	}
	if err != nil {
		return disputes.Dispute{}, fmt.Errorf("get dispute %s: %w", id, err)
	}
	return fromRow(row), nil
}

// Update runs change on the row while it's locked. The lock belongs to the
// transaction, so commit and rollback both open it, and so does a crash.
func (s *Store) Update(ctx context.Context, caller disputes.Caller, id string, change func(*disputes.Dispute) error) (disputes.Dispute, error) {
	var kept disputes.Dispute
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		queries := s.queries.WithTx(tx)
		row, err := queries.LockDispute(ctx, db.LockDisputeParams{ // whoever comes second waits here
			ID: id, MerchantID: caller.MerchantID, Staff: caller.Staff,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return disputes.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("lock dispute %s: %w", id, err)
		}
		d := fromRow(row)
		if err := change(&d); err != nil {
			return err // BeginFunc rolls back, and nothing has changed
		}
		row, err = queries.UpdateDispute(ctx, db.UpdateDisputeParams{
			ID:            id,
			MerchantID:    d.MerchantID,
			PaymentID:     d.PaymentID,
			AmountCents:   d.AmountCents,
			Currency:      d.Currency,
			Reason:        d.Reason,
			Status:        string(d.Status),
			OpenedAt:      d.OpenedAt,
			EvidenceDueAt: d.EvidenceDueAt,
			Evidence:      textOrNull(d.Evidence),
			ClosedAt:      timeOrNull(d.ClosedAt),
		})
		if err != nil {
			return fmt.Errorf("change dispute %s: %w", id, err)
		}
		kept = fromRow(row)
		return nil // BeginFunc commits
	})
	if err != nil {
		return disputes.Dispute{}, err
	}
	return kept, nil
}

// fromRow turns a row into what the rules work with. The driver returns times in
// the time zone of this computer, and the rules use UTC everywhere.
func fromRow(r db.Dispute) disputes.Dispute {
	return disputes.Dispute{
		ID:            r.ID,
		MerchantID:    r.MerchantID,
		PaymentID:     r.PaymentID,
		AmountCents:   r.AmountCents,
		Currency:      r.Currency,
		Reason:        r.Reason,
		Status:        disputes.Status(r.Status),
		OpenedAt:      r.OpenedAt.UTC(),
		EvidenceDueAt: r.EvidenceDueAt.UTC(),
		Evidence:      r.Evidence.String,     // "" when the column is NULL
		ClosedAt:      r.ClosedAt.Time.UTC(), // and here the zero time
		Version:       r.Version,
	}
}

// textOrNull says "nothing was sent" the way the table does. In Go that's an empty
// text, and in the table it's NULL.
func textOrNull(s string) pgtype.Text {
	return pgtype.Text{String: s, Valid: s != ""}
}

// timeOrNull does the same for a time: the zero time becomes NULL.
func timeOrNull(t time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: t, Valid: !t.IsZero()}
}
