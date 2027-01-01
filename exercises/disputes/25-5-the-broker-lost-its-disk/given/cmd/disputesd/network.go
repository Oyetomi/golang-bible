package main

import (
	"context"
	"errors"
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
	onPassedOn      func(context.Context, disputes.Dispute) error // tells the others that the network has the evidence
}

// hear turns one piece of translated news from the card network into a call on our
// disputes service. Returning an error leaves the notice in the network's mailbox so a
// person can look, or so the next poll can try again.
func (b *networkBridge) hear(ctx context.Context, news network.News) error {
	switch n := news.(type) {
	case network.Opened:
		return b.hearOpened(ctx, n)

	case network.Confirmed:
		// If PassOn's answer broke on the wire before Keep ran, REBUTTED still tells us
		// the network has the evidence so we don't send it a second time.
		return b.records.Keep(ctx, network.PassedOn{Ref: n.Ref, At: n.At})

	case network.Decided:
		return b.hearDecided(ctx, n)

	case network.Withdrawn:
		return b.hearWithdrawn(ctx, n)

	default:
		return fmt.Errorf("unexpected news %T", news)
	}
}

func (b *networkBridge) hearOpened(ctx context.Context, n network.Opened) error {
	switch n.Round {
	case 1:
		existing, err := b.svc.GetByCaseRef(ctx, disputes.Network, n.Case)
		if err == nil {
			if existing.Round() > 1 {
				return nil // repeated round-1 notice after round 2 has already opened
			}
			return checkAnswerBy(n.Case, 1, existing.AnswerBy(), n.AnswerBy)
		}
		if !errors.Is(err, disputes.ErrNotFound) {
			return err
		}
		details := disputes.Details{
			MerchantID:  disputes.MerchantID(n.MerchantID),
			PaymentID:   disputes.PaymentID(n.PaymentID),
			CaseRef:     n.Case,
			AmountMinor: n.Amount.Minor(),
			Currency:    n.Amount.Currency(),
			Reason:      n.Reason,
			CaseAt:      n.At,
		}
		// Check our rulebook against the network's answer date before saving anything.
		preview, err := disputes.Open(details, b.now())
		if err != nil {
			return err
		}
		if err := checkAnswerBy(n.Case, 1, preview.AnswerBy(), n.AnswerBy); err != nil {
			return err
		}
		_, err = b.svc.Open(ctx, disputes.Network, details)
		return err

	case 2:
		d, err := b.svc.GetByCaseRef(ctx, disputes.Network, n.Case)
		if err != nil {
			return err
		}
		if d.Round() == 2 && d.SecondAt().Equal(n.At.UTC().Truncate(time.Second)) {
			return checkAnswerBy(n.Case, 2, d.AnswerBy(), n.AnswerBy)
		}
		// Check round-2 eligibility and answer date on a copy before writing.
		preview := d
		if err := preview.OpenSecondRound(n.At, b.now()); err != nil {
			return err
		}
		if err := checkAnswerBy(n.Case, 2, preview.AnswerBy(), n.AnswerBy); err != nil {
			return err
		}
		_, err = b.svc.OpenSecondRound(ctx, disputes.Network, d.ID(), n.At)
		return err

	default:
		return fmt.Errorf("case %s: unexpected round %d", n.Case, n.Round)
	}
}

func (b *networkBridge) hearDecided(ctx context.Context, n network.Decided) error {
	d, err := b.svc.GetByCaseRef(ctx, disputes.Network, n.Case)
	if err != nil {
		return err
	}
	if n.Round < d.Round() {
		return nil // repeated decision from round 1 after round 2 opened
	}
	if n.Round > d.Round() {
		return fmt.Errorf("case %s: decision for round %d arrived while dispute %s is on round %d", n.Case, n.Round, d.ID(), d.Round())
	}
	if done, err := alreadySettled(d, n.Won); done || err != nil {
		return err
	}
	outcome := disputes.Lost.String()
	if n.Won {
		outcome = disputes.Won.String()
	}
	if _, err := b.svc.RecordOutcome(ctx, disputes.Network, d.ID(), outcome); err != nil {
		// Somebody may have decided, accepted or closed this dispute in between.
		if errors.Is(err, disputes.ErrAlreadyDecided) || errors.Is(err, disputes.ErrAlreadyAccepted) || errors.Is(err, disputes.ErrTooLate) {
			latest, rerr := b.svc.GetByCaseRef(ctx, disputes.Network, n.Case)
			if rerr != nil {
				return rerr
			}
			if done, serr := alreadySettled(latest, n.Won); done {
				return serr
			}
		}
		return err
	}
	return nil
}

func (b *networkBridge) hearWithdrawn(ctx context.Context, n network.Withdrawn) error {
	d, err := b.svc.GetByCaseRef(ctx, disputes.Network, n.Case)
	if err != nil {
		return err
	}
	if n.Round < d.Round() {
		return nil
	}
	if n.Round > d.Round() {
		return fmt.Errorf("case %s: withdrawal for round %d arrived while dispute %s is on round %d", n.Case, n.Round, d.ID(), d.Round())
	}
	if d.Status() == disputes.Won {
		return nil // repeated withdrawal for a dispute already won
	}
	if d.Status() == disputes.Lost || d.Status() == disputes.Accepted || d.Status() == disputes.Expired {
		return fmt.Errorf("case %s: network says withdrawn, but dispute %s is already %s", n.Case, d.ID(), d.Status())
	}
	if _, err := b.svc.Withdraw(ctx, disputes.Network, d.ID()); err != nil {
		if errors.Is(err, disputes.ErrAlreadyDecided) {
			latest, rerr := b.svc.GetByCaseRef(ctx, disputes.Network, n.Case)
			if rerr == nil && latest.Status() == disputes.Won {
				return nil
			}
		}
		return err
	}
	return nil
}

// alreadySettled handles a Decided notice for a dispute that has already ended.
// The same outcome again changes nothing; a network loss for a dispute the merchant
// already accepted changes nothing; any contradiction stays in the mailbox for a person.
func alreadySettled(d disputes.Dispute, won bool) (bool, error) {
	switch d.Status() {
	case disputes.Won:
		if won {
			return true, nil
		}
		return true, fmt.Errorf("case %s: network says lost, but dispute %s is already won", d.CaseRef(), d.ID())
	case disputes.Lost:
		if !won {
			return true, nil
		}
		return true, fmt.Errorf("case %s: network says won, but dispute %s is already lost", d.CaseRef(), d.ID())
	case disputes.Accepted:
		if !won {
			// The network has no word for accepted, so it closes with ISS after its date.
			return true, nil
		}
		return true, fmt.Errorf("case %s: network says won, but merchant already accepted dispute %s", d.CaseRef(), d.ID())
	case disputes.Expired:
		if !won {
			return true, nil // nobody answered, and the network says the same some days later
		}
		return true, fmt.Errorf("case %s: network says won, but dispute %s was closed without an answer", d.CaseRef(), d.ID())
	default:
		return false, nil
	}
}

func checkAnswerBy(caseRef string, round int, ours, theirs time.Time) error {
	if !ours.Equal(theirs) {
		return fmt.Errorf("case %s round %d: our rulebook says answer by %s, network says %s",
			caseRef, round, ours.UTC().Format(time.RFC3339), theirs.UTC().Format(time.RFC3339))
	}
	return nil
}

// passEvidenceOn hands a dispute's merchant evidence to the card network. When the
// network refuses with ErrTooLate, the miss is Meridian's fault: the dispute closes as
// lost, and onMeridianFault (wired to ledger.MeridianPays in chapter 12) makes sure
// Meridian absorbs the loss instead of the merchant.
func (b *networkBridge) passEvidenceOn(ctx context.Context, id disputes.ID) error {
	d, err := b.svc.Get(ctx, disputes.Network, id)
	if err != nil {
		return err
	}
	if d.Status() == disputes.NeedsEvidence {
		if d.Round() > 1 {
			// An order from the first round that comes once more. It was done long ago,
			// or the network wouldn't have opened the second one.
			return nil
		}
		return disputes.ErrNoEvidence
	}
	if d.Status() != disputes.EvidenceSent || d.CaseRef() == "" {
		return nil
	}
	_, err = b.layer.PassOn(ctx, network.Ref{Case: d.CaseRef(), Round: d.Round()}, d.Evidence())
	if err == nil {
		if b.onPassedOn != nil {
			// If this fails, the whole command comes again. The network counts the same
			// evidence once, and the news may come twice.
			return b.onPassedOn(ctx, d)
		}
		return nil
	}
	if errors.Is(err, network.ErrTooLate) {
		lost, lerr := b.svc.RecordOutcome(ctx, disputes.Network, d.ID(), disputes.Lost.String())
		if lerr != nil {
			if !errors.Is(lerr, disputes.ErrAlreadyDecided) {
				return lerr
			}
			lost, lerr = b.svc.Get(ctx, disputes.Network, d.ID())
			if lerr != nil {
				return lerr
			}
		}
		if b.onMeridianFault != nil {
			if ferr := b.onMeridianFault(ctx, lost); ferr != nil {
				return ferr
			}
		}
	}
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
