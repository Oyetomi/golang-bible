package chase

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// A chase that can't be woken is tried again after a minute, then after two, and so on,
// up to an hour.
const (
	firstPause   = time.Minute
	longestPause = time.Hour
)

// WakeNext wakes one chase whose time has come. It reports false when there is none.
// The new state and the order are kept together, or not at all.
//
// Several copies of the program can call this at the same time. Each of them gets
// another chase.
func (k *Keeper) WakeNext(ctx context.Context, now time.Time) (found bool, err error) {
	var c Chase
	err = pgx.BeginFunc(ctx, k.pool, func(tx pgx.Tx) error {
		c, err = scan(tx.QueryRow(ctx, `
			SELECT `+columns+` FROM chases
			WHERE wake_at <= $1
			ORDER BY wake_at
			LIMIT 1
			FOR UPDATE SKIP LOCKED`, now))
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		found = true
		next, order := c.Wake(now)
		return k.keep(ctx, tx, next, order)
	})
	if err != nil && found {
		err = fmt.Errorf("wake %s, round %d: %w", c.Dispute, c.Number, err)
		return true, errors.Join(err, k.putOff(ctx, c.Round, now, err))
	}
	return found, err
}

// putOff moves a chase that couldn't be woken to a later time. Otherwise it would stay
// the first in the line, and all others would wait behind it.
func (k *Keeper) putOff(ctx context.Context, r Round, now time.Time, why error) error {
	_, err := k.pool.Exec(ctx, `
		UPDATE chases SET
			failed = failed + 1,
			last_error = $4,
			wake_at = $3 + least($5 * power(2, least(failed, 20)), $6) * interval '1 second'
		WHERE dispute = $1 AND round = $2 AND wake_at <= $3`,
		r.Dispute, r.Number, now, why.Error(), firstPause.Seconds(), longestPause.Seconds())
	return err
}
