package main

import (
	"context"

	"meridian/internal/messaging"
	"meridian/internal/messaging/contracts"
	"meridian/internal/public"
)

// registerPublic tells programs outside of Meridian's disputes what they may know. It
// listens to our own events, as any other part does, and says them again in the words that
// we've promised.
func registerPublic(router *messaging.Router, pub messaging.Publisher) {
	opened := func(ctx context.Context, e public.DisputeOpenedV1) error {
		// The first form leaves until nobody reads it any more. See chapter 19.
		return tellOutside(ctx, pub, e, public.Lift(e))
	}
	router.Listen("public",
		messaging.On(func(ctx context.Context, e contracts.DisputeOpened) error {
			return opened(ctx, public.Opened(e))
		}),
		messaging.On(func(ctx context.Context, e contracts.SecondRoundOpened) error {
			return opened(ctx, public.OpenedAgain(e))
		}),
		messaging.On(func(ctx context.Context, e contracts.DisputeDecided) error {
			return tellOutside(ctx, pub, public.Decided(e))
		}),
		messaging.On(func(ctx context.Context, e contracts.DisputeAccepted) error {
			return tellOutside(ctx, pub, public.Accepted(e))
		}),
		messaging.On(func(ctx context.Context, e contracts.DisputeExpired) error {
			return tellOutside(ctx, pub, public.Expired(e))
		}),
	)
}
