package sourced

import (
	"errors"
	"fmt"
)

// An ID names one dispute, such as D-17.
type ID string

// A MerchantID names one merchant, such as M-4.
type MerchantID string

// Money is a number of whole cents in one currency.
type Money struct {
	minor    int64
	currency string
}

// NewMoney returns an error when the currency isn't three capital letters.
func NewMoney(minor int64, currency string) (Money, error) {
	if len(currency) != 3 {
		return Money{}, errors.New("a currency has three letters, such as USD")
	}
	for _, r := range currency {
		if r < 'A' || r > 'Z' {
			return Money{}, errors.New("a currency has capital letters only, such as USD")
		}
	}
	return Money{minor, currency}, nil
}

// Minor returns the number of cents.
func (m Money) Minor() int64 { return m.minor }

// Currency returns three letters, such as USD.
func (m Money) Currency() string { return m.currency }

func (m Money) String() string {
	return fmt.Sprintf("%s %d.%02d", m.currency, m.minor/100, m.minor%100)
}
