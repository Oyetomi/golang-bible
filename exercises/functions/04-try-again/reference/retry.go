package retry

import "errors"

// ErrPermanent marks a failure that trying again can't fix.
var ErrPermanent = errors.New("permanent")

// Do calls f until it succeeds, at most attempts times.
func Do(attempts int, f func() error) error {
	var err error
	for range attempts {
		if err = f(); err == nil || errors.Is(err, ErrPermanent) {
			return err
		}
	}
	return err
}
