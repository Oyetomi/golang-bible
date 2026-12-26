package money

import (
	"errors"
	"strings"
)

// Restore returns an amount that somebody wrote down earlier. Its currency may be
// one that isn't on our list any more, or that never was. We can still count in it
// and compare. We only can't say where the point goes.
//
// For an amount that comes in today, use New.
func Restore(minor int64, currency string) (Money, error) {
	if strings.TrimSpace(currency) == "" {
		return Money{}, errors.New("an amount without a currency")
	}
	return Money{minor, currency}, nil
}
