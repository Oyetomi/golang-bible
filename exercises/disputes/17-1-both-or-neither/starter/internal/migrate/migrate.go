// Package migrate runs the SQL files that make a package's tables. Each package keeps
// its own files and numbers them without asking the others. It's the runner of
// chapter 3, with the package's name in front of each file's.
package migrate

import (
	"context"
	"fmt"
	"io/fs"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// lock is the number of an advisory lock. internal/disputes/pgstore uses the same
// one, so that only one program changes tables at a time, whichever they are.
const lock = 7_310_003

// Run runs the files that this database hasn't had yet, in the order of their names.
// Owner is the package that they belong to. In the table of what has run, a file is
// called "outbox/0001_outbox.sql". Many programs can call Run at the same time.
func Run(ctx context.Context, pool *pgxpool.Pool, owner string, files fs.FS) error {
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
			return runOnce(ctx, tx, owner+"/"+name, string(sql))
		})
		if err != nil {
			return fmt.Errorf("migration %s/%s: %w", owner, name, err)
		}
	}
	return nil
}

func runOnce(ctx context.Context, tx pgx.Tx, name, sql string) error {
	for _, first := range []string{
		`SET LOCAL lock_timeout = 0`, // this queue may take longer than a change of one row
		fmt.Sprintf(`SELECT pg_advisory_xact_lock(%d)`, lock),
		`CREATE TABLE IF NOT EXISTS schema_migrations (
			name       text        PRIMARY KEY,
			applied_at timestamptz NOT NULL DEFAULT now()
		)`,
	} {
		if _, err := tx.Exec(ctx, first); err != nil {
			return err
		}
	}
	noted, err := tx.Exec(ctx, `INSERT INTO schema_migrations (name) VALUES ($1) ON CONFLICT DO NOTHING`, name)
	if err != nil || noted.RowsAffected() == 0 {
		return err // when there's no error, it ran before
	}
	// A change that waits for a busy table makes everybody behind it wait too, so give
	// up soon and try again later.
	if _, err := tx.Exec(ctx, `SET LOCAL lock_timeout = '5s'`); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, sql)
	return err
}
