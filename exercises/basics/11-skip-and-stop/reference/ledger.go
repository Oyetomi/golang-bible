package ledger

// FirstRefused returns the position of the first payment the balance can't
// cover, or -1 when all of them fit.
func FirstRefused(balance int, payments []int) int {
	for i, amount := range payments {
		if amount == 0 {
			continue
		}
		if amount > balance {
			return i
		}
		balance -= amount
	}
	return -1
}
