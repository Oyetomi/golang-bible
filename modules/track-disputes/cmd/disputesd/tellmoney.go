package main

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/disputes"
	"meridian/internal/disputes/pgstore"
	"meridian/internal/ledger"
	"meridian/internal/messaging"
	"meridian/internal/messaging/contracts"
	"meridian/internal/outbox"
)

// bookAndTell books what a change means for the money, and writes the news about it into the
// outbox. It's a hook of the store: the change, its money and all its news, or nothing.
func bookAndTell(now func() time.Time) pgstore.Hook {
	return func(ctx context.Context, tx pgx.Tx, before, after disputes.Dispute) error {
		id := string(after.ID())
		was, err := ledger.StandingOf(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := book(ctx, tx, before, after); err != nil {
			return err
		}
		is, err := ledger.StandingOf(ctx, tx, id)
		if err != nil || is.LastEntry == was.LastEntry {
			return err // when there's no error, nothing was booked
		}
		m, err := messaging.NewEvent(ctx, contracts.MoneyMoved{
			DisputeID: id, HeldCents: is.Held, EarlyCents: is.Early, Currency: is.Currency, Entry: is.LastEntry,
		}, now())
		if err != nil {
			return err
		}
		return outbox.Write(ctx, tx, id, m)
	}
}

// tellPassedOn returns a function that writes into the outbox that the card network has
// the evidence for this round.
func tellPassedOn(pool *pgxpool.Pool, now func() time.Time) func(context.Context, disputes.Dispute) error {
	return func(ctx context.Context, d disputes.Dispute) error {
		m, err := messaging.NewEvent(ctx, contracts.EvidencePassedOn{DisputeID: string(d.ID()), Round: d.Round()}, now())
		if err != nil {
			return err
		}
		return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error { return outbox.Write(ctx, tx, string(d.ID()), m) })
	}
}
