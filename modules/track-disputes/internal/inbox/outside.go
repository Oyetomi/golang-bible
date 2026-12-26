package inbox

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Outside is Once for work that isn't in our database, such as a mail. No transaction
// can hold the work and the note. So it notes that the work begins, does it, and notes
// that it's done.
//
// When the program dies in between, nobody knows whether the work was done. The next
// delivery calls work again, with unsure set, and work has to decide: look first, do it
// again with the same key, or ask a person.
func Outside(ctx context.Context, pool *pgxpool.Pool, listener, id string, work func(ctx context.Context, unsure bool) error) error {
	began, err := pool.Exec(ctx, `
		INSERT INTO inbox (listener, message_id) VALUES ($1, $2)
		ON CONFLICT DO NOTHING`, listener, id)
	if err != nil {
		return err
	}
	unsure := began.RowsAffected() == 0
	if unsure {
		var done bool
		if err := pool.QueryRow(ctx, `
			SELECT done_at IS NOT NULL FROM inbox
			WHERE listener = $1 AND message_id = $2`, listener, id).Scan(&done); err != nil || done {
			return err // when there's no error, it was done before
		}
	}
	if err := work(ctx, unsure); err != nil {
		return err
	}
	_, err = pool.Exec(ctx, `
		UPDATE inbox SET done_at = now()
		WHERE listener = $1 AND message_id = $2`, listener, id)
	return err
}
