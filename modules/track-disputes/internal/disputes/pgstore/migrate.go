package pgstore

import (
	"context"
	"embed"
	"fmt"
	"io/fs"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// The files travel inside the program, so a program always has the tables that it
// was written for.
//
//go:embed migrations/*.sql
var migrations embed.FS

// migrationLock is the number of our advisory lock. Any number would do, as long
// as every copy of this program uses the same one and no other program does.
const migrationLock = 7_310_003

// Migrate runs the migrations that this database hasn't had yet, in the order of
// their names. Many programs can call it at the same time.
func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	files, err := fs.Sub(migrations, "migrations")
	if err != nil {
		return err
	}
	return migrate(ctx, pool, files)
}

func migrate(ctx context.Context, pool *pgxpool.Pool, files fs.FS) error {
	names, err := fs.Glob(files, "*.sql") // sorted, and each name begins with four digits
	if err != nil {
		return err
	}
	for _, name := range names {
		sql, err := fs.ReadFile(files, name)
		if err != nil {
			return err
		}
		// The file and the note that it ran are one transaction: both or neither.
		err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			return runOnce(ctx, tx, name, string(sql))
		})
		if err != nil {
			return fmt.Errorf("migration %s: %w", name, err)
		}
	}
	return nil
}

func runOnce(ctx context.Context, tx pgx.Tx, name, sql string) error {
	// Wait until no other program is migrating. The lock ends with the transaction,
	// so a program that is killed can't leave it locked. The limit that main sets for
	// changes of a dispute is far too short for this queue, so take it away.
	if _, err := tx.Exec(ctx, `SET LOCAL lock_timeout = 0`); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, migrationLock); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		name       text        PRIMARY KEY,
		applied_at timestamptz NOT NULL DEFAULT now()
	)`); err != nil {
		return err
	}
	noted, err := tx.Exec(ctx, `INSERT INTO schema_migrations (name) VALUES ($1) ON CONFLICT DO NOTHING`, name)
	if err != nil || noted.RowsAffected() == 0 {
		return err // when there's no error, it ran before
	}
	// The old program may still be serving. A change that waits for a busy table
	// makes everybody behind it wait too, so give up soon and try again later.
	if _, err := tx.Exec(ctx, `SET LOCAL lock_timeout = '5s'`); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, sql)
	return err
}
