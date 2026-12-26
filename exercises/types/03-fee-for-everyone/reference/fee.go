package fee

type Account struct {
	Owner string
	Cents int
}

// Charge takes the fee off every account in the slice.
func Charge(accounts []Account, feeCents int) {
	for i := range accounts {
		accounts[i].Cents -= feeCents
	}
}
