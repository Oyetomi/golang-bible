package main

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"meridian/internal/disputes"
	"meridian/internal/network"
)

// passOnTimeout is how long passing merchant evidence on to the card network may wait.
const passOnTimeout = 10 * time.Second

// networkBridge connects package network (which knows nothing about disputes) to
// disputes.Service (which knows nothing about the card network).
type networkBridge struct {
	svc             *disputes.Service
	layer           *network.Layer
	records         network.Records
	now             func() time.Time
	log             *slog.Logger
	onMeridianFault func(context.Context, disputes.Dispute) error // nil until chapter 12 books the loss to Meridian
}

// hear turns one piece of translated news from the card network into a call on our
// disputes service. Returning an error leaves the notice in the network's mailbox so a
// person can look, or so the next poll can try again.
//
// This draft handles the happy path and misses the edge cases: rulebook date mismatches,
// repeated notices, withdrawn cases without evidence, accepted disputes that close as
// lost at the network, and Confirmed receipts after a lost PassOn answer.
func (b *networkBridge) hear(ctx context.Context, news network.News) error {
	switch n := news.(type) {
	case network.Opened:
		switch n.Round {
		case 1:
			_, err := b.svc.Open(ctx, disputes.Network, disputes.Details{
				MerchantID:  disputes.MerchantID(n.MerchantID),
				PaymentID:   disputes.PaymentID(n.PaymentID),
				CaseRef:     n.Case,
				AmountMinor: n.Amount.Minor(),
				Currency:    n.Amount.Currency(),
				Reason:      n.Reason,
				CaseAt:      n.At,
			})
			return err
		case 2:
			d, err := b.svc.GetByCaseRef(ctx, disputes.Network, n.Case)
			if err != nil {
				return err
			}
			_, err = b.svc.OpenSecondRound(ctx, disputes.Network, d.ID(), n.At)
			return err
		default:
			return fmt.Errorf("case %s: unexpected round %d", n.Case, n.Round)
		}

	case network.Confirmed:
		return nil

	case network.Decided:
		d, err := b.svc.GetByCaseRef(ctx, disputes.Network, n.Case)
		if err != nil {
			return err
		}
		outcome := disputes.Lost.String()
		if n.Won {
			outcome = disputes.Won.String()
		}
		_, err = b.svc.RecordOutcome(ctx, disputes.Network, d.ID(), outcome)
		return err

	case network.Withdrawn:
		d, err := b.svc.GetByCaseRef(ctx, disputes.Network, n.Case)
		if err != nil {
			return err
		}
		_, err = b.svc.RecordOutcome(ctx, disputes.Network, d.ID(), disputes.Won.String())
		return err

	default:
		return fmt.Errorf("unexpected news %T", news)
	}
}

// passEvidenceOn hands a dispute's merchant evidence to the card network.
//
// This draft forwards the call and forgets what to do when the network says RSP_LATE.
func (b *networkBridge) passEvidenceOn(ctx context.Context, id disputes.ID) error {
	d, err := b.svc.Get(ctx, disputes.Network, id)
	if err != nil {
		return err
	}
	if d.Status() == disputes.NeedsEvidence {
		return disputes.ErrNoEvidence
	}
	if d.Status() != disputes.EvidenceSent || d.CaseRef() == "" {
		return nil
	}
	_, err = b.layer.PassOn(ctx, network.Ref{Case: d.CaseRef(), Round: d.Round()}, d.Evidence())
	return err
}

// collectLoop polls the card network's mailbox until ctx ends, logging trouble and
// notices left behind for a person to inspect.
func (b *networkBridge) collectLoop(ctx context.Context, every time.Duration) {
	poll := func() {
		left, err := b.layer.Collect(ctx)
		if err != nil {
			if ctx.Err() == nil {
				b.log.Warn("card network poll failed", "err", err)
			}
			return
		}
		for _, item := range left {
			b.log.Warn("card network notice left in mailbox", "notice", item.ID, "err", item.Err)
		}
	}
	poll()
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			poll()
		}
	}
}

// passing is a store wrapper that hands merchant evidence on to the card network right
// after the dispute keeps it.
//
// The price: if the network is down or disputesd stops between the two, the evidence
// waits until we try again. Chapter 15's network.pass_evidence_on command and chapter
// 17's outbox close that gap.
type passing struct {
	disputes.Store
	bridge *networkBridge
	log    *slog.Logger
}

func (p passing) Update(ctx context.Context, caller disputes.Caller, id disputes.ID, change func(*disputes.Dispute) error) (disputes.Dispute, error) {
	var before disputes.Dispute
	kept, err := p.Store.Update(ctx, caller, id, func(d *disputes.Dispute) error {
		before = *d
		return change(d)
	})
	if err == nil && before.Status() != disputes.EvidenceSent && kept.Status() == disputes.EvidenceSent && kept.CaseRef() != "" {
		callCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), passOnTimeout)
		defer cancel()
		if perr := p.bridge.passEvidenceOn(callCtx, kept.ID()); perr != nil {
			p.log.Error("evidence wasn't passed on", "dispute", kept.ID(), "case", kept.CaseRef(), "err", perr)
		}
	}
	return kept, err
}
