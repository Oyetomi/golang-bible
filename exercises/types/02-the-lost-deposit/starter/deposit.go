package deposit

type Account struct {
	Cents int
}

// Deposit adds money. It reports whether the deposit was accepted.
func (a Account) Deposit(cents int) bool {
	// TODO: change the caller's account, and refuse amounts that aren't positive.
	a.Cents += cents
	return true
}
