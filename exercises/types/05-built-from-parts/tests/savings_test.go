package savings

import (
	"reflect"
	"testing"
)

// These helpers go through an interface and reflection, so the starter compiles
// before Savings has the methods and fields of an Account.
func deposit(t *testing.T, s any, cents int) {
	t.Helper()
	d, ok := s.(interface{ Deposit(int) })
	if !ok {
		t.Fatal("Savings has no Deposit method yet; embedding Account provides it")
	}
	d.Deposit(cents)
}

func balance(t *testing.T, s *Savings) int64 {
	t.Helper()
	f := reflect.ValueOf(s).Elem().FieldByName("Cents")
	if !f.IsValid() {
		t.Fatal("Savings has no Cents field yet; embedding Account provides it")
	}
	return f.Int()
}

func TestSavings(t *testing.T) {
	t.Run("Account is embedded", func(t *testing.T) {
		f, ok := reflect.TypeFor[Savings]().FieldByName("Account")
		if !ok || !f.Anonymous {
			t.Error("Savings should contain Account as an embedded field, written without a name")
		}
	})
	t.Run("a savings account takes deposits", func(t *testing.T) {
		s := Open("Ada", 5)
		deposit(t, s, 1000)
		if got := balance(t, s); got != 1000 {
			t.Errorf("after a deposit of 1000 the balance is %d", got)
		}
	})
	t.Run("a year of interest is added", func(t *testing.T) {
		s := Open("Ada", 5)
		deposit(t, s, 1000)
		s.AddInterest()
		if got := balance(t, s); got != 1050 {
			t.Errorf("1000 cents at 5%% became %d, want 1050", got)
		}
	})
	t.Run("part of a cent is rounded down", func(t *testing.T) {
		s := Open("Ada", 5)
		deposit(t, s, 199)
		s.AddInterest()
		if got := balance(t, s); got != 208 {
			t.Errorf("199 cents at 5%% became %d, want 208", got)
		}
	})
}
