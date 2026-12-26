package disputes

import (
	"errors"
	"slices"
	"time"

	"meridian/internal/money"
)

var (
	// ErrTooMuch refuses an early credit that doesn't fit beside the ones before it.
	ErrTooMuch = &Error{Kind: KindRefused, Code: "too_much", Text: "early credits can't add up to more than the disputed amount"}
	// ErrOtherCurrency refuses an early credit that can't be compared with the dispute.
	ErrOtherCurrency = &Error{Kind: KindRefused, Code: "other_currency", Text: "an early credit has to be in the currency of its dispute"}
	// ErrGivenBefore means that this very credit is there already. Whoever asks for it
	// has what they want, so the service doesn't pass it on as a refusal.
	ErrGivenBefore = &Error{Kind: KindRefused, Code: "given_before", Text: "this early credit was given before"}
	// ErrNumberTaken refuses a second credit under the number of another one.
	ErrNumberTaken = &Error{Kind: KindRefused, Code: "number_taken", Text: "this dispute has an early credit with this number already, for another amount"}
)

// A CreditID is finance's own number for an early credit, such as F-301. Finance
// chooses it before anything is sent. So it names a decision, and not a request.
type CreditID string

// An EarlyCredit is money that the merchant gets before the outcome. It's a value:
// once it's given, nobody changes it.
//
// It has no life outside of its dispute. GiveEarlyCredit is the only way in.
type EarlyCredit struct {
	id      CreditID
	amount  money.Money
	givenAt time.Time
}

func (c EarlyCredit) ID() CreditID        { return c.id }
func (c EarlyCredit) Amount() money.Money { return c.amount }
func (c EarlyCredit) GivenAt() time.Time  { return c.givenAt }

// CreditDetails is what somebody asks us to give. Nobody has checked it yet.
type CreditDetails struct {
	ID          CreditID
	AmountMinor int64 // in the smallest unit of the currency
	Currency    string
}

// NewEarlyCredit checks everything that one credit can know about itself. Whether it
// may be given is a question for its dispute.
func NewEarlyCredit(in CreditDetails, now time.Time) (EarlyCredit, error) {
	var bad []FieldError
	if blank(string(in.ID)) {
		bad = append(bad, FieldError{Field: "id", Message: "is missing"})
	}
	amount, err := money.New(in.AmountMinor, in.Currency)
	if err != nil {
		bad = append(bad, FieldError{Field: "currency", Message: "must be a currency that we know, such as USD"})
	}
	if in.AmountMinor <= 0 {
		bad = append(bad, FieldError{Field: "amount_cents", Message: "must be above zero"})
	}
	if len(bad) > 0 {
		return EarlyCredit{}, invalid(bad...)
	}
	return EarlyCredit{id: in.ID, amount: amount, givenAt: now.UTC()}, nil
}

// GiveEarlyCredit gives the merchant a part of the money back before the outcome.
// All credits of a dispute together never exceed its amount, and there are none once
// the dispute is over. A refusal changes nothing.
func (d *Dispute) GiveEarlyCredit(c EarlyCredit) error {
	// This comes first. Whoever asks again for a credit that was given should hear
	// that, and not that the dispute is over by now.
	for _, given := range d.credits {
		switch {
		case given.id != c.id:
		case given.amount == c.amount:
			return ErrGivenBefore
		default:
			return ErrNumberTaken
		}
	}
	if err := d.mustBe(NeedsEvidence, EvidenceSent); err != nil {
		return err
	}
	left, err := d.amount.Sub(c.amount)
	if errors.Is(err, money.ErrCurrencies) {
		return ErrOtherCurrency
	}
	for _, given := range d.credits {
		if err == nil {
			left, err = left.Sub(given.amount)
		}
	}
	if err != nil {
		return err
	}
	if left.Minor() < 0 {
		return ErrTooMuch
	}
	// Without Clip, append may write into memory that a copy of this dispute shares.
	d.credits = append(slices.Clip(d.credits), c)
	return nil
}

// EarlyCredits returns the credits in the order in which they were given. The list
// is a copy. Whoever changes it changes nothing in here.
func (d Dispute) EarlyCredits() []EarlyCredit { return slices.Clone(d.credits) }
