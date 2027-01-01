package main

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"meridian/internal/disputes"
	"meridian/internal/messaging"
	"meridian/internal/messaging/contracts"
)

// news returns the messages that a change of a dispute means for the others, in their
// order. Before is the empty dispute when this one is new.
func news(ctx context.Context, before, after disputes.Dispute, at time.Time) (messages []messaging.Message, err error) {
	tell := func(e messaging.Event, at time.Time) {
		m, failed := messaging.NewEvent(ctx, e, at)
		messages, err = append(messages, m), errors.Join(err, failed)
	}
	ask := func(c messaging.Command) {
		m, failed := messaging.NewCommand(ctx, c, at)
		messages, err = append(messages, m), errors.Join(err, failed)
	}
	id, merchant, amount := string(after.ID()), string(after.MerchantID()), after.Amount()
	version := after.Version()

	if before.ID() == "" {
		tell(contracts.DisputeOpened{
			DisputeID: id, MerchantID: merchant, PaymentID: string(after.PaymentID()),
			AmountCents: amount.Minor(), Currency: amount.Currency(),
			Reason: after.Reason(), EvidenceDueAt: after.EvidenceDueAt(), Version: version,
		}, after.OpenedAt())
		return messages, err
	}
	if before.Round() != after.Round() {
		tell(contracts.SecondRoundOpened{
			DisputeID: id, MerchantID: merchant,
			AmountCents: amount.Minor(), Currency: amount.Currency(),
			Reason: after.Reason(), EvidenceDueAt: after.EvidenceDueAt(), Version: version,
		}, at)
	}
	if before.Status() != after.Status() {
		switch after.Status() {
		case disputes.EvidenceSent:
			tell(contracts.EvidenceSent{DisputeID: id, MerchantID: merchant, Round: after.Round(), Version: version}, at)
			if after.CaseRef() != "" {
				ask(contracts.PassEvidenceOn{DisputeID: id})
			}
		case disputes.Accepted:
			tell(contracts.DisputeAccepted{
				DisputeID: id, MerchantID: merchant,
				AmountCents: amount.Minor(), Currency: amount.Currency(),
				Round: after.Round(), Version: version,
			}, at)
		case disputes.Won, disputes.Lost:
			tell(contracts.DisputeDecided{
				DisputeID: id, MerchantID: merchant,
				AmountCents: amount.Minor(), Currency: amount.Currency(),
				Round: after.Round(), Won: after.Status() == disputes.Won, Version: version,
			}, at)
		}
	}
	return messages, err
}

// publishTimeout bounds how long publishing after a save may wait.
const publishTimeout = 5 * time.Second

// publishing sends the news about a dispute after the store has saved it. It's for disputes
// in memory only. If the program dies between the two, the news is lost, but so are the
// disputes. With a database, writeNews does it.
type publishing struct {
	disputes.Store
	pub messaging.Publisher
	now func() time.Time
	log *slog.Logger
}

func (p publishing) Add(ctx context.Context, d disputes.Dispute) (disputes.Dispute, error) {
	kept, err := p.Store.Add(ctx, d)
	if err == nil {
		p.send(ctx, disputes.Dispute{}, kept)
	}
	return kept, err
}

func (p publishing) Update(ctx context.Context, caller disputes.Caller, id disputes.ID, change func(*disputes.Dispute) error) (disputes.Dispute, error) {
	var before disputes.Dispute
	kept, err := p.Store.Update(ctx, caller, id, func(d *disputes.Dispute) error {
		before = *d
		return change(d)
	})
	if err == nil {
		p.send(ctx, before, kept)
	}
	return kept, err
}

func (p publishing) send(ctx context.Context, before, after disputes.Dispute) {
	messages, err := news(ctx, before, after, p.now())
	if err != nil {
		p.log.Error("the news can't be written", "dispute", after.ID(), "err", err)
		return
	}
	// The change is saved, so its news leaves also when the caller has hung up.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), publishTimeout)
	defer cancel()
	for _, m := range messages {
		if err := p.pub.Publish(ctx, m); err != nil {
			p.log.Error("message wasn't published", "subject", m.Subject, "id", m.ID, "err", err)
		}
	}
}
