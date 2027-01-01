package main

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/disputes"
	"meridian/internal/disputes/pgstore"
	"meridian/internal/inbox"
	"meridian/internal/messaging"
	"meridian/internal/outbox"
)

// writeNews writes the news about a dispute into the outbox. It's a hook of the store, as
// book is, so the change and its news are kept together, or neither is.
func writeNews(now func() time.Time) pgstore.Hook {
	return func(ctx context.Context, tx pgx.Tx, before, after disputes.Dispute) error {
		messages, err := news(ctx, before, after, now())
		if err != nil {
			return err
		}
		for _, m := range messages {
			if err := outbox.Write(ctx, tx, string(after.ID()), m); err != nil {
				return err
			}
		}
		return nil
	}
}

// sendOnce returns a function that does the work for the message in ctx, unless notify has
// done it before. Without a database there's nothing to remember it with, so it's done.
//
// When the program died in the middle, nobody knows whether the mail has left. Then it's
// sent again: a second mail is a nuisance, and a missing one can cost the merchant money.
func sendOnce(pool *pgxpool.Pool, log *slog.Logger) doOnce {
	return func(ctx context.Context, work func(context.Context) error) error {
		if pool == nil {
			return work(ctx)
		}
		id := messaging.MessageID(ctx)
		return inbox.Outside(ctx, pool, "notify", id, func(ctx context.Context, unsure bool) error {
			if unsure {
				log.Info("this letter may have left before, and is sent again", "id", id)
			}
			return work(ctx)
		})
	}
}
