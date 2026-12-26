package pgstore

import (
	"context"

	"github.com/jackc/pgx/v5"

	"meridian/internal/disputes"
	"meridian/internal/ledger"
)

// AddAndHold keeps a new dispute and holds its money.
func AddAndHold(ctx context.Context, s *Store, d disputes.Dispute) (disputes.Dispute, error) {
	kept, err := s.Add(ctx, d)
	if err != nil {
		return kept, err
	}
	return kept, pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error { return ledger.HoldFor(ctx, tx, kept) })
}
