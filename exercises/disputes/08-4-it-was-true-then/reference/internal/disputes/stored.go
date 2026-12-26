package disputes

import (
	"fmt"
	"strings"
	"time"

	"meridian/internal/money"
)

// Stored is a dispute the way a store writes it down. It's plain data, so it can
// hold anything. Only Restore says whether it is a dispute.
type Stored struct {
	ID            ID
	MerchantID    MerchantID
	PaymentID     PaymentID
	AmountMinor   int64
	Currency      string
	Reason        string
	Status        string
	OpenedAt      time.Time
	EvidenceDueAt time.Time
	Evidence      string    // empty until it is sent
	ClosedAt      time.Time // zero while the dispute is open
	Version       int64
}

// Stored returns everything that a store has to keep.
func (d Dispute) Stored() Stored {
	return Stored{
		ID:            d.id,
		MerchantID:    d.merchantID,
		PaymentID:     d.paymentID,
		AmountMinor:   d.amount.Minor(),
		Currency:      d.amount.Currency(),
		Reason:        d.reason,
		Status:        d.status.String(),
		OpenedAt:      d.openedAt,
		EvidenceDueAt: d.evidenceDueAt,
		Evidence:      d.evidence,
		ClosedAt:      d.closedAt,
		Version:       d.version,
	}
}

// Restore rebuilds a dispute that a store has kept. Only stores call it. A new
// dispute comes from Open.
//
// It checks what is true of every dispute at any time, because the methods rely on
// that. It doesn't check what we ask of a new one today, such as a currency from
// our list, or 7 days for the evidence. That may have been different when this
// dispute was opened, and the dispute is still there.
func Restore(s Stored) (Dispute, error) {
	var wrong []string
	must := func(ok bool, otherwise string) {
		if !ok {
			wrong = append(wrong, otherwise)
		}
	}
	must(s.ID != "" && s.Version > 0, "it has no id or no version")
	must(!blank(string(s.MerchantID)) && !blank(string(s.PaymentID)) && !blank(s.Reason), "a merchant, a payment or a reason is missing")
	amount, err := money.Restore(s.AmountMinor, s.Currency)
	must(err == nil && s.AmountMinor > 0, "its amount isn't above zero, or has no currency")
	must(s.EvidenceDueAt.After(s.OpenedAt), "its evidence was due before it was opened")

	status, known := statusNamed(s.Status)
	answered := status == EvidenceSent || status == Won || status == Lost
	over := status == Accepted || status == Won || status == Lost
	must(known, "this program doesn't know that status")
	must(!known || answered == (s.Evidence != ""), "that status doesn't fit its evidence")
	must(!known || over == !s.ClosedAt.IsZero(), "that status doesn't fit the time when it ended")
	if len(wrong) > 0 {
		return Dispute{}, fmt.Errorf("dispute %q with the status %q can't be read back: %s", s.ID, s.Status, strings.Join(wrong, ", and "))
	}
	return Dispute{
		id:            s.ID,
		merchantID:    s.MerchantID,
		paymentID:     s.PaymentID,
		amount:        amount,
		reason:        s.Reason,
		status:        status,
		openedAt:      s.OpenedAt.UTC(),
		evidenceDueAt: s.EvidenceDueAt.UTC(),
		evidence:      s.Evidence,
		closedAt:      s.ClosedAt.UTC(),
		version:       s.Version,
	}, nil
}
