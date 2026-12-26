package lookup

import "fmt"

// Describe explains the state of a customer's account.
func Describe(accounts map[string]int, name string) string {
	// TODO: tell a missing account from an empty one.
	balance := accounts[name]
	return fmt.Sprintf("%d cents", balance)
}
