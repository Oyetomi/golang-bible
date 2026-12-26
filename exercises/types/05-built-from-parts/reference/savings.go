package savings

type Account struct {
	Owner string
	Cents int
}

func (a *Account) Deposit(cents int) { a.Cents += cents }

type Savings struct {
	Account
	Percent int
}

// Open returns a savings account.
func Open(owner string, percent int) *Savings {
	return &Savings{Account: Account{Owner: owner}, Percent: percent}
}

// AddInterest deposits one year of interest, rounded down.
func (s *Savings) AddInterest() {
	s.Deposit(s.Cents * s.Percent / 100)
}
