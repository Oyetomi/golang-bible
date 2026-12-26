package wrap

import "errors"

var ErrLimit = errors.New("above the limit")

// Pay is any function that makes a payment.
type Pay func(cents int) error

// WithLimit returns a Pay that refuses amounts above limit before calling next.
func WithLimit(limit int, next Pay) Pay {
	return func(cents int) error {
		if cents > limit {
			return ErrLimit
		}
		return next(cents)
	}
}
