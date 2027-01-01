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
// Each route can be called twice with the same event, and in any order with the others.
// The board takes care of that.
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
		messaging.On(func(ctx context.Context, e contracts.SecondRoundOpened) error {
			err := b.RoundOpened(ctx, edition, board.Round{
				Dispute: e.DisputeID, Merchant: e.MerchantID, AmountCents: e.AmountCents, Currency: e.Currency,
				Number: 2, DueAt: e.EvidenceDueAt,
			})
			if err != nil {
				return err
			}
			return b.StatusChanged(ctx, edition, board.Status{
				Dispute: e.DisputeID, Name: "needs_evidence", At: messaging.MessageTime(ctx), Version: e.Version,
			})
		}),
		messaging.On(func(ctx context.Context, e contracts.EvidenceSent) error {
			return b.StatusChanged(ctx, edition, board.Status{
				Dispute: e.DisputeID, Name: "evidence_sent", At: messaging.MessageTime(ctx), Version: e.Version,
			})
		}),
		messaging.On(func(ctx context.Context, e contracts.DisputeAccepted) error {
			return b.StatusChanged(ctx, edition, board.Status{
				Dispute: e.DisputeID, Name: "accepted", At: messaging.MessageTime(ctx), Version: e.Version,
			})
		}),
		messaging.On(func(ctx context.Context, e contracts.DisputeDecided) error {
			name := "lost"
			if e.Won {
				name = "won"
			}
			return b.StatusChanged(ctx, edition, board.Status{
				Dispute: e.DisputeID, Name: name, At: messaging.MessageTime(ctx), Version: e.Version,
			})
		}),
		messaging.On(func(ctx context.Context, e contracts.MoneyMoved) error {
			return b.MoneyMoved(ctx, edition, board.Money{
				Dispute: e.DisputeID, HeldCents: e.HeldCents, EarlyCents: e.EarlyCents, Entry: e.Entry,
			})
		}),
		messaging.On(func(ctx context.Context, e contracts.EvidencePassedOn) error {
			return b.PassedOn(ctx, edition, e.DisputeID, e.Round)
		}),
	}
}
