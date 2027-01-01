package inbox

import (
	"context"
	"database/sql"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Status summarizes inbox rows whose handler started an outside call and has not yet
// recorded done_at. A row that stays unfinished past a turn means a handler crashed
// mid-call and the next try will see unsure=true.
type Status struct {
	Unfinished int64
	OldestAge  time.Duration
}

// Check inspects the inbox table at now.
func Check(ctx context.Context, pool *pgxpool.Pool, now time.Time) (Status, error) {
	var (
		s      Status
		oldest sql.NullTime
	)
	err := pool.QueryRow(ctx, `
		SELECT count(*), min(began_at)
		FROM inbox
		WHERE done_at IS NULL`).Scan(&s.Unfinished, &oldest)
	if err != nil {
		return Status{}, err
	}
	if oldest.Valid && now.After(oldest.Time) {
		s.OldestAge = now.Sub(oldest.Time)
	}
	return s, nil
}
