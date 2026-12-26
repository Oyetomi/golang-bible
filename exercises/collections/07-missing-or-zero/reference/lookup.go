package lookup

import "fmt"

// Describe explains the state of a customer's account.
func Describe(accounts map[string]int, name string) string {
	balance, ok := accounts[name]
	if !ok {
		return "no such account"
	}
	if balance == 0 {
		return "empty"
	}
	return fmt.Sprintf("%d cents", balance)
}
