package contracts

import "time"

// SecondRoundOpened: the card network opened round 2 on a dispute that had been won.
type SecondRoundOpened struct {
	DisputeID     string    `json:"dispute_id"`
	MerchantID    string    `json:"merchant_id"`
	AmountCents   int64     `json:"amount_cents"`
	Currency      string    `json:"currency"`
	Reason        string    `json:"reason"`
	EvidenceDueAt time.Time `json:"evidence_due_at"`
	Version       int64     `json:"dispute_version"` // which change of the dispute this was: 1, 2, 3
}

// EventName implements messaging.Event.
func (SecondRoundOpened) EventName() string { return "disputes.second_round_opened" }

// About names the dispute this event belongs to (used for per-dispute ordering from chapter 18).
func (e SecondRoundOpened) About() string { return e.DisputeID }

// DisputeDecided: a dispute round reached a final won or lost outcome.
type DisputeDecided struct {
	DisputeID   string `json:"dispute_id"`
	MerchantID  string `json:"merchant_id"`
	AmountCents int64  `json:"amount_cents"`
	Currency    string `json:"currency"`
	Won         bool   `json:"won"`
	Version     int64  `json:"dispute_version"` // which change of the dispute this was: 1, 2, 3
}

// EventName implements messaging.Event.
func (DisputeDecided) EventName() string { return "disputes.dispute_decided" }

// About names the dispute this event belongs to.
func (e DisputeDecided) About() string { return e.DisputeID }
