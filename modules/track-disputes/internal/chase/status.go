package chase

import (
	"context"
	"database/sql"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Status summarizes overdue deadline timers and stuck rounds in the chases table.
type Status struct {
	Overdue       int64
	OldestOverdue time.Duration
	Stuck         int64
}

// Check inspects the chases table at now.
func Check(ctx context.Context, pool *pgxpool.Pool, now time.Time) (Status, error) {
	var (
		s      Status
		oldest sql.NullTime
	)
	err := pool.QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE wake_at IS NOT NULL AND wake_at <= $1),
		       min(wake_at) FILTER (WHERE wake_at IS NOT NULL AND wake_at <= $1),
		       count(*) FILTER (WHERE state = 'stuck')
		FROM chases`, now).Scan(&s.Overdue, &oldest, &s.Stuck)
	if err != nil {
		return Status{}, err
	}
	if oldest.Valid && now.After(oldest.Time) {
		s.OldestOverdue = now.Sub(oldest.Time)
	}
	return s, nil
}
