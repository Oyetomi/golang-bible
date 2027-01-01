package outbox

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Again lets every message that left at since or later leave once more, and returns how
// many that are. It's for the day on which the broker has lost what it gave receipts for.
//
// Each message keeps its ID and its place. So every listener recognizes what it has
// handled, and nothing about one dispute overtakes anything else about it.
func Again(ctx context.Context, pool *pgxpool.Pool, since time.Time) (n int64, err error) {
	return 0, errors.New("not written yet")
}
