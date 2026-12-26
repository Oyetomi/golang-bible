package ledger

import (
	"context"
	"embed"
	"fmt"
	"io/fs"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Migrate makes the tables of the books. Many programs can call it at the same time.
//
// It's the runner of chapter 3 once more, and it writes into the same schema_migrations,
// with our name in front of the file's. Two copies of thirty lines are cheaper than a
// package that both parts would have to agree on. A third copy would change that.
func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	names, err := fs.Glob(migrations, "migrations/*.sql") // sorted, and each name begins with four digits
	if err != nil {
		return err
	}
	for _, name := range names {
		sql, err := fs.ReadFile(migrations, name)
		if err != nil {
			return err
		}
		name = "ledger" + name[len("migrations"):] // ledger/0001_ledger.sql
		err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error { return runOnce(ctx, tx, name, string(sql)) })
		if err != nil {
			return fmt.Errorf("migration %s: %w", name, err)
		}
	}
	return nil
}

func runOnce(ctx context.Context, tx pgx.Tx, name, sql string) error {
	for _, first := range []string{
		`SET LOCAL lock_timeout = 0`,            // this queue may take longer than a change of one row
		`SELECT pg_advisory_xact_lock(7310003)`, // the number of internal/disputes/pgstore: one at a time, whoever it is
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
	// A change that waits for a busy table makes everybody behind it wait too.
	if _, err := tx.Exec(ctx, `SET LOCAL lock_timeout = '5s'`); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, sql)
	return err
}
