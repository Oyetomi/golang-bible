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
)

// A Dispute is one cardholder's objection to one payment.
//
// It is plain on purpose. The API shows a dispute exactly as the rules see it,
// so the JSON names are here; chapter 2 separates the two. An amount is a bare
// number next to a bare text; chapter 8 gives money a type of its own.
type Dispute struct {
	ID            string    `json:"id"` // empty until the store gives it one
	MerchantID    string    `json:"merchant_id"`
	PaymentID     string    `json:"payment_id"`
	AmountCents   int64     `json:"amount_cents"`
	Currency      string    `json:"currency"`
	Reason        string    `json:"reason"`
	Status        Status    `json:"status"`
	OpenedAt      time.Time `json:"opened_at"`
	EvidenceDueAt time.Time `json:"evidence_due_at"`
	Evidence      string    `json:"evidence,omitempty"` // empty until it is sent
}

// Details is what Meridian must know to open a dispute.
type Details struct {
	MerchantID  string `json:"merchant_id"`
	PaymentID   string `json:"payment_id"`
	AmountCents int64  `json:"amount_cents"`
	Currency    string `json:"currency"`
	Reason      string `json:"reason"`
}

// A FieldError says what is wrong with one field. Field is the name that the
// caller used, such as "amount_cents".
type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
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
