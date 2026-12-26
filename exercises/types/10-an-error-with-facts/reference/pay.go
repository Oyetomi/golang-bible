package pay

import "fmt"

// ShortError says how much money was missing.
type ShortError struct {
	Missing int
}

// Error makes *ShortError an error.
func (e *ShortError) Error() string {
	return fmt.Sprintf("%d cents short", e.Missing)
}

// Pay returns the balance left after a payment.
func Pay(balance, cents int) (int, error) {
	if cents > balance {
		return balance, &ShortError{Missing: cents - balance}
	}
	return balance - cents, nil
}
