package httpapi

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// heldFor is for the merchant's page.
func heldFor(ctx context.Context, pool *pgxpool.Pool, merchant string) (cents int64, err error) {
	err = pool.QueryRow(ctx, `SELECT coalesce(-sum(minor), 0) FROM ledger_lines WHERE account = 'held/' || $1`, merchant).Scan(&cents)
	return cents, err
}

var _ = heldFor
