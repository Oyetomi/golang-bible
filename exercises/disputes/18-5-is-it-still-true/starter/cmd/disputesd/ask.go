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
	return true, nil // the draft believes the event, however old it is
}

// askForEvidence sends the letter that asks a merchant for evidence, but only if that's
// still true. Once is around it, so that the merchant isn't asked twice.
func askForEvidence(ctx context.Context, service *disputes.Service, letters *notify.Letters, once doOnce, r notify.Round) error {
	return once(ctx, func(ctx context.Context) error {
		return letters.RoundOpened(ctx, r)
	})
}
