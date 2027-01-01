// Package disputes holds Meridian's rules for card disputes. It knows nothing
// about the web or about storage.
package disputes

import (
	"strings"
	"time"

	"meridian/internal/money"
)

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
	caseRef       string // the card network's case number, such as 88-1042; empty when typed by hand
	amount        money.Money
	reason        string
	status        Status
	openedAt      time.Time // when we opened it here
	caseAt        time.Time // when the network opened it; the day that decides which rules hold
	rulesFrom     string    // the edition of these rules, such as 2026-01-01
	answerBy      time.Time // when the network wants our answer
	evidenceDueAt time.Time // when we want the merchant's, which is earlier
	evidence      string    // empty until it is sent
	closedAt      time.Time // zero while the dispute is open
	secondAt      time.Time // when the network opened the second round; zero until then
	first         PastRound // what the first round came to; empty until there's a second one
	credits       []EarlyCredit
	version       int64 // the store counts: 1 for a new dispute, one more with each change
}

// What others may know about a dispute. Reading changes nothing, so these take a
// copy and not a pointer.

func (d Dispute) ID() ID                   { return d.id }
func (d Dispute) MerchantID() MerchantID   { return d.merchantID }
func (d Dispute) PaymentID() PaymentID     { return d.paymentID }
func (d Dispute) CaseRef() string          { return d.caseRef } // empty when staff typed it without a network notice
func (d Dispute) Amount() money.Money      { return d.amount }
func (d Dispute) Reason() string           { return d.reason }
func (d Dispute) Status() Status           { return d.status }
func (d Dispute) OpenedAt() time.Time      { return d.openedAt }
func (d Dispute) CaseAt() time.Time        { return d.caseAt }        // zero for a dispute from before we kept it
func (d Dispute) RulesFrom() string        { return d.rulesFrom }     // and here ""
func (d Dispute) AnswerBy() time.Time      { return d.answerBy }      // of the round that runs, and zero for such an old one
func (d Dispute) EvidenceDueAt() time.Time { return d.evidenceDueAt } // of the round that runs
func (d Dispute) Evidence() string         { return d.evidence }      // of the round that runs, and "" until it is sent
func (d Dispute) ClosedAt() time.Time      { return d.closedAt }      // zero while the dispute is open
func (d Dispute) Version() int64           { return d.version }

// Details is what somebody told us, to open a dispute. Nobody has checked it yet, so
// it's plain data and can hold anything. Open makes a dispute of it, or says what
// is wrong.
type Details struct {
	MerchantID  MerchantID
	PaymentID   PaymentID
	CaseRef     string // the network's case number; empty when opened by hand
	AmountMinor int64  // in the smallest unit of the currency
	Currency    string
	Reason      string
	CaseAt      time.Time // when the network opened the case; left out, it means now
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

func blank(text string) bool { return strings.TrimSpace(text) == "" }
