package disputes

import "time"

// ErrAlreadyAccepted refuses whatever comes after the merchant gave up.
var ErrAlreadyAccepted = &Error{Kind: KindRefused, Code: "already_accepted", Text: "the merchant has already given up this dispute"}

// Accept ends the dispute, because the merchant gives up. The cardholder keeps the
// money. It also works after the due moment: whoever gives up is never too late.
// A refusal changes nothing.
func (d *Dispute) Accept(now time.Time) error {
	switch d.Status {
	case EvidenceSent:
		return ErrAlreadySent
	case Accepted:
		return ErrAlreadyAccepted
	}
	d.Status = Accepted
	d.ClosedAt = now.UTC()
	return nil
}
