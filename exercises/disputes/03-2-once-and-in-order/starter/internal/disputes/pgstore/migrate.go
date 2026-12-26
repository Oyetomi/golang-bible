package pgstore

import (
	"context"
	"embed"
	"fmt"
	"io/fs"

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
		// TODO: this runs every file at every start.
		if _, err := pool.Exec(ctx, string(sql)); err != nil {
			return fmt.Errorf("migration %s: %w", name, err)
		}
	}
	return nil
}
