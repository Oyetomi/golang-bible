// Package inbox remembers which messages a listener has handled, so that one that is
// delivered again changes nothing.
package inbox

import (
	"context"
	"embed"
	"io/fs"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/migrate"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Migrate makes the table, or brings it up to date.
func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	files, err := fs.Sub(migrations, "migrations")
	if err != nil {
		return err
	}
	return migrate.Run(ctx, pool, "inbox", files)
}

// Once does the work for a message, unless this listener has done it before. Then it
// returns nil, and doesn't call work. The note that the message is handled is in the
// transaction that work gets, so the two are kept together or not at all. Work has to
// do everything through tx: what it does elsewhere can happen twice.
func Once(ctx context.Context, pool *pgxpool.Pool, listener, id string, work func(tx pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		// When another copy is handling the same message right now, this waits until
		// that one has committed or given up.
		noted, err := tx.Exec(ctx, `
			INSERT INTO inbox (listener, message_id, done_at) VALUES ($1, $2, now())
			ON CONFLICT DO NOTHING`, listener, id)
		if err != nil || noted.RowsAffected() == 0 {
			return err // when there's no error, it was handled before
		}
		return work(tx)
	})
}

// Forget removes notes that are older than age, and returns how many. Age has to be
// longer than the time in which a message can come again.
func Forget(ctx context.Context, pool *pgxpool.Pool, age time.Duration) (int64, error) {
	gone, err := pool.Exec(ctx, `DELETE FROM inbox WHERE began_at < now() - $1::interval`, age)
	return gone.RowsAffected(), err
}
