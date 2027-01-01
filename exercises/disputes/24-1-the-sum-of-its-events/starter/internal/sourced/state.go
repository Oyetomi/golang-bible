package sourced

import (
	"time"

	"meridian/internal/disputes"
	"meridian/internal/money"
)

// Status says where a dispute stands.
type Status string

const (
	StatusNeedsEvidence Status = "needs_evidence"
	StatusEvidenceSent  Status = "evidence_sent"
	StatusAccepted      Status = "accepted"
	StatusExpired       Status = "expired"
	StatusWon           Status = "won"
	StatusLost          Status = "lost"
)

// A Dispute is what its events add up to. Nothing saves it, so changing one has no
// effect on anybody. The zero Dispute is one that nobody has opened.
type Dispute struct {
	Version       int // how many events it's made of
	Merchant      disputes.MerchantID
	Payment       disputes.PaymentID
	Amount        money.Money
	Reason        string
	Status        Status
	Round         int
	EvidenceDueAt time.Time
	Evidence      string // this round's, empty until it's sent
	Credited      int64  // all early credits together, in the currency of Amount
}

// Apply returns the dispute as it is after one more event. It doesn't check any
// rule and can't refuse, because the event has already happened.
func Apply(d Dispute, e Event) Dispute {
	d.Version++
	switch e := e.(type) {
	case DisputeOpened:
		d.Merchant, d.Payment, d.Amount, d.Reason = e.Merchant, e.Payment, e.Amount, e.Reason
		d.Status, d.Round, d.EvidenceDueAt = StatusNeedsEvidence, 1, e.EvidenceDueAt
	case EvidenceSent:
		d.Status, d.Evidence = StatusEvidenceSent, e.Text
		// Six events are missing.
	}
	return d
}

// Rebuild applies events in order. It starts from d, which is the zero Dispute when
// events are the whole list.
func Rebuild(d Dispute, events ...Event) Dispute {
	for _, e := range events {
		d = Apply(d, e)
	}
	return d
}
