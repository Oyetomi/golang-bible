package deposit

import "testing"

func TestDeposit(t *testing.T) {
	t.Run("the caller's account changes", func(t *testing.T) {
		a := Account{Cents: 500}
		if ok := a.Deposit(200); !ok || a.Cents != 700 {
			t.Errorf("after Deposit(200) = %v, the account has %d cents, want true and 700", ok, a.Cents)
		}
	})
	for name, cents := range map[string]int{"a deposit of nothing is refused": 0, "a negative deposit is refused": -50} {
		t.Run(name, func(t *testing.T) {
			a := Account{Cents: 500}
			if ok := a.Deposit(cents); ok || a.Cents != 500 {
				t.Errorf("after Deposit(%d) = %v, the account has %d cents, want false and 500", cents, ok, a.Cents)
			}
		})
	}
}
