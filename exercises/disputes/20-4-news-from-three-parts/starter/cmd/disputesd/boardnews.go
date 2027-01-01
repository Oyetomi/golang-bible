package main

import (
	"context"

	"meridian/internal/board"
	"meridian/internal/messaging"
	"meridian/internal/messaging/contracts"
)

// boardRoutes says what each piece of news means for one edition of the board. The words
// of the events end here: the board has its own.
//
// TODO: five more events tell something that belongs on the board. The draft knows only
// the first one.
func boardRoutes(b *board.Board, edition int) []messaging.Route {
	return []messaging.Route{
		messaging.On(func(ctx context.Context, e contracts.DisputeOpened) error {
			err := b.RoundOpened(ctx, edition, board.Round{
				Dispute: e.DisputeID, Merchant: e.MerchantID, AmountCents: e.AmountCents, Currency: e.Currency,
				Number: 1, DueAt: e.EvidenceDueAt,
			})
			if err != nil {
				return err
			}
			// If the program stops here, the event comes again, and the first part of it
			// changes nothing any more.
			return b.StatusChanged(ctx, edition, board.Status{
				Dispute: e.DisputeID, Name: "needs_evidence", At: messaging.MessageTime(ctx), Version: e.Version,
			})
		}),
	}
}
