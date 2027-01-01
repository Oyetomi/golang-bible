package outbox

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Sent calls each once for every event that happened from the moment from on and before to,
// and has left. Commands aren't events, so they're not in it. The table remembers a week.
func Sent(ctx context.Context, pool *pgxpool.Pool, from, to time.Time, each func(at time.Time, subject string)) error {
	rows, err := pool.Query(ctx, `
		SELECT happened_at, subject FROM outbox
		WHERE sent_at IS NOT NULL AND subject LIKE 'event.%' AND happened_at >= $1 AND happened_at < $2`, from, to)
	if err != nil {
		return err
	}
	var (
		at      time.Time
		subject string
	)
	_, err = pgx.ForEachRow(rows, []any{&at, &subject}, func() error {
		each(at, subject)
		return nil
	})
	return err
}
