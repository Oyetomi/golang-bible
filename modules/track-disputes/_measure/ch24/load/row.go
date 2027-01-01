package main

import (
	"context"

	"meridian/internal/disputes"
	"meridian/internal/disputes/pgstore"
)

// loadRow reads a dispute the normal way, through the finished pgstore.Store
// (disputes LEFT JOIN early_credits, rebuilt with disputes.Restore).
func loadRow(ctx context.Context, store *pgstore.Store, id disputes.ID) (disputes.Dispute, error) {
	return store.Get(ctx, disputes.Caller{Staff: true}, id)
}
