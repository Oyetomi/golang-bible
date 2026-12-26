// Package disputes holds Meridian's rules for card disputes. It knows nothing
// about the web or about storage.
package disputes

import (
	"fmt"
	"strings"
	"time"
)

// EvidenceWindow is how long a merchant has to send evidence. This is
// Meridian's own rule. The card network gives Meridian longer, so there is time
// to pass the evidence on.
const EvidenceWindow = 7 * 24 * time.Hour

// Status says where a dispute stands.
type Status string

const (
	NeedsEvidence Status = "needs_evidence" // we wait for the merchant
	EvidenceSent  Status = "evidence_sent"  // the merchant has answered
	Accepted      Status = "accepted"       // the merchant gave up; this is an end
)

// A Dispute is one cardholder's objection to one payment.
//
// It is the rules' own view. Callers of the API see package api's Dispute, and
// httpapi translates between the two. An amount is a bare number next to a bare
// text; chapter 8 gives money a type of its own.
type Dispute struct {
	ID            string // empty until the store gives it one
	MerchantID    string
	PaymentID     string
	AmountCents   int64
	Currency      string
	Reason        string
	Status        Status
	OpenedAt      time.Time
	EvidenceDueAt time.Time
	Evidence      string    // empty until it is sent
	ClosedAt      time.Time // zero while the dispute is open
	Version       int64     // the store counts: 1 for a new dispute, one more with each change
}

// Details is what Meridian must know to open a dispute.
type Details struct {
	MerchantID  string
	PaymentID   string
	AmountCents int64
	Currency    string
	Reason      string
}

// A FieldError says what is wrong with one field. Field is the name that the
// caller used, such as "amount_cents". So the rules do know the names in the
// contract, as plain text that no compiler checks.
type FieldError struct {
	Field   string
	Message string
}

// A ValidationError lists every field that breaks a rule.
type ValidationError struct{ Fields []FieldError }

func (e *ValidationError) Error() string {
	parts := make([]string, len(e.Fields))
	for i, f := range e.Fields {
		parts[i] = fmt.Sprintf("%s %s", f.Field, f.Message)
	}
	return strings.Join(parts, ", ")
}

// Open starts a dispute that waits for the merchant's evidence. When details
// break a rule, it returns a *ValidationError that names every problem.
func Open(in Details, now time.Time) (Dispute, error) {
	var bad []FieldError
	for _, f := range []struct{ name, value string }{
		{"merchant_id", in.MerchantID},
		{"payment_id", in.PaymentID},
		{"currency", in.Currency},
		{"reason", in.Reason},
	} {
		if strings.TrimSpace(f.value) == "" {
			bad = append(bad, FieldError{Field: f.name, Message: "is missing"})
		}
	}
	if in.AmountCents <= 0 {
		bad = append(bad, FieldError{Field: "amount_cents", Message: "must be above zero"})
	}
	if len(bad) > 0 {
		return Dispute{}, &ValidationError{Fields: bad}
	}

	opened := now.UTC() // one time zone, so a moment reads the same in every office
	return Dispute{
		MerchantID:    in.MerchantID,
		PaymentID:     in.PaymentID,
		AmountCents:   in.AmountCents,
		Currency:      in.Currency,
		Reason:        in.Reason,
		Status:        NeedsEvidence,
		OpenedAt:      opened,
		EvidenceDueAt: opened.Add(EvidenceWindow),
	}, nil
}
