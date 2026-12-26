package disputes

import (
	"errors"
	"time"
)

// ErrTooLate refuses evidence that arrives at the due moment or after it.
var ErrTooLate = errors.New("the time to send evidence is over")

// ErrAlreadySent refuses a second try. The first evidence stays as it is.
var ErrAlreadySent = errors.New("evidence was already sent for this dispute")

// SendEvidence records what the merchant sends to show that the payment was
// right. A refusal changes nothing.
func (d *Dispute) SendEvidence(text string, now time.Time) error {
	// TODO: this is a first draft. Which rules does it break?
	if now.After(d.EvidenceDueAt) {
		return ErrTooLate
	}
	d.Evidence = text
	return nil
}
