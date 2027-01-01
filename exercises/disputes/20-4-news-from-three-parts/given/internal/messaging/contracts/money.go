package contracts

// The events in this file come from the books.

// MoneyMoved: something was booked for a dispute. It says what stands in the books now, and
// not what has changed. So a listener that missed one needs only the newest.
type MoneyMoved struct {
	DisputeID  string `json:"dispute_id"`
	HeldCents  int64  `json:"held_cents"`  // kept from the merchant
	EarlyCents int64  `json:"early_cents"` // given to the merchant before the outcome
	Currency   string `json:"currency"`
	Entry      int64  `json:"entry"` // the ledger's number for it. A later entry has a higher one.
}

// EventName implements messaging.Event.
func (MoneyMoved) EventName() string { return "ledger.money_moved" }

// About names the dispute this event belongs to.
func (e MoneyMoved) About() string { return e.DisputeID }
