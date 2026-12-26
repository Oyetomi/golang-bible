package retry

import "errors"

// ErrPermanent marks a failure that trying again can't fix.
var ErrPermanent = errors.New("permanent")

// Do calls f until it succeeds, at most attempts times.
func Do(attempts int, f func() error) error {
	// TODO: try more than once, and give up early on ErrPermanent.
	return f()
}
