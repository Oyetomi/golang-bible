package main

import (
	"context"

	"meridian/internal/disputes"
	"meridian/internal/notify"
)

// mustAnswer says whether the merchant still has to send evidence for this round of a
// dispute. It asks the dispute itself. An event only knows how things were when it was
// written, and that can be a day ago.
func mustAnswer(ctx context.Context, service *disputes.Service, id string, round int) (bool, error) {
	d, err := service.Get(ctx, disputes.Caller{Staff: true}, disputes.ID(id))
	if err != nil {
		return false, err // also when there's no such dispute: perhaps the news was faster
	}
	return d.Status() == disputes.NeedsEvidence && d.Round() == round, nil
}

// askForEvidence sends the letter that asks a merchant for evidence, but only if that's
// still true. Once is around it, so that the merchant isn't asked twice.
func askForEvidence(ctx context.Context, service *disputes.Service, letters *notify.Letters, once doOnce, r notify.Round) error {
	return once(ctx, func(ctx context.Context) error {
		// Right before the letter, and again with every try. In between, the merchant
		// may have answered.
		still, err := mustAnswer(ctx, service, r.Dispute, r.Number)
		if err != nil || !still {
			return err
		}
		return letters.RoundOpened(ctx, r)
	})
}
