package main

import (
	"context"
	"log/slog"
	"time"

	"meridian/internal/disputes"
	"meridian/internal/messaging"
	"meridian/internal/messaging/contracts"
)

// publishTimeout bounds how long publishing a message after a save may wait.
const publishTimeout = 5 * time.Second

// publishing wraps a disputes.Store and publishes domain events (and network
// commands) after the store has returned nil.
//
// There is a deliberate gap here: if this program dies between the database commit
// and Publish, the message is lost. Chapter 17's outbox closes that gap.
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
	p.publishEvent(ctx, contracts.DisputeOpened{
		DisputeID:     string(kept.ID()),
		MerchantID:    string(kept.MerchantID()),
		PaymentID:     string(kept.PaymentID()),
		AmountCents:   kept.Amount().Minor(),
		Currency:      kept.Amount().Currency(),
		Reason:        kept.Reason(),
		EvidenceDueAt: kept.EvidenceDueAt(),
	}, kept.OpenedAt())
	return kept, nil
}

func (p publishing) Update(ctx context.Context, caller disputes.Caller, id disputes.ID, change func(*disputes.Dispute) error) (disputes.Dispute, error) {
	var before disputes.Dispute
	kept, err := p.Store.Update(ctx, caller, id, func(d *disputes.Dispute) error {
		before = *d
		return change(d)
	})
	if err != nil {
		return kept, err
	}
	at := p.now()
	if before.Round() != kept.Round() {
		p.publishEvent(ctx, contracts.SecondRoundOpened{
			DisputeID:     string(kept.ID()),
			MerchantID:    string(kept.MerchantID()),
			AmountCents:   kept.Amount().Minor(),
			Currency:      kept.Amount().Currency(),
			Reason:        kept.Reason(),
			EvidenceDueAt: kept.EvidenceDueAt(),
		}, at)
	}
	if before.Status() != kept.Status() {
		switch kept.Status() {
		case disputes.EvidenceSent:
			p.publishEvent(ctx, contracts.EvidenceSent{
				DisputeID:  string(kept.ID()),
				MerchantID: string(kept.MerchantID()),
			}, at)
			if kept.CaseRef() != "" {
				p.publishCommand(ctx, contracts.PassEvidenceOn{
					DisputeID: string(kept.ID()),
				}, at)
			}
		case disputes.Won, disputes.Lost:
			p.publishEvent(ctx, contracts.DisputeDecided{
				DisputeID:   string(kept.ID()),
				MerchantID:  string(kept.MerchantID()),
				AmountCents: kept.Amount().Minor(),
				Currency:    kept.Amount().Currency(),
				Won:         kept.Status() == disputes.Won,
			}, at)
		}
	}
	return kept, nil
}

func (p publishing) publishEvent(ctx context.Context, ev messaging.Event, at time.Time) {
	msg, err := messaging.NewEvent(ctx, ev, at)
	if err != nil {
		p.log.Error("could not build event", "event", ev.EventName(), "err", err)
		return
	}
	p.send(ctx, msg)
}

func (p publishing) publishCommand(ctx context.Context, cmd messaging.Command, at time.Time) {
	msg, err := messaging.NewCommand(ctx, cmd, at)
	if err != nil {
		p.log.Error("could not build command", "command", cmd.CommandName(), "err", err)
		return
	}
	p.send(ctx, msg)
}

func (p publishing) send(ctx context.Context, msg messaging.Message) {
	// The change is already saved, so keep the correlation thread even if the HTTP client hangs up.
	pubCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), publishTimeout)
	defer cancel()
	if err := p.pub.Publish(pubCtx, msg); err != nil {
		p.log.Error("message wasn't published", "subject", msg.Subject, "id", msg.ID, "err", err)
	}
}
