// Package versions is for listeners to events that may come in the wrong order. Each
// event says which version of its dispute it led to: 1 when the dispute was opened, 2
// after the next change, and so on. The package notes how far each listener has got, and
// so it can tell what's new, what's old and what's missing.
//
// A version is a number that the owner of the dispute counts. It isn't a time, because
// the clocks of two computers differ.
package versions

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Create makes the table, if it isn't there.
func Create(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS versions (
			listener text   NOT NULL,
			about    text   NOT NULL, -- such as D-17
			version  bigint NOT NULL, -- of the last event that this listener has used
			PRIMARY KEY (listener, about)
		)`)
	return err
}

// Newer notes a version, and returns true, when it's higher than every version of the
// same thing that the listener has noted before. It returns false for old news and for a
// repeat. Then the note stays as it was, and the listener has nothing to do.
//
// It uses the caller's transaction. What the listener does with the event belongs in the
// same one, so that both are kept or neither is. When two copies of a listener come with
// events about the same thing, the second one waits here until the first has committed.
func Newer(ctx context.Context, tx pgx.Tx, listener, about string, version int64) (bool, error) {
	noted, err := tx.Exec(ctx, `
		INSERT INTO versions AS known (listener, about, version) VALUES ($1, $2, $3)
		ON CONFLICT (listener, about) DO UPDATE SET version = excluded.version
		WHERE known.version < excluded.version`, listener, about, version)
	return noted.RowsAffected() == 1, err
}
