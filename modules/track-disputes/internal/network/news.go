// Package network is the only place in Meridian that speaks the card network's
// language. The network's words stay in here: every type that has them is
// unexported. What comes out is News, in the words of our disputes team.
package network

import (
	"fmt"
	"strings"
	"time"
)

// Typed ids and money keep a merchant from standing in for a payment, and cents from
// mixing with plain counts. They live in package network so this package never has
// to import disputes or money; cmd/ converts them at the border.
type (
	MerchantID string // the merchant that was paid, such as M-4
	PaymentID  string // our payment id, carried back by the network as acq_ref
)

// Amount is money as the card network states it: whole minor units above zero and a
// three-letter currency code. Its fields are unexported so nobody can build an invalid one.
type Amount struct {
	minor    int64
	currency string
}

// NewAmount returns an Amount when minor is above zero and currency isn't blank.
func NewAmount(minor int64, currency string) (Amount, error) {
	if minor <= 0 || strings.TrimSpace(currency) == "" {
		return Amount{}, fmt.Errorf("amount %d %q must be above zero with a currency", minor, currency)
	}
	return Amount{minor: minor, currency: currency}, nil
}

func (a Amount) Minor() int64     { return a.minor }
func (a Amount) Currency() string { return a.currency }
func (a Amount) String() string {
	return fmt.Sprintf("%d.%02d %s", a.minor/100, a.minor%100, a.currency)
}

// News is one thing that the card network told us, in our words: an Opened, a
// Confirmed, a Decided or a Withdrawn.
type News interface{ news() }

// A Ref names one round of one case. The network keeps the case's number when the
// issuer pushes back, so the number alone doesn't say which round is meant.
type Ref struct {
	Case  string // the network's number, such as "88-1042"
	Round int    // 1 or 2
}

// Opened: a round begins. The network has already taken the money from Meridian.
type Opened struct {
	Ref
	MerchantID MerchantID
	PaymentID  PaymentID
	Amount     Amount
	Reason     string
	At         time.Time // when the network opened the round
	AnswerBy   time.Time // from this moment on, the network takes no evidence
}

// Confirmed: the network has the evidence that we passed on. Nobody has decided
// anything yet.
type Confirmed struct {
	Ref
	At time.Time
}

// Decided: the round is over. Won is seen from the merchant's side.
type Decided struct {
	Ref
	Won bool
	At  time.Time
}

// Withdrawn: the cardholder has taken it back. The merchant keeps the money,
// whether or not anybody has sent evidence.
type Withdrawn struct {
	Ref
	At time.Time
}

func (Opened) news()    {}
func (Confirmed) news() {}
func (Decided) news()   {}
func (Withdrawn) news() {}

// A TranslationError says which part of a notice has no place among our words.
// Nobody has guessed what it might mean, so a person has to look.
type TranslationError struct {
	Field string // the network's name for it, such as "rsn_cd"
	Value string // what the network said
	Why   string
}

func (e *TranslationError) Error() string {
	return fmt.Sprintf("the card network's %s %q: %s", e.Field, e.Value, e.Why)
}
