// Package money holds amounts of money. An amount is a whole number of the smallest
// units of its currency, and it always carries that currency. So nothing in here
// rounds, and nobody can have the number without knowing what it counts.
package money

import (
	"cmp"
	"errors"
	"fmt"
)

var (
	// ErrUnknownCurrency means that no such currency is on our list.
	ErrUnknownCurrency = errors.New("no currency that we know")
	// ErrCurrencies means that two amounts are in different currencies. What they
	// make together depends on a rate, and that's a decision for somebody else.
	ErrCurrencies = errors.New("different currencies")
	// ErrTooLarge means that the result doesn't fit into an int64.
	ErrTooLarge = errors.New("more than we can count")
)

// Money is a value, as a number is. Two amounts are the same when their numbers and
// their currencies are, and == says so. Nobody can change one: Add and Sub return a
// new one.
//
// The zero value is no amount at all, which isn't the same as zero dollars. It has
// no currency, so it can't be added to one that does.
type Money struct {
	minor    int64
	currency string
}

// New returns an amount in the smallest unit of a currency: 4250 and USD are
// $42.50, and 4250 and JPY are 4,250 yen. The amount can be zero or below, because
// money also flows back.
func New(minor int64, currency string) (Money, error) {
	if _, known := decimals[currency]; !known {
		return Money{}, fmt.Errorf("%q: %w", currency, ErrUnknownCurrency)
	}
	return Money{minor, currency}, nil
}

// Minor returns the number of smallest units, such as cents.
func (m Money) Minor() int64 { return m.minor }

// Currency returns the code from ISO 4217, such as USD.
func (m Money) Currency() string { return m.currency }

// Add returns the sum of two amounts in the same currency.
func (m Money) Add(other Money) (Money, error) {
	if m.currency != other.currency {
		return Money{}, fmt.Errorf("%s and %s: %w", m, other, ErrCurrencies)
	}
	sum := m.minor + other.minor
	// An int64 that gets too large starts again at the other end, without a word.
	// Then the sum has moved the wrong way.
	if other.minor > 0 && sum < m.minor || other.minor < 0 && sum > m.minor {
		return Money{}, fmt.Errorf("%s and %s: %w", m, other, ErrTooLarge)
	}
	return Money{sum, m.currency}, nil
}

// Sub returns what is left of m without other. That can be below zero.
func (m Money) Sub(other Money) (Money, error) {
	if m.currency != other.currency {
		return Money{}, fmt.Errorf("%s without %s: %w", m, other, ErrCurrencies)
	}
	rest := m.minor - other.minor
	if other.minor > 0 && rest > m.minor || other.minor < 0 && rest < m.minor {
		return Money{}, fmt.Errorf("%s without %s: %w", m, other, ErrTooLarge)
	}
	return Money{rest, m.currency}, nil
}

// Cmp returns -1 when m is less than other, 0 when they're the same, and 1 when m
// is more.
func (m Money) Cmp(other Money) (int, error) {
	if m.currency != other.currency {
		return 0, fmt.Errorf("%s beside %s: %w", m, other, ErrCurrencies)
	}
	return cmp.Compare(m.minor, other.minor), nil
}

// String writes the amount for people, with as many digits behind the point as the
// currency has: 42.50 USD, 4250 JPY, 4.250 KWD.
func (m Money) String() string {
	if m == (Money{}) {
		return "no amount"
	}
	digits, known := decimals[m.currency]
	if !known { // see Restore; without the list we can't tell where the point goes
		return fmt.Sprintf("%d of the smallest unit of %s", m.minor, m.currency)
	}
	sign, size := "", uint64(m.minor)
	if m.minor < 0 {
		sign, size = "-", -size // right for the lowest int64 too, which has no positive twin
	}
	if digits == 0 {
		return fmt.Sprintf("%s%d %s", sign, size, m.currency)
	}
	unit := uint64(1)
	for range digits {
		unit *= 10
	}
	return fmt.Sprintf("%s%d.%0*d %s", sign, size/unit, digits, size%unit, m.currency)
}
