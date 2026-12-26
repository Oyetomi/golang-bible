// Package network is the only place in Meridian that speaks the card network's
// language. The network's words stay in here: every type that has them is
// unexported. What comes out is News, in the words of our disputes team.
package network

import (
	"fmt"
	"time"
)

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
	MerchantID  string
	PaymentID   string
	AmountCents int64
	Currency    string
	Reason      string
	At          time.Time // when the network opened the round
	AnswerBy    time.Time // from this moment on, the network takes no evidence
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
