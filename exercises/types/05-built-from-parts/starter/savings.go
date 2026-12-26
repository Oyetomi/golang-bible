package savings

type Account struct {
	Owner string
	Cents int
}

func (a *Account) Deposit(cents int) { a.Cents += cents }

type Savings struct {
	// TODO: embed Account here, and delete this field.
	Holder  Account
	Percent int
}

// Open returns a savings account.
func Open(owner string, percent int) *Savings {
	return &Savings{Holder: Account{Owner: owner}, Percent: percent}
}

// AddInterest deposits one year of interest, rounded down.
func (s *Savings) AddInterest() {
	// TODO
}
