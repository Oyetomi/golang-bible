package main

import (
	"context"
	"log/slog"
	"time"

	"meridian/internal/chase"
	"meridian/internal/disputes"
	"meridian/internal/messaging"
	"meridian/internal/messaging/contracts"
	"meridian/internal/notify"
)

// registerChase connects the chase to the news, and its orders to the parts that carry
// them out.
func registerChase(router *messaging.Router, keeper *chase.Keeper, service *disputes.Service, letters *notify.Letters, once doOnce, now func() time.Time, log *slog.Logger) {
	if keeper == nil {
		return
	}
	open := func(ctx context.Context, r chase.Round, merchant string, due, answerBy time.Time) error {
		return keeper.Open(ctx, messaging.MessageID(ctx), chase.Start(r, merchant, due, answerBy, now()))
	}
	tell := func(ctx context.Context, dispute string, round int, n chase.News) error {
		// News from before there was a round in it can only be about the first one, or
		// about a round that we never followed.
		r := chase.Round{Dispute: dispute, Number: max(round, 1)}
		return keeper.Tell(ctx, messaging.MessageID(ctx), r, n, now())
	}
	router.Listen("chase",
		messaging.On(func(ctx context.Context, e contracts.DisputeOpened) error {
			return open(ctx, chase.Round{Dispute: e.DisputeID, Number: 1}, e.MerchantID, e.EvidenceDueAt, e.AnswerBy)
		}),
		messaging.On(func(ctx context.Context, e contracts.SecondRoundOpened) error {
			return open(ctx, chase.Round{Dispute: e.DisputeID, Number: 2}, e.MerchantID, e.EvidenceDueAt, e.AnswerBy)
		}),
		messaging.On(func(ctx context.Context, e contracts.EvidenceSent) error {
			return tell(ctx, e.DisputeID, e.Round, chase.Answered)
		}),
		messaging.On(func(ctx context.Context, e contracts.EvidencePassedOn) error {
			return tell(ctx, e.DisputeID, e.Round, chase.PassedOn)
		}),
		messaging.On(func(ctx context.Context, e contracts.DisputeDecided) error {
			return tell(ctx, e.DisputeID, e.Round, chase.Ended)
		}),
		messaging.On(func(ctx context.Context, e contracts.DisputeAccepted) error {
			return tell(ctx, e.DisputeID, e.Round, chase.Ended)
		}),
		messaging.On(func(ctx context.Context, e contracts.DisputeExpired) error {
			return tell(ctx, e.DisputeID, e.Round, chase.Ended)
		}),
	)
	router.Listen("disputes", messaging.Do(func(ctx context.Context, c contracts.CloseRound) error {
		return closeRound(ctx, service, c)
	}))
	router.Listen("notify-orders",
		messaging.Do(func(ctx context.Context, c contracts.RemindMerchant) error {
			return classifyNotify(remind(ctx, service, letters, once, c))
		}),
		messaging.Do(func(_ context.Context, c contracts.TellStaff) error {
			log.Error("a person has to look at this round", "dispute", c.DisputeID, "round", c.Round)
			return nil
		}),
	)
}

// remind sends the second letter, if the merchant still hasn't answered.
func remind(ctx context.Context, service *disputes.Service, letters *notify.Letters, once doOnce, c contracts.RemindMerchant) error {
	return once(ctx, func(ctx context.Context) error {
		still, err := mustAnswer(ctx, service, c.DisputeID, c.Round)
		if err != nil || !still {
			return err
		}
		d, err := service.Get(ctx, disputes.Caller{Staff: true}, disputes.ID(c.DisputeID))
		if err != nil {
			return err
		}
		return letters.Reminder(ctx, notify.Round{
			Dispute: c.DisputeID, Merchant: string(d.MerchantID()), Number: c.Round,
			Amount: d.Amount(), Reason: d.Reason(), AnswerBy: d.EvidenceDueAt(),
		})
	})
}
