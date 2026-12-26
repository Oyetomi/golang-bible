package money_test

import (
	"errors"
	"testing"

	"meridian/internal/money"
)

func TestRestore(t *testing.T) {
	t.Run("an amount in a currency that's gone can be read, compared and added", func(t *testing.T) {
		for _, currency := range []string{"BGN", "ZZZ", "usd"} {
			m, err := money.Restore(4250, currency)
			if err != nil || m.Minor() != 4250 || m.Currency() != currency {
				t.Errorf("Restore(4250, %q) returned %d %s and the error %v; want the same amount", currency, m.Minor(), m.Currency(), err)
				continue
			}
			twice, err := m.Add(m)
			if more, cmpErr := twice.Cmp(m); err != nil || cmpErr != nil || twice.Minor() != 8500 || more != 1 {
				t.Errorf("4250 %s and 4250 %[1]s make %d, which is %d beside one of them (errors: %v, %v); want 8500 and 1", currency, twice.Minor(), more, err, cmpErr)
			}
		}
	})
	t.Run("when we can't know where the point goes, printing doesn't guess", func(t *testing.T) {
		m, err := money.Restore(4250, "BGN")
		if err != nil {
			t.Fatal(err)
		}
		if got, want := m.String(), "4250 of the smallest unit of BGN"; got != want {
			t.Errorf("4250 BGN print as %q; want %q", got, want)
		}
	})
	t.Run("a restored amount is the same value as a new one", func(t *testing.T) {
		if m, err := money.Restore(4250, "USD"); err != nil || m != of(t, 4250, "USD") {
			t.Errorf("Restore(4250, USD) returned %v and the error %v; want what New returns", m, err)
		}
	})
	t.Run("an amount without a currency was never one", func(t *testing.T) {
		for _, currency := range []string{"", "  "} {
			if m, err := money.Restore(4250, currency); err == nil || m != (money.Money{}) {
				t.Errorf("Restore(4250, %q) returned %d %q and the error %v; want no amount and an error", currency, m.Minor(), m.Currency(), err)
			}
		}
	})
	t.Run("New is as strict as before", func(t *testing.T) {
		if _, err := money.New(4250, "BGN"); !errors.Is(err, money.ErrUnknownCurrency) {
			t.Errorf("New(4250, BGN) returned the error %v; want ErrUnknownCurrency", err)
		}
	})
}
