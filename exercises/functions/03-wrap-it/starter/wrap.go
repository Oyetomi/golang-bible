package wrap

import "errors"

var ErrLimit = errors.New("above the limit")

// Pay is any function that makes a payment.
type Pay func(cents int) error

// WithLimit returns a Pay that refuses amounts above limit before calling next.
func WithLimit(limit int, next Pay) Pay {
	// TODO: return a new function that checks first.
	return next
}
