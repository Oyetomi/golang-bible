package chase

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"meridian/internal/inbox"
)

// listener is our name in the inbox.
const listener = "chase"

// Open begins to follow a round. Message is the id of the message that told us, so the
// same one changes nothing when it comes again.
func (k *Keeper) Open(ctx context.Context, message string, c Chase) error {
	return inbox.Once(ctx, k.pool, listener, message, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO chases (`+columns+`, wake_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			ON CONFLICT DO NOTHING`,
			c.Dispute, c.Number, c.Merchant, c.DueAt, c.AnswerBy, c.State, c.Since, orNull(c.WakeAt()))
		return err
	})
}

// Tell passes on news about a round. What changes, and what has to be done now, is kept
// together with the note that this message was handled.
func (k *Keeper) Tell(ctx context.Context, message string, r Round, n News, now time.Time) error {
	return inbox.Once(ctx, k.pool, listener, message, func(tx pgx.Tx) error {
		c, err := scan(tx.QueryRow(ctx, `
			SELECT `+columns+` FROM chases
			WHERE dispute = $1 AND round = $2
			FOR UPDATE`, r.Dispute, r.Number))
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrUnknown
		}
		if err != nil {
			return err
		}
		next, order := c.Hear(n, now)
		return k.keep(ctx, tx, next, order)
	})
}
