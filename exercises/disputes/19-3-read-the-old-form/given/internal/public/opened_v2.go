package public

import "time"

// Money is an amount in the smallest unit of its currency: cents for dollars, and whole
// yen for yen.
type Money struct {
	Minor    int64  `json:"minor"`
	Currency string `json:"currency"`
}

// DisputeOpenedV2 says the same as V1. The amount has another form, because yen have no
// cents, and the old name made people divide them by 100.
type DisputeOpenedV2 struct {
	DisputeID    string    `json:"dispute_id"`
	MerchantID   string    `json:"merchant_id"`
	Round        int       `json:"round"`
	Amount       Money     `json:"amount"`
	AnswerBefore time.Time `json:"answer_before"`
}

// EventName implements messaging.Event.
func (DisputeOpenedV2) EventName() string { return "public.dispute_opened_v2" }

// About names the dispute this event belongs to.
func (e DisputeOpenedV2) About() string { return e.DisputeID }
