package disputes_test

import (
	"errors"
	"testing"
	"time"

	"meridian/internal/disputes"
)

func TestExpire(t *testing.T) {
	t.Run("nobody has answered, and the time is over: the dispute is expired, and closed", func(t *testing.T) {
		d := at(t, disputes.NeedsEvidence)
		now := d.EvidenceDueAt().Add(90 * time.Minute)
		if err := d.Expire(1, now); err != nil {
			t.Fatalf("90 minutes after the end, Expire returned the error %v; want none", err)
		}
		if d.Status() != disputes.Expired || !d.ClosedAt().Equal(now) || d.Evidence() != "" {
			t.Errorf("after Expire the dispute has the status %q, was closed at %v, and has the evidence %q; want expired, %v and none", d.Status(), d.ClosedAt(), d.Evidence(), now)
		}
	})
	t.Run("at every moment the merchant can answer, or we can close it, and never both or neither", func(t *testing.T) {
		for _, off := range []time.Duration{-time.Second, -time.Nanosecond, 0, time.Nanosecond, time.Second} {
			answered, closed := at(t, disputes.NeedsEvidence), at(t, disputes.NeedsEvidence)
			now := answered.EvidenceDueAt().Add(off)
			sent, expired := answered.SendEvidence("courier record", now), closed.Expire(1, now)
			if (sent == nil) == (expired == nil) {
				t.Errorf("%v from the end: SendEvidence returned the error %v, and Expire returned %v; want exactly one of the two to work", off, sent, expired)
			}
			if off < 0 && !errors.Is(expired, disputes.ErrNotDueYet) {
				t.Errorf("%v before the end, Expire returned the error %v; want ErrNotDueYet", -off, expired)
			}
		}
	})
	t.Run("a merchant who has answered keeps the evidence, however late the clock rings", func(t *testing.T) {
		d := at(t, disputes.EvidenceSent)
		before := d
		if err := d.Expire(1, d.EvidenceDueAt().Add(time.Hour)); !errors.Is(err, disputes.ErrAlreadySent) {
			t.Errorf("the evidence is here, and Expire returned the error %v; want ErrAlreadySent", err)
		}
		wantSame(t, before, d)
	})
	t.Run("a dispute that's over stays as it ended", func(t *testing.T) {
		for _, status := range []disputes.Status{disputes.Accepted, disputes.Won, disputes.Lost} {
			d := at(t, status)
			before := d
			if err := d.Expire(1, d.EvidenceDueAt().Add(time.Hour)); disputes.KindOf(err) != disputes.KindRefused {
				t.Errorf("the dispute is %s, and Expire returned the error %v; want a refusal", status, err)
			}
			wantSame(t, before, d)
		}
	})
	t.Run("a clock that belongs to the first round can't end the second one", func(t *testing.T) {
		d := again(t)
		before := d
		if err := d.Expire(1, d.EvidenceDueAt().Add(time.Hour)); !errors.Is(err, disputes.ErrOtherRound) {
			t.Errorf("the dispute is in its second round, and Expire for the first one returned the error %v; want ErrOtherRound", err)
		}
		wantSame(t, before, d)
		if err := d.Expire(2, d.EvidenceDueAt()); err != nil {
			t.Errorf("at the end of the second round, Expire for that round returned the error %v; want none", err)
		}
	})
	t.Run("nothing can happen to an expired dispute, and whoever sends evidence hears that it's too late", func(t *testing.T) {
		d := at(t, disputes.NeedsEvidence)
		if err := d.Expire(1, d.EvidenceDueAt()); err != nil {
			t.Fatal(err)
		}
		before, later := d, d.EvidenceDueAt().Add(time.Hour)
		for what, try := range map[string]func() error{
			"SendEvidence": func() error { return d.SendEvidence("courier record", later) },
			"Accept":       func() error { return d.Accept(later) },
			"Win":          func() error { return d.Win(later) },
			"Lose":         func() error { return d.Lose(later) },
			"Withdraw":     func() error { return d.Withdraw(later) },
			"Expire again": func() error { return d.Expire(1, later) },
		} {
			if err := try(); !errors.Is(err, disputes.ErrTooLate) {
				t.Errorf("the dispute is expired, and %s returned the error %v; want ErrTooLate", what, err)
			}
		}
		wantSame(t, before, d)
	})
}
