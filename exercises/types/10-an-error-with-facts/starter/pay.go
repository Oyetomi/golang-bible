package pay

import "errors"

// ShortError says how much money was missing.
type ShortError struct {
	Missing int
}

// Error makes *ShortError an error.
func (e *ShortError) Error() string {
	// TODO: use e.Missing.
	return "short"
}

// Pay returns the balance left after a payment.
func Pay(balance, cents int) (int, error) {
	if cents > balance {
		// TODO: return a *ShortError that says how much is missing.
		return balance, errors.New("too low")
	}
	return balance - cents, nil
}
