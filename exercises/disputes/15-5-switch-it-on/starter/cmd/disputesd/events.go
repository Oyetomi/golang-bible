package main

import (
	"context"
	"log/slog"
	"time"

	"meridian/internal/disputes"
	"meridian/internal/messaging"
)

// publishTimeout bounds how long publishing an event after a save may wait.
const publishTimeout = 5 * time.Second

// publishing wraps a disputes.Store and publishes DisputeOpened and EvidenceSent
// after the store has returned nil.
//
// There is a deliberate gap here: if this program dies between the database commit
// and Publish, the event is lost. Chapter 17's outbox closes that gap.
type publishing struct {
	disputes.Store
	pub messaging.Publisher
	now func() time.Time
	log *slog.Logger
}

func (p publishing) Add(ctx context.Context, d disputes.Dispute) (disputes.Dispute, error) {
	kept, err := p.Store.Add(ctx, d)
	if err != nil {
		return kept, err
	}
	// TODO: build contracts.DisputeOpened from kept's accessors, wrap with messaging.NewEvent, and publish.
	return kept, nil
}

func (p publishing) Update(ctx context.Context, caller disputes.Caller, id disputes.ID, change func(*disputes.Dispute) error) (disputes.Dispute, error) {
	kept, err := p.Store.Update(ctx, caller, id, change)
	if err != nil {
		return kept, err
	}
	// TODO: when Update transitions a dispute into disputes.EvidenceSent, publish contracts.EvidenceSent (ids only).
	return kept, nil
}
