package statements

import (
	"fmt"

	"meridian/internal/money"
)

// Add works out the sums of a statement.
//
// TODO: this draft works out the tax of each line, rounds it, and adds up the rounded
// amounts. Farah has decided it the other way: all lines with the same rate are added
// up first, and the tax is rounded once for each rate.
func Add(lines []Line) (Sums, error) {
	if len(lines) == 0 {
		return Sums{}, ErrNoLines
	}
	zero, err := money.New(0, lines[0].Net.Currency())
	if err != nil {
		return Sums{}, err
	}
	sums := Sums{Net: zero, Tax: zero}
	for _, l := range lines {
		tax, err := taxOn(l.Net, l.Rate)
		if err != nil {
			return Sums{}, err
		}
		sums.Rates = append(sums.Rates, RateSum{Rate: l.Rate, Net: l.Net, Tax: tax})
		if sums.Net, err = sums.Net.Add(l.Net); err != nil {
			return Sums{}, fmt.Errorf("%q: %w", l.Text, err)
		}
		if sums.Tax, err = sums.Tax.Add(tax); err != nil {
			return Sums{}, err
		}
	}
	sums.Total, err = sums.Net.Add(sums.Tax)
	return sums, err
}

// taxOn returns the tax on an amount.
//
// TODO: a whole-number division throws the rest away. Round to the nearest cent, and
// exactly half a cent away from zero, for charges and for refunds.
func taxOn(net money.Money, rate Rate) (money.Money, error) {
	return money.New(net.Minor()*int64(rate)/whole, net.Currency())
}
