// Package ledger keeps the books about disputed money, as double entries.
//
// Other parts say what happened, and in which transaction. Which accounts that changes is
// decided in here, and nobody else has to know. To say it twice books nothing the second
// time. The tables that begin with ledger_ belong to this package alone.
package ledger

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"meridian/internal/money"
)

// A Round is what money is held for. The texts are names from other parts. The ledger
// compares them, and knows nothing else about them.
type Round struct {
	Dispute  string // such as D-17
	Number   int    // the first round of a dispute is 1
	Merchant string // whose money it is, such as M-4
}

var (
	// ErrDiffers means that this was booked before, with another amount. That's no repeat
	// but a mistake, and a person has to find out whose.
	ErrDiffers = errors.New("this was booked before, and not like that")
	// ErrNothingHeld means that this needs a hold, and there's none: the round never had
	// one, or it has ended.
	ErrNothingHeld = errors.New("nothing is held for it")
	// ErrNoLoss means that there is no loss that Meridian could pay for.
	ErrNoLoss = errors.New("no loss is booked for it")
)

// Hold keeps the disputed amount away from the merchant while a round is open.
func Hold(ctx context.Context, tx pgx.Tx, r Round, amount money.Money) error {
	if amount.Minor() <= 0 {
		return fmt.Errorf("hold %v for %v: that isn't above zero", amount, r)
	}
	return book(ctx, tx, r, "hold", amount.Currency(), hold(r.Merchant, amount.Minor()))
}

// EarlyCredit gives the merchant some of the held money before the outcome. Number is
// finance's own, such as F-301. It belongs to the key, because a round can have several.
//
// How much may be given is a rule of the disputes. The books write down what was given.
func EarlyCredit(ctx context.Context, tx pgx.Tx, r Round, number string, amount money.Money) error {
	if amount.Minor() <= 0 {
		return fmt.Errorf("give %v early for %v: that isn't above zero", amount, r)
	}
	return whileHeld(ctx, tx, r, "early credit "+number, func(m string, _ openAmounts) []line {
		return earlyCredit(m, amount.Minor())
	})
}

// Release ends a round that the merchant has won.
func Release(ctx context.Context, tx pgx.Tx, r Round) error {
	return whileHeld(ctx, tx, r, "won", release)
}

// Lose ends a round that has cost the merchant the money. Why is how it ended, such as
// "lost" or "accepted". The lines are the same, and finance wants to know which it was.
func Lose(ctx context.Context, tx pgx.Tx, r Round, why string) error {
	return whileHeld(ctx, tx, r, why, loss)
}

// MeridianPays gives the merchant a loss back, because we passed the evidence on too
// late and the merchant did nothing wrong. Call it after Lose.
func MeridianPays(ctx context.Context, tx pgx.Tx, r Round) error {
	lost, currency, err := lossOf(ctx, tx, r)
	if err != nil {
		return err
	}
	return book(ctx, tx, r, "our fault", currency, ourFault(r.Merchant, lost))
}
