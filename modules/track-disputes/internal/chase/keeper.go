package chase

import (
	"context"
	"embed"
	"errors"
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
	return migrate.Run(ctx, pool, "chase", files)
}

// ErrUnknown means that there's news about a round which we don't follow. Perhaps the
// news that it has opened is still on its way. So it's worth another try.
var ErrUnknown = errors.New("nobody follows this round yet")

// Give hands an order to whoever carries it out. It writes with tx, and does nothing
// else. So the order leaves when the new state is kept, and never without it.
type Give func(ctx context.Context, tx pgx.Tx, c Chase, o Order) error

// A Keeper keeps the chases in a table, and wakes them when it's time.
type Keeper struct {
	pool *pgxpool.Pool
	give Give
}

// NewKeeper returns a Keeper. The table must be there; see Migrate.
func NewKeeper(pool *pgxpool.Pool, give Give) *Keeper { return &Keeper{pool, give} }

const columns = `dispute, round, merchant, due_at, answer_by, state, since`

func scan(row pgx.Row) (c Chase, err error) {
	err = row.Scan(&c.Dispute, &c.Number, &c.Merchant, &c.DueAt, &c.AnswerBy, &c.State, &c.Since)
	return c, err
}

// keep writes the new state and gives the order, if there is one.
func (k *Keeper) keep(ctx context.Context, tx pgx.Tx, c Chase, o Order) error {
	if _, err := tx.Exec(ctx, `
		UPDATE chases SET state = $3, since = $4, wake_at = $5, failed = 0, last_error = NULL
		WHERE dispute = $1 AND round = $2`, c.Dispute, c.Number, c.State, c.Since, orNull(c.WakeAt())); err != nil {
		return err
	}
	if o == Nothing {
		return nil
	}
	return k.give(ctx, tx, c, o)
}

// orNull turns the zero time into NULL, which means never.
func orNull(at time.Time) *time.Time {
	if at.IsZero() {
		return nil
	}
	return &at
}
