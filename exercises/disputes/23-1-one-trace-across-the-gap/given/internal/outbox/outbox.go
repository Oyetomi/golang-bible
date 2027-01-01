// Package outbox keeps messages that have to leave in a table of the database, until
// the broker has them. A message is written in the same transaction as the change that
// it tells about, so both are kept or neither is.
package outbox

import (
	"cmp"
	"context"
	"embed"
	"fmt"
	"io/fs"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/messaging"
	"meridian/internal/migrate"
	"meridian/internal/ops"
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
	tp := cmp.Or(m.TraceParent, ops.InjectTrace(ctx))
	if _, err := tx.Exec(ctx, `
		INSERT INTO outbox (about, id, subject, happened_at, correlation_id, causation_id, data, traceparent)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		about, m.ID, m.Subject, m.Time, m.CorrelationID, m.CausationID, m.Data, tp); err != nil {
		return fmt.Errorf("write %s about %s into the outbox: %w", m.Subject, about, err)
	}
	// The doorbell. PostgreSQL rings it when tx commits, and not before.
	_, err := tx.Exec(ctx, `SELECT pg_notify('outbox', '')`)
	return err
}
