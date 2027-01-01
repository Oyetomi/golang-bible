package board

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// Switch shows another edition to everybody from now on. It never takes them back in
// time: while the new edition isn't as far as the one that they see, it returns ErrNotReady
// and changes nothing.
//
// Done says how far an edition has come. It's a number that only grows.
func (b *Board) Switch(ctx context.Context, to int, done func(ctx context.Context, edition int) (uint64, error)) error {
	return pgx.BeginFunc(ctx, b.pool, func(tx pgx.Tx) error {
		// Two copies of the program may want to switch at the same time.
		if _, err := tx.Exec(ctx, `LOCK TABLE board_shown IN SHARE ROW EXCLUSIVE MODE`); err != nil {
			return err
		}
		var shown int
		err := tx.QueryRow(ctx, `SELECT edition FROM board_shown`).Scan(&shown)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if shown == to {
			return nil
		}
		// The new one first. Both go on while we ask. If we asked for the old one first, it
		// could get ahead before we've heard about the new one.
		is, err := done(ctx, to)
		if err != nil {
			return err
		}
		if shown != 0 {
			must, err := done(ctx, shown)
			if err != nil {
				return err
			}
			if is < must {
				return fmt.Errorf("edition %d has come to %d, and %d is at %d: %w", to, is, shown, must, ErrNotReady)
			}
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO board_shown (edition) VALUES ($1)
			ON CONFLICT (only_one) DO UPDATE SET edition = EXCLUDED.edition`, to)
		return err
	})
}
