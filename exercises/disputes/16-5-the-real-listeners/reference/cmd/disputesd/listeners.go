package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"meridian/internal/disputes"
	"meridian/internal/failure"
	"meridian/internal/messaging"
	"meridian/internal/messaging/contracts"
	"meridian/internal/money"
	"meridian/internal/network"
	"meridian/internal/notify"
)

// registerListeners connects Meridian's notify and network listeners to the router.
func registerListeners(router *messaging.Router, letters *notify.Letters, bridge *networkBridge, networkPace time.Duration) {
	router.Listen("notify",
		messaging.On(func(ctx context.Context, e contracts.DisputeOpened) error {
			amt, err := money.New(e.AmountCents, e.Currency)
			if err != nil {
				return messaging.Permanent(fmt.Errorf("mail %s: %w", e.DisputeID, err))
			}
			err = letters.RoundOpened(ctx, notify.Round{
				Dispute: e.DisputeID, Merchant: e.MerchantID, Number: 1,
				Amount: amt, Reason: e.Reason, AnswerBy: e.EvidenceDueAt,
			})
			if err != nil {
				return classifyNotify(fmt.Errorf("mail %s: %w", e.DisputeID, err))
			}
			return nil
		}),
		messaging.On(func(ctx context.Context, e contracts.SecondRoundOpened) error {
			amt, err := money.New(e.AmountCents, e.Currency)
			if err != nil {
				return messaging.Permanent(fmt.Errorf("mail %s: %w", e.DisputeID, err))
			}
			err = letters.RoundOpened(ctx, notify.Round{
				Dispute: e.DisputeID, Merchant: e.MerchantID, Number: 2,
				Amount: amt, Reason: e.Reason, AnswerBy: e.EvidenceDueAt,
			})
			if err != nil {
				return classifyNotify(fmt.Errorf("mail %s: %w", e.DisputeID, err))
			}
			return nil
		}),
		messaging.On(func(ctx context.Context, e contracts.DisputeDecided) error {
			amt, err := money.New(e.AmountCents, e.Currency)
			if err != nil {
				return messaging.Permanent(fmt.Errorf("mail %s: %w", e.DisputeID, err))
			}
			err = letters.Decided(ctx, notify.Outcome{
				Dispute: e.DisputeID, Merchant: e.MerchantID, Amount: amt, Won: e.Won,
			})
			if err != nil {
				return classifyNotify(fmt.Errorf("mail %s: %w", e.DisputeID, err))
			}
			return nil
		}),
	)

	if bridge != nil {
		// Space outbound calls to the card network when a partner rate limit is configured.
		pace := messaging.Throttle(networkPace)(func(ctx context.Context, m messaging.Message) error {
			return classifyNetwork(bridge.passEvidenceOn(ctx, disputes.ID(m.Data)))
		})
		router.Listen("network",
			messaging.Do(func(ctx context.Context, c contracts.PassEvidenceOn) error {
				return pace(ctx, messaging.Message{Data: []byte(c.DisputeID)})
			}),
		)
	}
}

// classifyNotify maps a notify failure to its messaging class.
// Invalid, forbidden and refused errors are permanent; broken/conflict/unmarked errors stay temporary.
func classifyNotify(err error) error {
	if err == nil {
		return nil
	}
	switch failure.KindOf(err) {
	case failure.KindInvalid, failure.KindForbidden, failure.KindRefused:
		return messaging.Permanent(err)
	default:
		return err
	}
}

// classifyNetwork maps a network pass-on failure to its messaging class.
// network.TryAgain(err) and disputes.ErrNotFound stay temporary; unreadable answers and
// invalid/forbidden/refused errors (including ErrTooLate, ErrRefused, ErrNoEvidence) are permanent.
func classifyNetwork(err error) error {
	if err == nil {
		return nil
	}
	if network.TryAgain(err) || errors.Is(err, disputes.ErrNotFound) {
		return err
	}
	if errors.Is(err, network.ErrUnreadable) {
		return messaging.Permanent(err)
	}
	switch failure.KindOf(err) {
	case failure.KindInvalid, failure.KindForbidden, failure.KindRefused:
		return messaging.Permanent(err)
	default:
		return err
	}
}
