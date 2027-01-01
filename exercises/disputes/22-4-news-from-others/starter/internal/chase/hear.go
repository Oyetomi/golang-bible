package chase

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// Open begins to follow a round. Message is the id of the message that told us, so the
// same one changes nothing when it comes again.
//
// This is a draft: it doesn't look at the message id yet.
func (k *Keeper) Open(ctx context.Context, message string, c Chase) error {
	_, err := k.pool.Exec(ctx, `
		INSERT INTO chases (`+columns+`, wake_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (dispute, round) DO UPDATE SET state = EXCLUDED.state, wake_at = EXCLUDED.wake_at`,
		c.Dispute, c.Number, c.Merchant, c.DueAt, c.AnswerBy, c.State, c.Since, orNull(c.WakeAt()))
	return err
}

// Tell passes on news about a round. What changes, and what has to be done now, is kept
// together with the note that this message was handled.
//
// This is a draft: it writes no such note, and reads the chase before its turn has come.
func (k *Keeper) Tell(ctx context.Context, message string, r Round, n News, now time.Time) error {
	c, err := scan(k.pool.QueryRow(ctx, `
		SELECT `+columns+` FROM chases
		WHERE dispute = $1 AND round = $2`, r.Dispute, r.Number))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // we don't follow this round
	}
	if err != nil {
		return err
	}
	next, order := c.Hear(n, now)
	return pgx.BeginFunc(ctx, k.pool, func(tx pgx.Tx) error {
		return k.keep(ctx, tx, next, order)
	})
}
