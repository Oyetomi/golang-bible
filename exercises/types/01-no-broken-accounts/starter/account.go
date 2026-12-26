package account

type Account struct {
	Owner string
	Cents int
}

// New builds an account, or explains why it can't.
func New(owner string, cents int) (Account, error) {
	// TODO: refuse an empty owner and a negative balance.
	return Account{Owner: owner, Cents: cents}, nil
}
