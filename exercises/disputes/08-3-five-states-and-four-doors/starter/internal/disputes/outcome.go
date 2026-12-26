package disputes

import "time"

// ErrNoEvidence refuses an outcome while we still wait for the merchant. There is
// nothing to decide yet.
var ErrNoEvidence = &Error{Kind: KindRefused, Code: "no_evidence", Text: "the merchant has not sent evidence, so there is no outcome yet"}

// ErrAlreadyDecided refuses whatever comes after the outcome.
var ErrAlreadyDecided = &Error{Kind: KindRefused, Code: "already_decided", Text: "this dispute was already won or lost"}

// Win records that the merchant keeps the money. A refusal changes nothing.
func (d *Dispute) Win(now time.Time) error {
	// TODO: only a dispute with evidence can be won. Say why not for every other one.
	d.status = Won
	return nil
}

// Lose records that the cardholder keeps it. A refusal changes nothing.
func (d *Dispute) Lose(now time.Time) error {
	// TODO: the same, the other way round.
	d.status = Lost
	return nil
}
