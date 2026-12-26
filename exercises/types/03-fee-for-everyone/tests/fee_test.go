package fee

import (
	"slices"
	"testing"
)

func TestCharge(t *testing.T) {
	t.Run("every account in the list is charged", func(t *testing.T) {
		accounts := []Account{{"Ada", 500}, {"Bob", 200}}
		Charge(accounts, 50)
		if want := []Account{{"Ada", 450}, {"Bob", 150}}; !slices.Equal(accounts, want) {
			t.Errorf("after Charge, the accounts are %v, want %v", accounts, want)
		}
	})
	t.Run("an empty list is fine", func(t *testing.T) {
		Charge(nil, 50)
	})
}
