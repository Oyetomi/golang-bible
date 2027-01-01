package sourced

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"meridian/internal/disputes"
)

// A Recorded event has its place in the list, and says who caused it and when.
type Recorded struct {
	Version int
	At      time.Time
	Who     string
	Event   Event
}

// Load rebuilds a dispute from its events. Its Version is 0 when nobody has opened
// a dispute with this id.
func (s *Store) Load(ctx context.Context, id disputes.ID) (Dispute, error) {
	d, err := s.snapshot(ctx, id)
	if err != nil {
		return Dispute{}, err
	}
	later, err := s.after(ctx, id, d.Version)
	if err != nil {
		return Dispute{}, err
	}
	for _, r := range later {
		d = Apply(d, r.Event)
	}
	if len(later) >= snapshotAfter {
		if err := s.saveSnapshot(ctx, id, d); err != nil {
			slog.WarnContext(ctx, "no snapshot this time", "dispute", id, "error", err)
		}
	}
	return d, nil
}

// History returns everything that has happened to a dispute.
func (s *Store) History(ctx context.Context, id disputes.ID) ([]Recorded, error) {
	return s.after(ctx, id, 0)
}

// after returns the events that come later than version.
func (s *Store) after(ctx context.Context, id disputes.ID, version int) ([]Recorded, error) {
	rows, _ := s.pool.Query(ctx, `
		SELECT version, at, who, name, form, data FROM dispute_events
		WHERE dispute_id = $1 AND version > $2
		ORDER BY version`, id, version)
	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Recorded, error) { // this also returns the error of Query
		var (
			r    Recorded
			name string
			form int
			data []byte
		)
		if err := row.Scan(&r.Version, &r.At, &r.Who, &name, &form, &data); err != nil {
			return r, err
		}
		r.At = r.At.UTC()
		var err error
		r.Event, err = decode(name, form, data, r.At)
		return r, err
	})
	if err != nil {
		return nil, fmt.Errorf("the events of %s: %w", id, err)
	}
	return found, nil
}
