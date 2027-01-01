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
	AnswerBy      time.Time `json:"answer_by"`       // when the card network wants the evidence, some days later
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
	Round       int    `json:"round"` // 0 in events from before chapter 19
	Won         bool   `json:"won"`
	Version     int64  `json:"dispute_version"` // which change of the dispute this was: 1, 2, 3
}

// EventName implements messaging.Event.
func (DisputeDecided) EventName() string { return "disputes.dispute_decided" }

// About names the dispute this event belongs to.
func (e DisputeDecided) About() string { return e.DisputeID }

// DisputeAccepted: the merchant has given up a round, and the cardholder keeps the money.
type DisputeAccepted struct {
	DisputeID   string `json:"dispute_id"`
	MerchantID  string `json:"merchant_id"`
	AmountCents int64  `json:"amount_cents"`
	Currency    string `json:"currency"`
	Round       int    `json:"round"`
	Version     int64  `json:"dispute_version"`
}

// EventName implements messaging.Event.
func (DisputeAccepted) EventName() string { return "disputes.dispute_accepted" }

// About names the dispute this event belongs to.
func (e DisputeAccepted) About() string { return e.DisputeID }

// DisputeExpired: the merchant's time ran out without an answer, and the cardholder keeps
// the money.
type DisputeExpired struct {
	DisputeID   string `json:"dispute_id"`
	MerchantID  string `json:"merchant_id"`
	AmountCents int64  `json:"amount_cents"`
	Currency    string `json:"currency"`
	Round       int    `json:"round"`
	Version     int64  `json:"dispute_version"`
}

// EventName implements messaging.Event.
func (DisputeExpired) EventName() string { return "disputes.dispute_expired" }

// About names the dispute this event belongs to.
func (e DisputeExpired) About() string { return e.DisputeID }

// CloseRound asks the disputes to close a round whose time has run out. They look at the
// clock and at the dispute themselves, and may refuse.
type CloseRound struct {
	DisputeID string `json:"dispute_id"`
	Round     int    `json:"round"`
}

// CommandName implements messaging.Command.
func (CloseRound) CommandName() string { return "disputes.close_round" }

// About names the dispute this command is for.
func (c CloseRound) About() string { return c.DisputeID }
