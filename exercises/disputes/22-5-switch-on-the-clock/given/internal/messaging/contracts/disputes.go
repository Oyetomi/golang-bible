// Package contracts holds the messages that Meridian's parts have agreed on. It
// has only plain texts, numbers and times, and imports nothing of ours. So nobody
// changes what's on the wire by accident when they change a type inside a part.
package contracts

import "time"

// The events in this file belong to the disputes part. It alone publishes them,
// and it decides what is in them.

// DisputeOpened: a dispute has reached Meridian, and the merchant can answer.
type DisputeOpened struct {
	DisputeID     string    `json:"dispute_id"`
	MerchantID    string    `json:"merchant_id"`
	PaymentID     string    `json:"payment_id"`
	AmountCents   int64     `json:"amount_cents"`
	Currency      string    `json:"currency"`
	Reason        string    `json:"reason"`
	EvidenceDueAt time.Time `json:"evidence_due_at"`
	AnswerBy      time.Time `json:"answer_by"`       // when the card network wants the evidence, some days later
	Version       int64     `json:"dispute_version"` // which change of the dispute this was: 1, 2, 3
}

// EventName implements messaging.Event.
func (DisputeOpened) EventName() string { return "disputes.dispute_opened" }

// EvidenceSent: the merchant has sent evidence to Meridian. It doesn't say that
// the card network has it. The evidence itself isn't here, because it can hold a
// person's address, and events are kept and copied. Ask the disputes part for it.
type EvidenceSent struct {
	DisputeID  string `json:"dispute_id"`
	MerchantID string `json:"merchant_id"`
	Round      int    `json:"round"`           // 0 in events from before chapter 19
	Version    int64  `json:"dispute_version"` // which change of the dispute this was: 1, 2, 3
}

// EventName implements messaging.Event.
func (EvidenceSent) EventName() string { return "disputes.evidence_sent" }
