package disputes_test

import (
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"meridian/internal/disputes"
)

// earlyCredit returns a credit that nobody has given yet.
func earlyCredit(t *testing.T, id disputes.CreditID, cents int64, currency string) disputes.EarlyCredit {
	t.Helper()
	c, err := disputes.NewEarlyCredit(disputes.CreditDetails{ID: id, AmountMinor: cents, Currency: currency}, later)
	if err != nil {
		t.Fatalf("NewEarlyCredit(%s, %d, %s) returned the error %v; want none", id, cents, currency, err)
	}
	return c
}

// give gives a credit in dollars that has to be fine.
func give(t *testing.T, d *disputes.Dispute, id disputes.CreditID, cents int64) {
	t.Helper()
	if err := d.GiveEarlyCredit(earlyCredit(t, id, cents, "USD")); err != nil {
		t.Fatalf("GiveEarlyCredit of %d cents returned the error %v; want none. Before it there were %v, and the dispute is about %d", cents, err, given(*d), d.Amount().Minor())
	}
}

// given returns the credits of d as text, such as F-301: 2000 USD.
func given(d disputes.Dispute) []string {
	list := []string{}
	for _, c := range d.EarlyCredits() {
		list = append(list, string(c.ID())+": "+c.Amount().String())
	}
	return list
}

func wantGiven(t *testing.T, what string, d disputes.Dispute, want ...string) {
	t.Helper()
	if got := given(d); !slices.Equal(got, want) {
		t.Errorf("%s, the early credits are %q; want %q", what, got, want)
	}
}

func TestEarlyCredits(t *testing.T) {
	refused := func(t *testing.T, d disputes.Dispute, c disputes.EarlyCredit, want error) {
		t.Helper()
		before := d
		if err := d.GiveEarlyCredit(c); !errors.Is(err, want) {
			t.Errorf("a dispute with the status %q about %v has the early credits %q. One of %v returned the error: %v\nwant: %v", before.Status(), before.Amount(), given(before), c.Amount(), err, want)
		}
		wantSame(t, before, d)
	}

	t.Run("two credits that fit are both given, in that order", func(t *testing.T) {
		d := waiting(t)
		give(t, &d, "F-301", 2000)
		give(t, &d, "F-302", 1000)
		wantGiven(t, "afterwards", d, "F-301: 20.00 USD", "F-302: 10.00 USD")
		if at := d.EarlyCredits()[0].GivenAt(); !at.Equal(later) || at.Location() != time.UTC {
			t.Errorf("the first one was given at %v; want %v", at, later)
		}
	})
	t.Run("two credits that each fit alone can be too much together", func(t *testing.T) {
		d := waiting(t)
		give(t, &d, "F-301", 2000)
		refused(t, d, earlyCredit(t, "F-302", 3000, "USD"), disputes.ErrTooMuch)
	})
	t.Run("all of the disputed money is fine, and one cent more is too much", func(t *testing.T) {
		d := waiting(t)
		give(t, &d, "F-301", 2000)
		give(t, &d, "F-302", 1000)
		refused(t, d, earlyCredit(t, "F-303", 1251, "USD"), disputes.ErrTooMuch)
		give(t, &d, "F-303", 1250)
		refused(t, d, earlyCredit(t, "F-304", 1, "USD"), disputes.ErrTooMuch)
		refused(t, waiting(t), earlyCredit(t, "F-301", 4251, "USD"), disputes.ErrTooMuch)
	})
	t.Run("a credit can be given until the outcome is known, and not after it", func(t *testing.T) {
		for status, want := range map[disputes.Status]error{
			disputes.NeedsEvidence: nil,
			disputes.EvidenceSent:  nil,
			disputes.Accepted:      disputes.ErrAlreadyAccepted,
			disputes.Won:           disputes.ErrAlreadyDecided,
			disputes.Lost:          disputes.ErrAlreadyDecided,
		} {
			d, c := at(t, status), earlyCredit(t, "F-301", 2000, "USD")
			if want != nil {
				refused(t, d, c, want)
			} else if err := d.GiveEarlyCredit(c); err != nil || d.Status() != status {
				t.Errorf("GiveEarlyCredit with the status %q returned the error %v, and then the status was %q; want no error and the same status", status, err, d.Status())
			}
		}
	})
	t.Run("a credit in another currency is refused, however small it is", func(t *testing.T) {
		d := waiting(t)
		refused(t, d, earlyCredit(t, "F-301", 1, "EUR"), disputes.ErrOtherCurrency)
		give(t, &d, "F-301", 2000)
		refused(t, d, earlyCredit(t, "F-302", 1, "EUR"), disputes.ErrOtherCurrency)
	})
	t.Run("whoever gets the list of credits can't change the dispute with it", func(t *testing.T) {
		d := waiting(t)
		give(t, &d, "F-301", 2000)
		list := d.EarlyCredits()
		list[0] = disputes.EarlyCredit{}
		wantGiven(t, "after somebody changed the list that EarlyCredits returned", d, "F-301: 20.00 USD")
	})
	t.Run("two copies of a dispute don't write over each other's credits", func(t *testing.T) {
		d := waiting(t)
		for _, id := range []disputes.CreditID{"F-301", "F-302", "F-303"} {
			give(t, &d, id, 100)
			one, two := d, d
			give(t, &one, "F-401", 200)
			give(t, &two, "F-402", 300)
			if got := given(one); got[len(got)-1] != "F-401: 2.00 USD" {
				t.Errorf("one copy got the credit F-401 of 2.00, then another copy got F-402 of 3.00, and now the last credit of the first copy is %q; want F-401", got[len(got)-1])
			}
		}
	})
}

func TestNewEarlyCredit(t *testing.T) {
	t.Run("everything that's wrong with a credit is said at once", func(t *testing.T) {
		c, err := disputes.NewEarlyCredit(disputes.CreditDetails{ID: " ", AmountMinor: 0, Currency: "usd"}, later)
		var problem *disputes.Error
		if !errors.As(err, &problem) || problem.Kind != disputes.KindInvalid {
			t.Fatalf("a credit without a number, of 0 usd, returned the error %v; want one that says it's invalid", err)
		}
		var fields []string
		for _, f := range problem.Fields {
			fields = append(fields, f.Field)
		}
		if want := []string{"id", "currency", "amount_cents"}; !slices.Equal(fields, want) || !reflect.ValueOf(c).IsZero() {
			t.Errorf("the error names %q; want %q and no credit", fields, want)
		}
	})
}
