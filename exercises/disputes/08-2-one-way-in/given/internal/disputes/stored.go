package disputes

import (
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
// This is a draft, and step 4 finishes it. It treats an old dispute like a new one
// in one respect, and believes everything else.
func Restore(s Stored) (Dispute, error) {
	amount, err := money.New(s.AmountMinor, s.Currency)
	if err != nil {
		return Dispute{}, err
	}
	status, _ := statusNamed(s.Status)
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
