package disputes

import "time"

// ErrNoEvidence refuses an outcome while we still wait for the merchant. There is
// nothing to decide yet.
var ErrNoEvidence = &Error{Kind: KindRefused, Code: "no_evidence", Text: "the merchant has not sent evidence, so there is no outcome yet"}

// ErrAlreadyDecided refuses whatever comes after the outcome.
var ErrAlreadyDecided = &Error{Kind: KindRefused, Code: "already_decided", Text: "this dispute was already won or lost"}

// Win records that the merchant keeps the money. A refusal changes nothing.
func (d *Dispute) Win(now time.Time) error { return d.decide(Won, now) }

// Lose records that the cardholder keeps it. A refusal changes nothing.
func (d *Dispute) Lose(now time.Time) error { return d.decide(Lost, now) }

// Withdraw records that the cardholder took the dispute back. For the merchant that
// is a win, also when no evidence was ever sent.
func (d *Dispute) Withdraw(now time.Time) error {
	if err := d.mustBe(NeedsEvidence, EvidenceSent); err != nil {
		return err
	}
	d.status = Won
	d.closedAt = now.UTC()
	return nil
}

// decide can be told any status, so only Win and Lose may call it.
func (d *Dispute) decide(outcome Status, now time.Time) error {
	if err := d.mustBe(EvidenceSent); err != nil {
		return err
	}
	d.status = outcome
	d.closedAt = now.UTC()
	return nil
}
