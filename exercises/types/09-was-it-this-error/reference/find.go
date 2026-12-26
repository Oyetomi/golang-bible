package find

import (
	"errors"
	"fmt"
)

var ErrNotFound = errors.New("not found")

// Find returns the balance of an account.
func Find(accounts map[string]int, name string) (int, error) {
	cents, ok := accounts[name]
	if !ok {
		return 0, fmt.Errorf("account %s: %w", name, ErrNotFound)
	}
	return cents, nil
}
