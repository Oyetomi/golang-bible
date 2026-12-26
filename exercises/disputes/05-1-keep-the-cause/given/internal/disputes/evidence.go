package disputes

import (
	"strings"
	"time"
)

// ErrTooLate refuses evidence that arrives at the due moment or after it.
var ErrTooLate = &Error{Kind: KindRefused, Code: "too_late", Text: "the time to send evidence is over"}

// ErrAlreadySent refuses a second try. The first evidence stays as it is.
var ErrAlreadySent = &Error{Kind: KindRefused, Code: "already_sent", Text: "evidence was already sent for this dispute"}

// SendEvidence records what the merchant sends to show that the payment was
// right. A refusal changes nothing.
func (d *Dispute) SendEvidence(text string, now time.Time) error {
	// This check comes first. A merchant whose evidence did arrive shouldn't be
	// told that it is too late.
	if d.Status == EvidenceSent {
		return ErrAlreadySent
	}
	if d.Status == Accepted {
		return ErrAlreadyAccepted
	}
	// "Not before" includes the due moment itself. After would let it through.
	if !now.Before(d.EvidenceDueAt) {
		return ErrTooLate
	}
	if strings.TrimSpace(text) == "" {
		return invalid(FieldError{Field: "text", Message: "is missing"})
	}
	d.Evidence = text
	d.Status = EvidenceSent
	return nil
}
