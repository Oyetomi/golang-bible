package money_test

import (
	"errors"
	"math"
	"testing"

	"meridian/internal/money"
)

// of returns an amount for a test that is about something else.
func of(t *testing.T, minor int64, currency string) money.Money {
	t.Helper()
	m, err := money.New(minor, currency)
	if err != nil {
		t.Fatalf("New(%d, %q) returned the error %v; want none", minor, currency, err)
	}
	return m
}

func TestMoney(t *testing.T) {
	t.Run("an amount keeps its number and its currency", func(t *testing.T) {
		for _, minor := range []int64{4250, 0, -4250, math.MaxInt64, math.MinInt64} {
			if m := of(t, minor, "USD"); m.Minor() != minor || m.Currency() != "USD" {
				t.Errorf("New(%d, USD) returned %d %s; want the same", minor, m.Minor(), m.Currency())
			}
		}
	})
	t.Run("a currency that isn't on the list is refused with ErrUnknownCurrency", func(t *testing.T) {
		for _, currency := range []string{"ZZZ", "usd", "US", " USD", "", "BGN", "XAU"} {
			m, err := money.New(4250, currency)
			if !errors.Is(err, money.ErrUnknownCurrency) || m != (money.Money{}) {
				t.Errorf("New(4250, %q) returned %d %s and the error %v; want no amount and ErrUnknownCurrency", currency, m.Minor(), m.Currency(), err)
			}
		}
	})
	t.Run("two amounts are the same when number and currency are", func(t *testing.T) {
		if of(t, 4250, "USD") != of(t, 4250, "USD") {
			t.Error("4250 USD == 4250 USD is false; want true")
		}
		if of(t, 4250, "USD") == of(t, 4250, "JPY") {
			t.Error("4250 USD == 4250 JPY is true; want false")
		}
	})
}

func TestArithmetic(t *testing.T) {
	const most, least = math.MaxInt64, math.MinInt64
	add := func(a, b money.Money) (money.Money, error) { return a.Add(b) }
	sub := func(a, b money.Money) (money.Money, error) { return a.Sub(b) }
	t.Run("Add and Sub give the right number, up to the last one that fits", func(t *testing.T) {
		for _, tc := range []struct {
			what       string
			do         func(a, b money.Money) (money.Money, error)
			a, b, want int64
		}{
			{"Add", add, 4250, 750, 5000}, {"Add", add, 4250, -5000, -750}, {"Add", add, most - 1, 1, most},
			{"Add", add, least + 1, -1, least}, {"Add", add, most, least, -1}, {"Add", add, most, 0, most},
			{"Sub", sub, 4250, 750, 3500}, {"Sub", sub, 750, 4250, -3500}, {"Sub", sub, least + 1, 1, least},
			{"Sub", sub, -1, least, most}, {"Sub", sub, most, most, 0}, {"Sub", sub, least, 0, least},
		} {
			got, err := tc.do(of(t, tc.a, "USD"), of(t, tc.b, "USD"))
			if err != nil || got != of(t, tc.want, "USD") {
				t.Errorf("%s of %d and %d returned %d %s and the error %v; want %d USD", tc.what, tc.a, tc.b, got.Minor(), got.Currency(), err, tc.want)
			}
		}
	})
	t.Run("a result that doesn't fit is refused with ErrTooLarge, and never wraps around", func(t *testing.T) {
		for _, tc := range []struct {
			what string
			do   func(a, b money.Money) (money.Money, error)
			a, b int64
		}{
			{"Add", add, most, 1}, {"Add", add, 1, most}, {"Add", add, most, most}, {"Add", add, least, -1}, {"Add", add, least, least},
			{"Sub", sub, least, 1}, {"Sub", sub, most, -1}, {"Sub", sub, 0, least}, {"Sub", sub, -2, most},
		} {
			got, err := tc.do(of(t, tc.a, "USD"), of(t, tc.b, "USD"))
			if !errors.Is(err, money.ErrTooLarge) || got != (money.Money{}) {
				t.Errorf("%s of %d and %d returned %d and the error %v; want no amount and ErrTooLarge", tc.what, tc.a, tc.b, got.Minor(), err)
			}
		}
	})
	t.Run("dollars and yen can't be added, subtracted or compared", func(t *testing.T) {
		usd, jpy := of(t, 4250, "USD"), of(t, 4250, "JPY")
		sum, err := usd.Add(jpy)
		if !errors.Is(err, money.ErrCurrencies) || sum != (money.Money{}) {
			t.Errorf("Add returned %d %s and the error %v; want no amount and ErrCurrencies", sum.Minor(), sum.Currency(), err)
		}
		if rest, err := usd.Sub(jpy); !errors.Is(err, money.ErrCurrencies) || rest != (money.Money{}) {
			t.Errorf("Sub returned %d %s and the error %v; want no amount and ErrCurrencies", rest.Minor(), rest.Currency(), err)
		}
		if _, err := usd.Cmp(jpy); !errors.Is(err, money.ErrCurrencies) {
			t.Errorf("Cmp returned the error %v; want ErrCurrencies", err)
		}
	})
	t.Run("Cmp says which amount is more", func(t *testing.T) {
		for _, tc := range []struct {
			a, b int64
			want int
		}{{4250, 5000, -1}, {5000, 4250, 1}, {4250, 4250, 0}, {-1, 0, -1}, {most, least, 1}} {
			if got, err := of(t, tc.a, "USD").Cmp(of(t, tc.b, "USD")); err != nil || got != tc.want {
				t.Errorf("%d compared with %d is %d (error: %v); want %d", tc.a, tc.b, got, err, tc.want)
			}
		}
	})
	t.Run("the zero value is no amount, and can't slip into a sum", func(t *testing.T) {
		var forgotten money.Money
		if sum, err := of(t, 4250, "USD").Add(forgotten); err == nil {
			t.Errorf("4250 USD plus an amount that somebody forgot is %d %s, without an error; want one", sum.Minor(), sum.Currency())
		}
		if got := forgotten.String(); got != "no amount" {
			t.Errorf("the zero value prints as %q; want %q", got, "no amount")
		}
	})
}

func TestPrint(t *testing.T) {
	t.Run("the point goes where the currency has it", func(t *testing.T) {
		for _, tc := range []struct {
			minor    int64
			currency string
			want     string
		}{
			{4250, "USD", "42.50 USD"}, {4250, "JPY", "4250 JPY"}, {4250, "KWD", "4.250 KWD"},
			{5, "USD", "0.05 USD"}, {0, "USD", "0.00 USD"}, {0, "JPY", "0 JPY"},
		} {
			if got := of(t, tc.minor, tc.currency).String(); got != tc.want {
				t.Errorf("%d in %s prints as %q; want %q", tc.minor, tc.currency, got, tc.want)
			}
		}
	})
	t.Run("an amount below zero has one minus sign, in front", func(t *testing.T) {
		for minor, want := range map[int64]string{-5: "-0.05 USD", -4250: "-42.50 USD", -100: "-1.00 USD"} {
			if got := of(t, minor, "USD").String(); got != want {
				t.Errorf("%d cents print as %q; want %q", minor, got, want)
			}
		}
	})
	t.Run("the largest and the smallest amount keep every digit", func(t *testing.T) {
		for minor, want := range map[int64]string{math.MaxInt64: "92233720368547758.07 USD", math.MinInt64: "-92233720368547758.08 USD"} {
			if got := of(t, minor, "USD").String(); got != want {
				t.Errorf("%d cents print as %q; want %q", minor, got, want)
			}
		}
	})
}
