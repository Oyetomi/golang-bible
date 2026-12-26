package disputes_test

import (
	"errors"
	"testing"
	"time"

	"meridian/internal/disputes"
	"meridian/internal/disputes/memstore"
)

// ticking returns a clock that is one second later each time that somebody looks.
func ticking() func() time.Time {
	at := opened
	return func() time.Time {
		at = at.Add(time.Second)
		return at
	}
}

func TestGiveOnce(t *testing.T) {
	staff := disputes.Caller{Staff: true}
	f301 := disputes.CreditDetails{ID: "F-301", AmountMinor: 2000, Currency: "USD"}
	f302 := disputes.CreditDetails{ID: "F-302", AmountMinor: 1000, Currency: "USD"}
	saw := func(version int64) *int64 { return &version }

	// start returns a service with the dispute D-1, about 42.50 USD.
	start := func(t *testing.T) *disputes.Service {
		t.Helper()
		s := disputes.NewService(memstore.New(), ticking())
		if _, err := s.Open(t.Context(), staff, acme()); err != nil {
			t.Fatal(err)
		}
		return s
	}
	credit := func(t *testing.T, s *disputes.Service, in disputes.CreditDetails, seen *int64) disputes.Dispute {
		t.Helper()
		d, err := s.GiveEarlyCredit(t.Context(), staff, "D-1", in, seen)
		if err != nil {
			t.Fatalf("GiveEarlyCredit(%v) returned the error %v; want none", in, err)
		}
		return d
	}
	refused := func(t *testing.T, s *disputes.Service, in disputes.CreditDetails, seen *int64, kind disputes.Kind, code string) {
		t.Helper()
		before, err := s.Get(t.Context(), staff, "D-1")
		if err != nil {
			t.Fatal(err)
		}
		_, err = s.GiveEarlyCredit(t.Context(), staff, "D-1", in, seen)
		var no *disputes.Error
		if !errors.As(err, &no) || no.Kind != kind || no.Code != code {
			t.Errorf("GiveEarlyCredit(%v) returned the error %v; want one of the kind %q with the code %s", in, err, kind, code)
		}
		after, err := s.Get(t.Context(), staff, "D-1")
		if err != nil {
			t.Fatal(err)
		}
		wantSame(t, before, after)
	}

	t.Run("the same credit again is answered with the dispute, and nothing is given twice", func(t *testing.T) {
		s := start(t)
		first := credit(t, s, f301, nil)
		for range 2 {
			again := credit(t, s, f301, nil)
			wantGiven(t, "after the same request came again", again, "F-301: 20.00 USD")
			wantSame(t, first, again) // also the time and the version
		}
	})
	t.Run("the same credit again is fine when the dispute has gone on, or is over", func(t *testing.T) {
		s := start(t)
		credit(t, s, f301, nil)
		credit(t, s, f302, nil)
		if _, err := s.SendEvidence(t.Context(), staff, "D-1", delivered); err != nil {
			t.Fatal(err)
		}
		wantGiven(t, "after F-301 came again, later", credit(t, s, f301, nil), "F-301: 20.00 USD", "F-302: 10.00 USD")
		if _, err := s.RecordOutcome(t.Context(), staff, "D-1", "lost"); err != nil {
			t.Fatal(err)
		}
		if d := credit(t, s, f301, nil); d.Status() != disputes.Lost {
			t.Errorf("after the outcome, F-301 came again, and the answer has the status %q; want the dispute as it is now, which is lost", d.Status())
		}
		refused(t, s, disputes.CreditDetails{ID: "F-303", AmountMinor: 1, Currency: "USD"}, nil, disputes.KindRefused, "already_decided")
	})
	t.Run("another amount under a number that is taken is a mistake, and is refused", func(t *testing.T) {
		s := start(t)
		credit(t, s, f301, nil)
		other := f301
		other.AmountMinor = 1000
		refused(t, s, other, nil, disputes.KindRefused, "number_taken")
	})
	t.Run("whoever says which version they looked at gets a no when it's an older one", func(t *testing.T) {
		s := start(t)
		credit(t, s, f301, saw(1)) // now it's version 2
		refused(t, s, f302, saw(1), disputes.KindConflict, "outdated")
		refused(t, s, f302, saw(0), disputes.KindConflict, "outdated")
		credit(t, s, f302, saw(2))
	})
	t.Run("the same credit again works with the version that the first try had", func(t *testing.T) {
		s := start(t)
		credit(t, s, f301, saw(1)) // it worked, and the answer got lost
		wantGiven(t, "after the same request came again", credit(t, s, f301, saw(1)), "F-301: 20.00 USD")
	})
	t.Run("a credit that breaks a rule is refused for that rule, also when the version is old", func(t *testing.T) {
		s := start(t)
		credit(t, s, f301, nil)
		refused(t, s, disputes.CreditDetails{ID: "F-302", AmountMinor: 3000, Currency: "USD"}, saw(1), disputes.KindRefused, "too_much")
	})
	t.Run("only staff give early credits", func(t *testing.T) {
		s := start(t)
		if _, err := s.GiveEarlyCredit(t.Context(), disputes.Caller{MerchantID: "M-4"}, "D-1", f301, nil); !errors.Is(err, disputes.ErrNotAllowed) {
			t.Errorf("M-4 gave itself an early credit and got the error %v; want ErrNotAllowed", err)
		}
	})
}
