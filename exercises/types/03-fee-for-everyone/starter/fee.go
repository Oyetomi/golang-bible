package fee

type Account struct {
	Owner string
	Cents int
}

// Charge takes the fee off every account in the slice.
func Charge(accounts []Account, feeCents int) {
	for _, a := range accounts {
		a.Cents -= feeCents
	}
}
