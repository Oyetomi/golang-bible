// Package storetest holds what every disputes.Store promises, as one test. Each
// store runs it, so the service can't tell them apart.
package storetest

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"sync"
	"testing"
	"time"

	"meridian/internal/disputes"
)

var (
	staff = disputes.Caller{Staff: true}
	acme  = disputes.Caller{MerchantID: "M-4"}
)

// Run checks the store that empty returns. It calls empty once for each rule and
// wants an empty store every time.
func Run(t *testing.T, empty func(t *testing.T) disputes.Store) {
	rule := func(name string, check func(t *testing.T, s disputes.Store)) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			check(t, empty(t))
		})
	}
	rule("ids count up from D-1", func(t *testing.T, s disputes.Store) {
		for _, want := range []disputes.ID{"D-1", "D-2", "D-3"} {
			if d := add(t, s, NewDispute(t)); d.ID() != want {
				t.Errorf("Add gave the id %q; want %q", d.ID(), want)
			}
		}
	})
	rule("Get returns everything that Add was given", func(t *testing.T, s disputes.Store) {
		d := NewDispute(t)
		want := d.Stored()
		want.ID, want.Version = add(t, s, d).ID(), 1
		same(t, "Get, after Add,", get(t, s, want.ID), want)
	})
	rule("Get returns the same dispute as Add did, to the last digit of the time", func(t *testing.T, s disputes.Store) {
		// Go counts nanoseconds. A store may keep fewer digits, but then it says so.
		at := opened.Add(123456789 * time.Nanosecond)
		added := add(t, s, open(t, at, "M-4", "P-88"))
		same(t, "Get", get(t, s, added.ID()), added.Stored())
		if off := at.Sub(added.OpenedAt()); off < 0 || off >= time.Microsecond {
			t.Errorf("opened at %v, kept as %v; a store may cut off less than a microsecond, and never round up", at, added.OpenedAt())
		}
	})
	rule("times come back in UTC", func(t *testing.T, s disputes.Store) {
		d := get(t, s, add(t, s, NewDispute(t)).ID())
		if d.OpenedAt().Location() != time.UTC || d.EvidenceDueAt().Location() != time.UTC {
			t.Errorf("Get returned opened %v and due %v; want both in UTC", d.OpenedAt(), d.EvidenceDueAt())
		}
	})
	rule("Update keeps the change, only for that dispute, and returns what it kept", func(t *testing.T, s disputes.Store) {
		d, other := add(t, s, NewDispute(t)), add(t, s, NewDispute(t))
		mine := d
		send(t, &mine)
		if got := get(t, s, d.ID()); got.Evidence() != "" {
			t.Errorf("before Update, Get already returned the evidence %q; a caller must get a copy", got.Evidence())
		}
		want := mine.Stored()
		want.Version = 2 // the store counts, and not the rule
		kept, err := s.Update(limit(t), staff, d.ID(), func(d *disputes.Dispute) error {
			return d.SendEvidence(mine.Evidence(), mine.OpenedAt().Add(time.Hour))
		})
		if err != nil {
			t.Fatalf("Update returned the error %v; want none", err)
		}
		same(t, "Update", kept, want)
		same(t, "Get, after Update,", get(t, s, d.ID()), want)
		same(t, fmt.Sprintf("after Update of %s, Get of %s", d.ID(), other.ID()), get(t, s, other.ID()), other.Stored())
	})
	rule("an accepted dispute keeps the time when it ended", func(t *testing.T, s disputes.Store) {
		d := add(t, s, NewDispute(t))
		ended := d.OpenedAt().Add(48*time.Hour + 123456789*time.Nanosecond)
		kept, err := s.Update(limit(t), staff, d.ID(), func(d *disputes.Dispute) error { return d.Accept(ended) })
		if err != nil {
			t.Fatalf("Update returned the error %v; want none", err)
		}
		same(t, "Get, after Update,", get(t, s, d.ID()), kept.Stored())
		if off := ended.Sub(kept.ClosedAt()); kept.Status() != disputes.Accepted || off < 0 || off >= time.Microsecond || kept.ClosedAt().Location() != time.UTC {
			t.Errorf("a dispute that was accepted at %v came back with the status %q, closed at %v; want accepted, and that time in UTC, to the microsecond", ended, kept.Status(), kept.ClosedAt())
		}
	})
	rule("a dispute that was won or lost keeps its evidence and the time when it ended", func(t *testing.T, s disputes.Store) {
		for status, end := range map[disputes.Status]func(*disputes.Dispute, time.Time) error{
			disputes.Won: (*disputes.Dispute).Win, disputes.Lost: (*disputes.Dispute).Lose,
		} {
			d := add(t, s, NewDispute(t))
			var want disputes.Stored
			if _, err := s.Update(limit(t), staff, d.ID(), func(d *disputes.Dispute) error {
				send(t, d)
				err := end(d, opened.AddDate(0, 0, 20))
				want = d.Stored()
				return err
			}); err != nil {
				t.Fatalf("Update to %q returned the error %v; want none", status, err)
			}
			want.Version = 2
			same(t, fmt.Sprintf("after Update to %q, Get", status), get(t, s, d.ID()), want)
		}
	})
	rule("each change raises the version by one, and a refusal doesn't", func(t *testing.T, s disputes.Store) {
		d := add(t, s, NewDispute(t))
		for want := int64(2); want <= 4; want++ {
			kept, err := s.Update(limit(t), staff, d.ID(), func(*disputes.Dispute) error { return nil })
			if err != nil || kept.Version() != want {
				t.Errorf("Update returned version %d and the error %v; want version %d", kept.Version(), err, want)
			}
			_, _ = s.Update(limit(t), staff, d.ID(), func(*disputes.Dispute) error { return disputes.ErrTooLate })
			if got := get(t, s, d.ID()).Version(); got != want {
				t.Errorf("after a refusal, Get returned version %d; want %d, as before", got, want)
			}
		}
	})
	rule("a refusal comes back as it is, and changes nothing", func(t *testing.T, s disputes.Store) {
		d := add(t, s, NewDispute(t))
		_, err := s.Update(limit(t), staff, d.ID(), func(d *disputes.Dispute) error {
			send(t, d) // the dispute has changed, and only then somebody says no
			return disputes.ErrTooLate
		})
		if !errors.Is(err, disputes.ErrTooLate) {
			t.Errorf("the function returned ErrTooLate, and Update returned the error %v; want ErrTooLate", err)
		}
		same(t, "after the refusal, Get", get(t, s, d.ID()), d.Stored())
	})
	rule("a dispute that was never opened isn't kept", func(t *testing.T, s disputes.Store) {
		if d, err := s.Add(limit(t), disputes.Dispute{}); err == nil || disputes.KindOf(err) != disputes.KindBroken {
			t.Errorf("Add of the empty dispute returned %q and the error %v; want an error that is our own trouble", d.ID(), err)
		}
	})
	rule("a change can't put another dispute in the place of this one", func(t *testing.T, s disputes.Store) {
		d, other := add(t, s, NewDispute(t)), add(t, s, open(t, opened, "M-5", "P-90"))
		older := d
		kept, err := s.Update(limit(t), staff, d.ID(), func(d *disputes.Dispute) error { send(t, d); return nil })
		if err != nil {
			t.Fatal(err)
		}
		for what, wrong := range map[string]disputes.Dispute{"another dispute": other, "an older copy of the same dispute": older, "the empty dispute": {}} {
			_, err := s.Update(limit(t), staff, d.ID(), func(d *disputes.Dispute) error {
				*d = wrong
				return nil
			})
			if err == nil {
				t.Errorf("the function put %s in the place of %s, and Update returned no error", what, d.ID())
			}
			same(t, "after that, Get", get(t, s, d.ID()), kept.Stored())
			same(t, "after that, Get", get(t, s, other.ID()), other.Stored())
		}
	})
	rule("when two people send evidence at the same moment, one is accepted and one refused", func(t *testing.T, s disputes.Store) {
		OnlyOneSends(t, s, s)
	})
	rule("when evidence comes while the merchant gives up, only one of the two counts", func(t *testing.T, s disputes.Store) {
		d := add(t, s, NewDispute(t))
		now := d.OpenedAt().Add(time.Hour)
		gaveUp, sent := bothAtOnce(t, s, s, d.ID(),
			func(d *disputes.Dispute) error { return d.Accept(now) },
			func(d *disputes.Dispute) error { return d.SendEvidence("courier record", now) })
		kept := get(t, s, d.ID())
		switch {
		case gaveUp == nil && errors.Is(sent, disputes.ErrAlreadyAccepted) && kept.Status() == disputes.Accepted:
		case sent == nil && errors.Is(gaveUp, disputes.ErrAlreadySent) && kept.Status() == disputes.EvidenceSent:
		default:
			t.Errorf("giving up returned the error %v, sending evidence returned the error %v, and the status is %q; want one of the two to count, and the other one refused", gaveUp, sent, kept.Status())
		}
	})
	rule("an id that no dispute has is ErrNotFound", func(t *testing.T, s disputes.Store) {
		add(t, s, NewDispute(t))
		for _, id := range []disputes.ID{"D-99", "D-01", "d-1", "1", "", "D-1 "} {
			if d, err := s.Get(t.Context(), staff, id); !errors.Is(err, disputes.ErrNotFound) {
				t.Errorf("Get(%q) returned %q and the error %v; want ErrNotFound", id, d.ID(), err)
			}
		}
		_, err := s.Update(limit(t), staff, "D-99", func(*disputes.Dispute) error {
			t.Error("Update called the function for D-99, which no dispute has")
			return nil
		})
		if !errors.Is(err, disputes.ErrNotFound) {
			t.Errorf("Update of D-99, which no dispute has, returned the error %v; want ErrNotFound", err)
		}
	})
	rule("a merchant finds its own dispute, and somebody else's isn't there", func(t *testing.T, s disputes.Store) {
		mine, theirs := add(t, s, NewDispute(t)), add(t, s, open(t, opened, "M-5", "P-90"))
		if got, err := s.Get(t.Context(), acme, mine.ID()); err != nil || got.ID() != mine.ID() {
			t.Errorf("M-4 asked for its own %s and got %q and the error %v; want the dispute", mine.ID(), got.ID(), err)
		}
		if _, err := s.Update(limit(t), acme, mine.ID(), func(*disputes.Dispute) error { return nil }); err != nil {
			t.Errorf("M-4 changed its own %s and got the error %v; want none", mine.ID(), err)
		}
		hidden(t, s, "M-4", acme, theirs)
	})
	rule("somebody that we don't know finds nothing", func(t *testing.T, s disputes.Store) {
		hidden(t, s, "the empty caller", disputes.Caller{}, add(t, s, NewDispute(t)))
	})
	rule("fifty requests at once each get their own dispute", func(t *testing.T, s disputes.Store) {
		ids := make([]disputes.ID, 50)
		var wg sync.WaitGroup
		for i := range ids {
			wg.Go(func() {
				payment := disputes.PaymentID(fmt.Sprintf("P-%d", i))
				d, err := disputes.Open(details("M-4", payment), opened)
				if err != nil {
					t.Error(err)
					return
				}
				kept, err := s.Add(t.Context(), d)
				if err != nil {
					t.Errorf("Add returned the error %v; want none", err)
					return
				}
				ids[i] = kept.ID()
				if got, err := s.Get(t.Context(), staff, kept.ID()); err != nil || got.PaymentID() != payment {
					t.Errorf("Get(%q) returned payment %q and the error %v; want payment %q", kept.ID(), got.PaymentID(), err, payment)
				}
			})
		}
		wg.Wait()
		slices.Sort(ids)
		if n := len(slices.Compact(ids)); n != 50 {
			t.Errorf("50 calls of Add gave %d different ids", n)
		}
	})
	earlyCredits(rule)
	rounds(rule)
}

// hidden checks that a dispute looks to this caller like one that doesn't exist.
func hidden(t testing.TB, s disputes.Store, who string, caller disputes.Caller, d disputes.Dispute) {
	t.Helper()
	nothing := func(asked string, got disputes.Dispute, err error) {
		t.Helper()
		if !errors.Is(err, disputes.ErrNotFound) || !reflect.ValueOf(got).IsZero() {
			t.Errorf("%s %s %s, which belongs to %s, and got a dispute of %q and the error %v; want nothing and ErrNotFound", who, asked, d.ID(), d.MerchantID(), got.MerchantID(), err)
		}
	}
	got, err := s.Get(t.Context(), caller, d.ID())
	nothing("asked for", got, err)
	got, err = s.Update(limit(t), caller, d.ID(), func(*disputes.Dispute) error {
		t.Errorf("%s wanted to change %s, which belongs to %s, and Update handed it out", who, d.ID(), d.MerchantID())
		return nil
	})
	nothing("wanted to change", got, err)
}

// OnlyOneSends lets Ana and Ben send evidence for one dispute at the same moment.
// Ana goes through the store a and Ben through b. Those can be the same store, or
// the stores of two programs with one database.
func OnlyOneSends(t *testing.T, a, b disputes.Store) {
	t.Helper()
	d := add(t, a, NewDispute(t))
	sends := func(text string) func(*disputes.Dispute) error {
		return func(d *disputes.Dispute) error { return d.SendEvidence(text, d.OpenedAt().Add(time.Hour)) }
	}
	ana, ben := bothAtOnce(t, a, b, d.ID(), sends("from Ana"), sends("from Ben"))
	kept := get(t, a, d.ID()).Evidence()
	switch {
	case ana == nil && errors.Is(ben, disputes.ErrAlreadySent) && kept == "from Ana":
	case ben == nil && errors.Is(ana, disputes.ErrAlreadySent) && kept == "from Ben":
	case ana == nil && ben == nil:
		t.Errorf("Ana and Ben were both told that their evidence was accepted, and only the text %q is there; want one of them refused", kept)
	default:
		t.Errorf("Ana got the error %v, Ben got the error %v, and the text %q is there; want one accepted, the other one refused with ErrAlreadySent, and the accepted text kept", ana, ben, kept)
	}
}

// bothAtOnce changes one dispute twice and returns both errors. The first change
// stops in the middle and lets the second one pass. That one is either through at
// once, or the store makes it wait. A second is enough to tell. So the order is
// always the bad one, and a store that lets it happen can't be lucky.
func bothAtOnce(t testing.TB, a, b disputes.Store, id disputes.ID, first, second func(*disputes.Dispute) error) (errFirst, errSecond error) {
	t.Helper()
	ctx := limit(t)
	done := make(chan struct{})
	started := false // a store may call the function again
	_, errFirst = a.Update(ctx, staff, id, func(d *disputes.Dispute) error {
		if !started {
			started = true
			go func() {
				defer close(done)
				_, errSecond = b.Update(ctx, staff, id, second)
			}()
			select {
			case <-done:
			case <-time.After(time.Second):
			}
		}
		return first(d)
	})
	if !started {
		t.Fatalf("Update never called the function, and returned the error %v", errFirst)
	}
	<-done
	return errFirst, errSecond
}

// limit ends a store that hangs, such as a transaction that waits for itself.
func limit(t testing.TB) context.Context {
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	t.Cleanup(cancel)
	return ctx
}

// opened is the moment when the disputes in these tests open.
var opened = time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC)

// NewDispute returns a dispute that waits for evidence and that no store knows yet.
// It comes from Open, because nobody outside the rules can make one by hand.
func NewDispute(t testing.TB) disputes.Dispute {
	t.Helper()
	return open(t, opened, "M-4", "P-88")
}

func open(t testing.TB, at time.Time, merchant disputes.MerchantID, payment disputes.PaymentID) disputes.Dispute {
	t.Helper()
	d, err := disputes.Open(details(merchant, payment), at)
	if err != nil {
		t.Fatalf("Open returned the error %v; want none", err)
	}
	return d
}

func details(merchant disputes.MerchantID, payment disputes.PaymentID) disputes.Details {
	return disputes.Details{MerchantID: merchant, PaymentID: payment, AmountMinor: 4250, Currency: "USD", Reason: "goods_not_received"}
}

func add(t testing.TB, s disputes.Store, d disputes.Dispute) disputes.Dispute {
	t.Helper()
	kept, err := s.Add(t.Context(), d)
	if err != nil {
		t.Fatalf("Add returned the error %v; want none", err)
	}
	return kept
}

func get(t testing.TB, s disputes.Store, id disputes.ID) disputes.Dispute {
	t.Helper()
	d, err := s.Get(t.Context(), staff, id)
	if err != nil {
		t.Fatalf("Get(%q) returned the error %v; want none", id, err)
	}
	return d
}

// send applies the rule, so that the store gets a dispute that can really exist.
func send(t testing.TB, d *disputes.Dispute) {
	t.Helper()
	if err := d.SendEvidence("courier record: delivered 20 February", d.OpenedAt().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
}

// same names the fields that differ. Whether a time is in UTC is a rule of its own,
// so here only the moment counts.
func same(t testing.TB, what string, got disputes.Dispute, want disputes.Stored) {
	t.Helper()
	g, w := reflect.ValueOf(got.Stored()), reflect.ValueOf(want)
	for i := range g.NumField() {
		a, b := g.Field(i).Interface(), w.Field(i).Interface()
		if at, ok := a.(time.Time); ok {
			a, b = at.UTC(), b.(time.Time).UTC()
		}
		if !reflect.DeepEqual(a, b) { // == doesn't know lists, such as the early credits
			t.Errorf("%s returned %s = %v; want %v", what, g.Type().Field(i).Name, a, b)
		}
	}
}
