package statements

import (
	"fmt"
	"maps"
	"math"
	"slices"

	"meridian/internal/money"
)

// Add works out the sums of a statement. All lines with the same rate are added up
// first. Then the tax on that sum is worked out and rounded, once for each rate.
func Add(lines []Line) (Sums, error) {
	if len(lines) == 0 {
		return Sums{}, ErrNoLines
	}
	zero, err := money.New(0, lines[0].Net.Currency())
	if err != nil {
		return Sums{}, err
	}
	sums := Sums{Net: zero, Tax: zero}
	byRate := map[Rate]money.Money{}
	for _, l := range lines {
		if l.Rate < 0 || l.Rate > whole {
			return Sums{}, fmt.Errorf("%q: %w: %d", l.Text, ErrRate, l.Rate)
		}
		if sums.Net, err = sums.Net.Add(l.Net); err != nil {
			return Sums{}, fmt.Errorf("%q: %w", l.Text, err)
		}
		before, seen := byRate[l.Rate]
		if !seen {
			before = zero
		}
		if byRate[l.Rate], err = before.Add(l.Net); err != nil {
			return Sums{}, fmt.Errorf("%q: %w", l.Text, err)
		}
	}
	for _, rate := range slices.Sorted(maps.Keys(byRate)) {
		tax, err := taxOn(byRate[rate], rate)
		if err != nil {
			return Sums{}, err
		}
		sums.Rates = append(sums.Rates, RateSum{Rate: rate, Net: byRate[rate], Tax: tax})
		if sums.Tax, err = sums.Tax.Add(tax); err != nil {
			return Sums{}, err
		}
	}
	sums.Total, err = sums.Net.Add(sums.Tax)
	return sums, err
}

// taxOn returns the tax on an amount, rounded to the smallest unit of its currency.
// Exactly half a unit goes away from zero, so a refund takes back what was charged.
func taxOn(net money.Money, rate Rate) (money.Money, error) {
	if n := net.Minor(); n > math.MaxInt64/whole-1 || n < math.MinInt64/whole+1 {
		return money.Money{}, fmt.Errorf("the tax on %s: %w", net, money.ErrTooLarge)
	}
	parts := net.Minor() * int64(rate) // ten-thousandths of a cent
	half := int64(whole / 2)
	if parts < 0 {
		half = -half
	}
	return money.New((parts+half)/whole, net.Currency())
}
