// Package sourced keeps a dispute as the list of everything that happened to it.
//
// The program doesn't use it. It goes on using package disputes, where a dispute
// is a row that gets overwritten. This package does the same business the other
// way, so that you can compare the two.
package sourced

import (
	"time"

	"meridian/internal/disputes"
	"meridian/internal/money"
)

// An Event is something that has happened to a dispute. The names are the ones
// that the disputes team uses. An event is a fact, so nobody can refuse it.
type Event interface{ name() string }

// DisputeOpened is always the first event. It says when evidence is due, so that a
// later change of that rule can't move the deadline of an old dispute.
type DisputeOpened struct {
	Merchant      disputes.MerchantID
	Payment       disputes.PaymentID
	Amount        money.Money
	Reason        string
	EvidenceDueAt time.Time
}

// EvidenceSent means that the merchant's evidence reached Meridian.
type EvidenceSent struct{ Text string }

// EarlyCreditGiven means that Meridian paid the merchant before the outcome.
type EarlyCreditGiven struct{ Amount money.Money }

// SecondRoundOpened means that the issuer didn't accept that the merchant won.
type SecondRoundOpened struct{ EvidenceDueAt time.Time }

// Four events need no details. Their names say everything.
type (
	DisputeAccepted struct{} // the merchant gave up
	DisputeExpired  struct{} // time ran out without evidence
	DisputeWon      struct{}
	DisputeLost     struct{}
)

// These names are in the table for ever. The Go names above can change.
func (DisputeOpened) name() string     { return "dispute_opened" }
func (EvidenceSent) name() string      { return "evidence_sent" }
func (EarlyCreditGiven) name() string  { return "early_credit_given" }
func (SecondRoundOpened) name() string { return "second_round_opened" }
func (DisputeAccepted) name() string   { return "dispute_accepted" }
func (DisputeExpired) name() string    { return "dispute_expired" }
func (DisputeWon) name() string        { return "dispute_won" }
func (DisputeLost) name() string       { return "dispute_lost" }
