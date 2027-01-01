package outbox

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Again lets every message that left at since or later leave once more, and returns how
// many that are. It's for the day on which the broker has lost what it gave receipts for.
//
// Each message keeps its ID and its place. So every listener recognizes what it has
// handled, and nothing about one dispute overtakes anything else about it.
func Again(ctx context.Context, pool *pgxpool.Pool, since time.Time) (n int64, err error) {
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		marked, err := tx.Exec(ctx, `
			UPDATE outbox SET sent_at = NULL, refused = 0, last_error = NULL, next_try_at = now()
			WHERE sent_at >= $1`, since)
		if err != nil {
			return fmt.Errorf("send again what left since %v: %w", since, err)
		}
		n = marked.RowsAffected()
		_, err = tx.Exec(ctx, `SELECT pg_notify('outbox', '')`)
		return err
	})
	return n, err
}
