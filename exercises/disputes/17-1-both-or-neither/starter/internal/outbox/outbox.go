// Package outbox keeps messages that have to leave in a table of the database, until
// the broker has them. A message is written in the same transaction as the change that
// it tells about, so both are kept or neither is.
package outbox

import (
	"context"
	"embed"
	"io/fs"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/messaging"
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
	return migrate.Run(ctx, pool, "outbox", files)
}

// Write puts m into the outbox. It uses the caller's transaction, so m leaves when that
// commits, and never when it doesn't. About names what m is about, such as "D-17".
// Messages about the same thing leave in the order in which they were written.
func Write(ctx context.Context, tx pgx.Tx, about string, m messaging.Message) error {
	// TODO: nothing is written yet, and nobody rings.
	return nil
}
