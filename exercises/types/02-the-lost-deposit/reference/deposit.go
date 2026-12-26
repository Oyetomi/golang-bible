package deposit

type Account struct {
	Cents int
}

// Deposit adds money. It reports whether the deposit was accepted.
func (a *Account) Deposit(cents int) bool {
	if cents <= 0 {
		return false
	}
	a.Cents += cents
	return true
}
