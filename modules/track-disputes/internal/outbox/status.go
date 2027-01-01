package outbox

import (
	"context"
	"database/sql"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Status summarizes what is currently waiting in the outbox table for night-shift
// monitoring: how many rows wait, how old the oldest waiting row is, and how many
// rows have been refused at least five times and need a person.
type Status struct {
	Waiting     int64
	OldestAge   time.Duration
	RefusedLoud int64
}

// Check inspects the outbox table at now.
func Check(ctx context.Context, pool *pgxpool.Pool, now time.Time) (Status, error) {
	var (
		s      Status
		oldest sql.NullTime
	)
	err := pool.QueryRow(ctx, `
		SELECT count(*),
		       min(happened_at),
		       count(*) FILTER (WHERE refused >= $1)
		FROM outbox
		WHERE sent_at IS NULL`, loud).Scan(&s.Waiting, &oldest, &s.RefusedLoud)
	if err != nil {
		return Status{}, err
	}
	if oldest.Valid && now.After(oldest.Time) {
		s.OldestAge = now.Sub(oldest.Time)
	}
	return s, nil
}
