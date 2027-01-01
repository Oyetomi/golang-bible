// Package public holds the events that Meridian promises to other programs. Here, a field
// stays what it is, also when everything behind it changes.
//
// Inside, five events tell what happens to a dispute, and there will be more. Outside,
// there are two, because nobody there needs to know how we work.
package public

import "time"

// DisputeOpenedV1: a merchant has to answer a dispute. It comes once for each round.
type DisputeOpenedV1 struct {
	DisputeID    string    `json:"dispute_id"`
	MerchantID   string    `json:"merchant_id"`
	Round        int       `json:"round"` // 1, or 2 when a dispute that was won comes back
	AmountCents  int64     `json:"amount_cents"`
	Currency     string    `json:"currency"`
	AnswerBefore time.Time `json:"answer_before"` // evidence counts before this moment
}

// EventName implements messaging.Event.
func (DisputeOpenedV1) EventName() string { return "public.dispute_opened_v1" }

// About names the dispute this event belongs to.
func (e DisputeOpenedV1) About() string { return e.DisputeID }

// DisputeClosedV1: a round is over, and it's clear who keeps the money.
type DisputeClosedV1 struct {
	DisputeID          string `json:"dispute_id"`
	MerchantID         string `json:"merchant_id"`
	Round              int    `json:"round"`
	MerchantKeepsMoney bool   `json:"merchant_keeps_money"` // decide by this
	How                string `json:"how"`                  // for people to read; there will be more words
}

// EventName implements messaging.Event.
func (DisputeClosedV1) EventName() string { return "public.dispute_closed_v1" }

// About names the dispute this event belongs to.
func (e DisputeClosedV1) About() string { return e.DisputeID }
