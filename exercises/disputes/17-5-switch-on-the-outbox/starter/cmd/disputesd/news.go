package main

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/disputes"
	"meridian/internal/disputes/pgstore"
)

// writeNews writes the news about a dispute into the outbox. It's a hook of the store, as
// book is, so the change and its news are kept together, or neither is.
func writeNews(now func() time.Time) pgstore.Hook {
	return func(ctx context.Context, tx pgx.Tx, before, after disputes.Dispute) error {
		// The draft writes the news and then throws it away. Put each message into the
		// outbox, with the transaction that the store hands you.
		_, err := news(ctx, before, after, now())
		return err
	}
}

// sendOnce returns a function that does the work for the message in ctx, unless notify has
// done it before. Without a database there's nothing to remember it with, so it's done.
func sendOnce(pool *pgxpool.Pool, log *slog.Logger) doOnce {
	return func(ctx context.Context, work func(context.Context) error) error {
		// The draft forgets. When the broker delivers a message twice, the merchant gets
		// two letters.
		return work(ctx)
	}
}
