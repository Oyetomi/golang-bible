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
	CaseRef       string // empty when opened without a card network notice
	AmountMinor   int64
	Currency      string
	Reason        string
	Status        string
	OpenedAt      time.Time
	CaseAt        time.Time // zero for a dispute from before we kept it, and so are the next two
	RulesFrom     string
	AnswerBy      time.Time
	EvidenceDueAt time.Time
	Evidence      string    // empty until it is sent
	ClosedAt      time.Time // zero while the dispute is open
	SecondAt      time.Time // zero without a second round
	First         PastRound // empty without a second round
	EarlyCredits  []StoredCredit
	Version       int64
}

// A StoredCredit is one early credit in there. They stand in the order in which they
// were given.
type StoredCredit struct {
	ID          CreditID
	AmountMinor int64
	Currency    string
	GivenAt     time.Time
}

// Stored returns everything that a store has to keep.
func (d Dispute) Stored() Stored {
	s := Stored{
		ID:            d.id,
		MerchantID:    d.merchantID,
		PaymentID:     d.paymentID,
		CaseRef:       d.caseRef,
		AmountMinor:   d.amount.Minor(),
		Currency:      d.amount.Currency(),
		Reason:        d.reason,
		Status:        d.status.String(),
		OpenedAt:      d.openedAt,
		CaseAt:        d.caseAt,
		RulesFrom:     d.rulesFrom,
		AnswerBy:      d.answerBy,
		EvidenceDueAt: d.evidenceDueAt,
		Evidence:      d.evidence,
		ClosedAt:      d.closedAt,
		SecondAt:      d.secondAt,
		First:         d.first,
		Version:       d.version,
	}
	for _, c := range d.credits {
		s.EarlyCredits = append(s.EarlyCredits, StoredCredit{ID: c.id, AmountMinor: c.amount.Minor(), Currency: c.amount.Currency(), GivenAt: c.givenAt})
	}
	return s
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
	kept := !s.CaseAt.IsZero()
	must(kept == (s.RulesFrom != "") && kept == !s.AnswerBy.IsZero(), "it has only a part of the rules it was opened under")
	must(!kept || !s.EvidenceDueAt.After(s.AnswerBy), "its evidence was due after our own answer")

	// Evidence and the time of the end are those of the round that runs now. What the
	// first round came to is in First, and the two are there together or not at all.
	second := !s.SecondAt.IsZero()
	must(second == !blank(s.First.Evidence) && second == !s.First.EvidenceDueAt.IsZero() && second == !s.First.ClosedAt.IsZero(),
		"its first round and its second one don't fit together")

	status, known := statusNamed(s.Status)
	// A withdrawn dispute is won without evidence, so Won allows empty evidence;
	// EvidenceSent and Lost still require evidence, and the other three forbid it.
	needsEvidence := status == EvidenceSent || status == Lost
	forbidsEvidence := status == NeedsEvidence || status == Accepted || status == Expired
	over := status == Accepted || status == Won || status == Lost || status == Expired
	must(known, "this program doesn't know that status")
	must(!known || (!needsEvidence || s.Evidence != "") && (!forbidsEvidence || s.Evidence == ""), "that status doesn't fit its evidence")
	must(!known || over == !s.ClosedAt.IsZero(), "that status doesn't fit the time when it ended")
	credits, trouble := restoreCredits(s.EarlyCredits, amount)
	must(trouble == "", trouble)
	if len(wrong) > 0 {
		return Dispute{}, fmt.Errorf("dispute %q with the status %q can't be read back: %s", s.ID, s.Status, strings.Join(wrong, ", and "))
	}
	return Dispute{
		id:            s.ID,
		merchantID:    s.MerchantID,
		paymentID:     s.PaymentID,
		caseRef:       s.CaseRef,
		amount:        amount,
		reason:        s.Reason,
		status:        status,
		openedAt:      s.OpenedAt.UTC(),
		caseAt:        s.CaseAt.UTC(),
		rulesFrom:     s.RulesFrom,
		answerBy:      s.AnswerBy.UTC(),
		evidenceDueAt: s.EvidenceDueAt.UTC(),
		evidence:      s.Evidence,
		closedAt:      s.ClosedAt.UTC(),
		secondAt:      s.SecondAt.UTC(),
		first:         PastRound{EvidenceDueAt: s.First.EvidenceDueAt.UTC(), Evidence: s.First.Evidence, ClosedAt: s.First.ClosedAt.UTC()},
		credits:       credits,
		version:       s.Version,
	}, nil
}

// restoreCredits also checks the rule for all of them together. It has always held,
// and whoever books the money relies on it. A dispute that's over can have credits,
// because they were given before its end.
func restoreCredits(rows []StoredCredit, disputed money.Money) (credits []EarlyCredit, trouble string) {
	left, numbers := disputed, map[CreditID]bool{}
	for _, r := range rows {
		amount, err := money.Restore(r.AmountMinor, r.Currency)
		if err != nil || r.AmountMinor <= 0 || blank(string(r.ID)) || numbers[r.ID] {
			return nil, "an early credit has no amount, or no number of its own"
		}
		if left, err = left.Sub(amount); err != nil {
			return nil, "an early credit is in another currency"
		}
		numbers[r.ID] = true
		credits = append(credits, EarlyCredit{id: r.ID, amount: amount, givenAt: r.GivenAt.UTC()})
	}
	if left.Minor() < 0 {
		return nil, "its early credits are more than its amount"
	}
	return credits, ""
}
