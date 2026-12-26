package ledger

// FirstRefused returns the position of the first payment the balance can't
// cover, or -1 when all of them fit.
func FirstRefused(balance int, payments []int) int {
	// TODO: skip cancelled payments, stop at the first that doesn't fit.
	return -1
}
