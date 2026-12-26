package disputes

import (
	"time"

	"meridian/internal/money"
	"meridian/internal/rulebook"
)

// ahead is how far the network's clock may run ahead of ours.
const ahead = time.Hour // nobody uses it yet

// Open starts a dispute that waits for the merchant's evidence. It's a factory: it
// looks up the rules that held when the network opened the case, and it works out what
// follows from them. A caller needs to know nothing about that.
//
// When details break a rule, it returns an *Error that names every field with a
// problem.
func Open(in Details, now time.Time) (Dispute, error) {
	var bad []FieldError
	for _, f := range []struct{ name, value string }{
		{"merchant_id", string(in.MerchantID)},
		{"payment_id", string(in.PaymentID)},
		{"currency", in.Currency},
		{"reason", in.Reason},
	} {
		if blank(f.value) {
			bad = append(bad, FieldError{Field: f.name, Message: "is missing"})
		}
	}
	amount, err := money.New(in.AmountMinor, in.Currency)
	if err != nil && !blank(in.Currency) {
		bad = append(bad, FieldError{Field: "currency", Message: "must be a currency that we know, such as USD"})
	}
	if in.AmountMinor <= 0 {
		bad = append(bad, FieldError{Field: "amount_cents", Message: "must be above zero"})
	}

	opened := in.CaseAt
	if opened.IsZero() {
		opened = now // nobody named another moment
	}
	edition, _ := rulebook.Network.On(now) // a draft: these are the rules of today
	rule := edition.Rules[in.Reason]
	answerBy := rulebook.Deadline(opened, rule.Days)
	due := evidenceDue(opened, answerBy)
	if len(bad) > 0 {
		return Dispute{}, invalid(bad...)
	}

	return Dispute{
		merchantID:    in.MerchantID,
		paymentID:     in.PaymentID,
		amount:        amount,
		reason:        in.Reason,
		status:        NeedsEvidence,
		openedAt:      now.UTC(), // one time zone, so a moment reads the same in every office
		caseAt:        opened.UTC(),
		rulesFrom:     edition.Name(),
		answerBy:      answerBy,
		evidenceDueAt: due.UTC(),
	}, nil
}
