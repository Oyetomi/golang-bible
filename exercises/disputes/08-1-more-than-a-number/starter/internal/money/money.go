// Package money holds amounts of money. An amount is a whole number of the smallest
// units of its currency, and it always carries that currency. So nothing in here
// rounds, and nobody can have the number without knowing what it counts.
package money

import (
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

// This is a draft. It treats the whole world as if it paid in dollars. The table in
// currencies.go knows better, and nobody asks it yet.

// New returns an amount in the smallest unit of a currency: 4250 and USD are
// $42.50, and 4250 and JPY are 4,250 yen. The amount can be zero or below, because
// money also flows back.
func New(minor int64, currency string) (Money, error) {
	// TODO: return ErrUnknownCurrency for a currency that isn't in decimals.
	return Money{minor, currency}, nil
}

// Minor returns the number of smallest units, such as cents.
func (m Money) Minor() int64 { return m.minor }

// Currency returns the code from ISO 4217, such as USD.
func (m Money) Currency() string { return m.currency }

// Add returns the sum of two amounts in the same currency.
func (m Money) Add(other Money) (Money, error) {
	// TODO: ErrCurrencies when the currencies differ, and ErrTooLarge when the sum
	// doesn't fit into an int64.
	return Money{m.minor + other.minor, m.currency}, nil
}

// Sub returns what is left of m without other. That can be below zero.
func (m Money) Sub(other Money) (Money, error) {
	// TODO: the same two errors.
	return Money{m.minor - other.minor, m.currency}, nil
}

// Cmp returns -1 when m is less than other, 0 when they're the same, and 1 when m
// is more.
func (m Money) Cmp(other Money) (int, error) {
	// TODO: ErrCurrencies when the currencies differ.
	return int(m.minor - other.minor), nil
}

// String writes the amount for people, with as many digits behind the point as the
// currency has: 42.50 USD, 4250 JPY, 4.250 KWD.
func (m Money) String() string {
	// TODO: decimals knows how many digits. And the zero value is "no amount".
	return fmt.Sprintf("%d.%02d %s", m.minor/100, m.minor%100, m.currency)
}
