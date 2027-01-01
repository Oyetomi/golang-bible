package board

import (
	"context"
)

// Switch shows another edition to everybody from now on.
//
// TODO: the draft shows it at once, however far it has come.
//
// Done says how far an edition has come. It's a number that only grows.
func (b *Board) Switch(ctx context.Context, to int, done func(ctx context.Context, edition int) (uint64, error)) error {
	_, err := b.pool.Exec(ctx, `
		INSERT INTO board_shown (edition) VALUES ($1)
		ON CONFLICT (only_one) DO UPDATE SET edition = EXCLUDED.edition`, to)
	return err
}
