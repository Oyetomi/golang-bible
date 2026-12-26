package storetest

import (
	"errors"
	"testing"
	"time"

	"meridian/internal/disputes"
)

// earlyCredits checks that a store keeps a dispute and its early credits as one.
func earlyCredits(rule func(name string, check func(t *testing.T, s disputes.Store))) {
	rule("early credits come back with their dispute, in the order in which they were given", func(t *testing.T, s disputes.Store) {
		d, other := add(t, s, NewDispute(t)), add(t, s, NewDispute(t))
		want := d.Stored()
		// Neither the numbers nor the times say which one came first. Clocks are set back.
		for i, id := range []disputes.CreditID{"F-303", "F-301", "F-302"} {
			at := opened.Add(-time.Duration(i) * time.Hour)
			kept, err := s.Update(limit(t), staff, d.ID(), gives(t, id, 1000, at))
			if err != nil {
				t.Fatalf("Update with the credit %s returned the error %v; want none", id, err)
			}
			want.EarlyCredits = append(want.EarlyCredits, disputes.StoredCredit{ID: id, AmountMinor: 1000, Currency: "USD", GivenAt: at})
			want.Version++
			same(t, "Update", kept, want)
			same(t, "Get, after Update,", get(t, s, d.ID()), want)
		}
		same(t, "after three credits for "+string(d.ID())+", Get of "+string(other.ID()), get(t, s, other.ID()), other.Stored())
	})
	rule("the end of a dispute keeps the credits that were given before", func(t *testing.T, s disputes.Store) {
		d := add(t, s, NewDispute(t))
		given, err := s.Update(limit(t), staff, d.ID(), gives(t, "F-301", 2000, opened))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.Update(limit(t), staff, d.ID(), func(d *disputes.Dispute) error { return d.Accept(opened.Add(time.Hour)) }); err != nil {
			t.Fatal(err)
		}
		if got := get(t, s, d.ID()); got.Status() != disputes.Accepted || len(got.EarlyCredits()) != 1 || got.EarlyCredits()[0] != given.EarlyCredits()[0] {
			t.Errorf("a dispute with one credit was accepted, and now it has the status %q and the credits %v; want accepted and %v", got.Status(), got.EarlyCredits(), given.EarlyCredits())
		}
	})
	rule("a new dispute that has credits already is kept with them", func(t *testing.T, s disputes.Store) {
		d := NewDispute(t)
		for _, id := range []disputes.CreditID{"F-302", "F-301"} {
			if err := gives(t, id, 1000, opened)(&d); err != nil {
				t.Fatal(err)
			}
		}
		want := d.Stored()
		added := add(t, s, d)
		want.ID, want.Version = added.ID(), 1
		same(t, "Add", added, want)
		same(t, "Get, after Add,", get(t, s, added.ID()), want)
	})
	rule("a refusal keeps no credit", func(t *testing.T, s disputes.Store) {
		d := add(t, s, NewDispute(t))
		_, err := s.Update(limit(t), staff, d.ID(), func(d *disputes.Dispute) error {
			if err := gives(t, "F-301", 2000, opened)(d); err != nil {
				return err
			}
			return disputes.ErrTooLate // the credit is given, and only then somebody says no
		})
		if !errors.Is(err, disputes.ErrTooLate) {
			t.Errorf("the function returned ErrTooLate, and Update returned the error %v; want ErrTooLate", err)
		}
		same(t, "after the refusal, Get", get(t, s, d.ID()), d.Stored())
	})
	rule("two credits that only fit alone, given at the same moment: one is given, and one refused", func(t *testing.T, s disputes.Store) {
		d := add(t, s, NewDispute(t)) // 42.50 USD
		farah, tove := bothAtOnce(t, s, s, d.ID(), gives(t, "F-301", 2000, opened), gives(t, "F-302", 3000, opened))
		kept := get(t, s, d.ID()).EarlyCredits()
		switch {
		case farah == nil && errors.Is(tove, disputes.ErrTooMuch) && len(kept) == 1 && kept[0].ID() == "F-301":
		case tove == nil && errors.Is(farah, disputes.ErrTooMuch) && len(kept) == 1 && kept[0].ID() == "F-302":
		default:
			t.Errorf("Farah gave 20.00 and got the error %v. Tove gave 30.00 and got the error %v. The dispute is about 42.50 and has the credits %v; want one of them given, and the other one refused with ErrTooMuch", farah, tove, kept)
		}
	})
	rule("fifty people give early credits at once, and exactly those that fit are given", func(t *testing.T, s disputes.Store) {
		Crowd(t, s)
	})
}

// gives returns a change that gives an early credit in dollars.
func gives(t testing.TB, id disputes.CreditID, cents int64, at time.Time) func(*disputes.Dispute) error {
	t.Helper()
	c, err := disputes.NewEarlyCredit(disputes.CreditDetails{ID: id, AmountMinor: cents, Currency: "USD"}, at)
	if err != nil {
		t.Fatalf("NewEarlyCredit(%s, %d) returned the error %v; want none", id, cents, err)
	}
	return func(d *disputes.Dispute) error { return d.GiveEarlyCredit(c) }
}
