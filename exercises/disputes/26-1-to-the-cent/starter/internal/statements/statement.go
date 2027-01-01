// Package statements issues what every merchant gets once a month: a list of the fees,
// the tax, and what the merchant owes. Until it's issued, a statement is a draft, and
// a draft can change as often as you like. Once it's issued, it never changes again.
package statements

import (
	"errors"
	"fmt"
	"strings"

	"meridian/internal/money"
)

var (
	// ErrNoLines means that there is nothing to put on a statement.
	ErrNoLines = errors.New("a statement needs at least one line")
	// ErrRate means that a tax rate is below 0 or above 100 percent.
	ErrRate = errors.New("no tax rate that can be right")
)

// A Rate is a tax rate in hundredths of a percent: 1900 is 19 percent. It's a whole
// number for the same reason that money is.
type Rate int

// whole is 100 percent.
const whole = 10_000

// String writes the rate as people do: 19%, or 7.5%.
func (r Rate) String() string {
	s := fmt.Sprintf("%d.%02d", r/100, r%100)
	return strings.TrimSuffix(strings.TrimRight(s, "0"), ".") + "%"
}

// A Line is one thing that the merchant pays for. When we take something back, Net is
// below zero.
type Line struct {
	Text string
	Net  money.Money // without the tax
	Rate Rate
}

// Sums are the numbers at the foot of a statement.
type Sums struct {
	Net   money.Money
	Rates []RateSum // the lowest rate first
	Tax   money.Money
	Total money.Money // what the merchant pays
}

// A RateSum is the sum of all lines with one rate, and the tax on it.
type RateSum struct {
	Rate Rate
	Net  money.Money
	Tax  money.Money
}
