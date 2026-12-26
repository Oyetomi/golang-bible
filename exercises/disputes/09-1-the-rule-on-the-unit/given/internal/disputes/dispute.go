// Package disputes holds Meridian's rules for card disputes. It knows nothing
// about the web or about storage.
package disputes

import (
	"strings"
	"time"

	"meridian/internal/money"
)

// EvidenceWindow is how long a merchant has to send evidence. This is
// Meridian's own rule. The card network gives Meridian longer, so there is time
// to pass the evidence on.
const EvidenceWindow = 7 * 24 * time.Hour

// Each id is a type of its own, so the compiler notices when somebody hands over the
// wrong one. The type says what an id is for. It doesn't say that it exists.
type (
	ID         string // one dispute, such as D-17
	MerchantID string // one merchant, such as M-4
	PaymentID  string // one card payment, such as P-88
)

// A Dispute is one cardholder's objection to one payment.
//
// Every Dispute but the empty one is valid, because there are only two ways to get
// one: Open starts it, and Restore is for the stores. After that, only the methods
// with a *Dispute change it, and each of them asks the rules first.
//
// Two copies with the same id are the same dispute, even when one of them is older.
//
// The early credits belong to it. The two are read, changed and kept as one, because
// one rule needs both of them.
type Dispute struct {
	id            ID // empty until the store gives it one
	merchantID    MerchantID
	paymentID     PaymentID
	amount        money.Money
	reason        string
	status        Status
	openedAt      time.Time
	evidenceDueAt time.Time
	evidence      string    // empty until it is sent
	closedAt      time.Time // zero while the dispute is open
	credits       []EarlyCredit
	version       int64 // the store counts: 1 for a new dispute, one more with each change
}

// What others may know about a dispute. Reading changes nothing, so these take a
// copy and not a pointer.

func (d Dispute) ID() ID                   { return d.id }
func (d Dispute) MerchantID() MerchantID   { return d.merchantID }
func (d Dispute) PaymentID() PaymentID     { return d.paymentID }
func (d Dispute) Amount() money.Money      { return d.amount }
func (d Dispute) Reason() string           { return d.reason }
func (d Dispute) Status() Status           { return d.status }
func (d Dispute) OpenedAt() time.Time      { return d.openedAt }
func (d Dispute) EvidenceDueAt() time.Time { return d.evidenceDueAt }
func (d Dispute) Evidence() string         { return d.evidence } // "" until it is sent
func (d Dispute) ClosedAt() time.Time      { return d.closedAt } // zero while the dispute is open
func (d Dispute) Version() int64           { return d.version }

// Details is what somebody told us, to open a dispute. Nobody has checked it yet, so
// it's plain data and can hold anything. Open makes a dispute of it, or says what
// is wrong.
type Details struct {
	MerchantID  MerchantID
	PaymentID   PaymentID
	AmountMinor int64 // in the smallest unit of the currency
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

// invalid refuses what was sent, and lists every field that breaks a rule.
func invalid(fields ...FieldError) error {
	return &Error{Kind: KindInvalid, Code: "validation_failed", Text: "some fields are not valid", Fields: fields}
}

// Open starts a dispute that waits for the merchant's evidence. When details
// break a rule, it returns an *Error that names every field with a problem.
func Open(in Details, now time.Time) (Dispute, error) {
	var bad []FieldError
	for _, f := range []struct{ name, value string }{
		{"merchant_id", string(in.MerchantID)},
		{"payment_id", string(in.PaymentID)},
		{"currency", in.Currency},
		{"reason", in.Reason},
	} {
		if blank(f.value) {
			bad = append(bad, FieldError{Field: f.name, Message: "is missing"})
		}
	}
	amount, err := money.New(in.AmountMinor, in.Currency)
	if err != nil && !blank(in.Currency) {
		bad = append(bad, FieldError{Field: "currency", Message: "must be a currency that we know, such as USD"})
	}
	if in.AmountMinor <= 0 {
		bad = append(bad, FieldError{Field: "amount_cents", Message: "must be above zero"})
	}
	if len(bad) > 0 {
		return Dispute{}, invalid(bad...)
	}

	opened := now.UTC() // one time zone, so a moment reads the same in every office
	return Dispute{
		merchantID:    in.MerchantID,
		paymentID:     in.PaymentID,
		amount:        amount,
		reason:        in.Reason,
		status:        NeedsEvidence,
		openedAt:      opened,
		evidenceDueAt: opened.Add(EvidenceWindow),
	}, nil
}

func blank(text string) bool { return strings.TrimSpace(text) == "" }
