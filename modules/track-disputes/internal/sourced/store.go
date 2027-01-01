package sourced

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/disputes"
)

//go:embed tables/*.sql
var tables embed.FS

// Create makes the tables, unless they're there already.
func Create(ctx context.Context, pool *pgxpool.Pool) error {
	names, err := fs.Glob(tables, "tables/*.sql")
	if err != nil {
		return err
	}
	for _, name := range names {
		sql, err := tables.ReadFile(name)
		if err != nil {
			return err
		}
		if _, err := pool.Exec(ctx, string(sql)); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	return nil
}

// A Store keeps disputes in PostgreSQL, each as the list of its events.
type Store struct {
	pool *pgxpool.Pool
	now  func() time.Time
}

// New returns a store that uses pool. The tables must be there; see Create.
func New(pool *pgxpool.Pool, now func() time.Time) *Store {
	return &Store{pool, now}
}

// ErrConflict means that somebody else added to the dispute after it was loaded.
var ErrConflict = errors.New("the dispute has changed since it was loaded")

// Append adds events to the end of a dispute's list, all of them or none. expected
// is the version that they were decided on. When the list is longer than that by
// now, Append adds nothing and returns ErrConflict.
func (s *Store) Append(ctx context.Context, id disputes.ID, expected int, who string, events ...Event) error {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		for i, e := range events {
			form, data, err := encode(e)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO dispute_events (dispute_id, version, name, form, data, who, at)
				VALUES ($1, $2, $3, $4, $5, $6, $7)`,
				id, expected+1+i, e.name(), form, data, who, s.now()); err != nil {
				return err
			}
			if err := follow(ctx, tx, id, e); err != nil {
				return err
			}
		}
		return nil
	})
	// 23505 is what PostgreSQL answers when a primary key is taken: somebody else
	// has put an event in this place.
	if e, ok := errors.AsType[*pgconn.PgError](err); ok && e.Code == "23505" {
		return ErrConflict
	}
	return err
}

// attempts is how often Handle tries when others keep being faster.
const attempts = 5

// Handle carries out one command: load the dispute, decide, and keep the events.
// After a conflict it starts from the beginning. The decision is made again, and
// this time it's about a dispute that has the other writer's event in it.
func (s *Store) Handle(ctx context.Context, id disputes.ID, who string, c Command) (Dispute, error) {
	err := ErrConflict
	for range attempts {
		var d Dispute
		if d, err = s.Load(ctx, id); err != nil {
			return Dispute{}, err
		}
		events, refused := Decide(d, c, s.now())
		if refused != nil {
			return d, refused
		}
		if err = s.Append(ctx, id, d.Version, who, events...); err == nil {
			return Rebuild(d, events...), nil
		}
		if !errors.Is(err, ErrConflict) {
			return d, err
		}
	}
	return Dispute{}, err
}
