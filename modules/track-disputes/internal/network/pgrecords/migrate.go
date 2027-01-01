package pgrecords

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

// Migrate creates the tables owned by internal/network. Safe to call from several
// processes at once; it shares the advisory lock and schema_migrations table.
func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	names, err := fs.Glob(migrations, "migrations/*.sql")
	if err != nil {
		return err
	}
	for _, name := range names {
		sql, err := fs.ReadFile(migrations, name)
		if err != nil {
			return err
		}
		name = "network" + name[len("migrations"):] // network/0001_network.sql
		err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error { return runOnce(ctx, tx, name, string(sql)) })
		if err != nil {
			return fmt.Errorf("migration %s: %w", name, err)
		}
	}
	return nil
}

func runOnce(ctx context.Context, tx pgx.Tx, name, sql string) error {
	for _, first := range []string{
		`SET LOCAL lock_timeout = 0`,
		`SELECT pg_advisory_xact_lock(7310003)`,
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
		return err
	}
	if _, err := tx.Exec(ctx, `SET LOCAL lock_timeout = '5s'`); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, sql)
	return err
}
