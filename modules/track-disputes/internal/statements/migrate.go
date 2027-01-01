package statements

import (
	"context"
	"embed"
	"io/fs"

	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/migrate"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Migrate makes the tables of this package, or brings them up to date.
func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	files, err := fs.Sub(migrations, "migrations")
	if err != nil {
		return err
	}
	return migrate.Run(ctx, pool, "statements", files)
}
