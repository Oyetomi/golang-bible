package chase

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// WakeNext wakes one chase whose time has come. It reports false when there is none.
// The new state and the order are kept together, or not at all.
//
// This is a draft. It works, as long as there's one copy of the program and nothing ever
// goes wrong.
func (k *Keeper) WakeNext(ctx context.Context, now time.Time) (found bool, err error) {
	c, err := scan(k.pool.QueryRow(ctx, `
		SELECT `+columns+` FROM chases
		WHERE wake_at <= $1
		LIMIT 1`, now))
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	next, order := c.Wake(now)
	err = pgx.BeginFunc(ctx, k.pool, func(tx pgx.Tx) error {
		return k.keep(ctx, tx, next, order)
	})
	if err != nil {
		return true, fmt.Errorf("wake %s, round %d: %w", c.Dispute, c.Number, err)
	}
	return true, nil
}
