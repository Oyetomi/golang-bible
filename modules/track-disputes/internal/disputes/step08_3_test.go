package disputes_test

import (
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"meridian/internal/disputes"
)

// later is a moment when evidence is still in time.
var later = opened.Add(time.Hour)

// at walks a new dispute to a status, through the methods that everybody uses.
func at(t *testing.T, status disputes.Status) disputes.Dispute {
	t.Helper()
	d := waiting(t)
	steps := map[disputes.Status][]func() error{
		disputes.NeedsEvidence: nil,
		disputes.EvidenceSent:  {func() error { return d.SendEvidence(delivered, later) }},
		disputes.Accepted:      {func() error { return d.Accept(later) }},
		disputes.Won:           {func() error { return d.SendEvidence(delivered, later) }, func() error { return d.Win(later) }},
		disputes.Lost:          {func() error { return d.SendEvidence(delivered, later) }, func() error { return d.Lose(later) }},
	}
	for _, step := range steps[status] {
		if err := step(); err != nil {
			t.Fatalf("on the way to %q there was the error %v; want none", status, err)
		}
	}
	return d
}

func TestDoors(t *testing.T) {
	type rule struct {
		to  disputes.Status // where this door leads,
		err error           // or why it's closed
	}
	open := func(to disputes.Status) rule { return rule{to: to} }
	no := func(err error) rule { return rule{err: err} }
	actions := []struct {
		name string
		do   func(*disputes.Dispute) error
	}{
		{"SendEvidence", func(d *disputes.Dispute) error { return d.SendEvidence("a second letter", later) }},
		{"Accept", func(d *disputes.Dispute) error { return d.Accept(later) }},
		{"Win", func(d *disputes.Dispute) error { return d.Win(later) }},
		{"Lose", func(d *disputes.Dispute) error { return d.Lose(later) }},
	}
	// Five statuses and four actions make twenty pairs, and here is the answer to each.
	for from, rules := range map[disputes.Status][4]rule{
		disputes.NeedsEvidence: {open(disputes.EvidenceSent), open(disputes.Accepted), no(disputes.ErrNoEvidence), no(disputes.ErrNoEvidence)},
		disputes.EvidenceSent:  {no(disputes.ErrAlreadySent), no(disputes.ErrAlreadySent), open(disputes.Won), open(disputes.Lost)},
		disputes.Accepted:      {no(disputes.ErrAlreadyAccepted), no(disputes.ErrAlreadyAccepted), no(disputes.ErrAlreadyAccepted), no(disputes.ErrAlreadyAccepted)},
		disputes.Won:           {no(disputes.ErrAlreadyDecided), no(disputes.ErrAlreadyDecided), no(disputes.ErrAlreadyDecided), no(disputes.ErrAlreadyDecided)},
		disputes.Lost:          {no(disputes.ErrAlreadyDecided), no(disputes.ErrAlreadyDecided), no(disputes.ErrAlreadyDecided), no(disputes.ErrAlreadyDecided)},
	} {
		t.Run(fmt.Sprintf("from %s, only the right doors are open", from), func(t *testing.T) {
			for i, action := range actions {
				d := at(t, from)
				before := d
				err := action.do(&d)
				if want := rules[i]; want.err != nil {
					if !errors.Is(err, want.err) {
						t.Errorf("%s returned the error %v; want %q", action.name, err, want.err)
					}
					wantSame(t, before, d)
				} else if err != nil || d.Status() != want.to {
					t.Errorf("%s returned the error %v and left the status %q; want %q", action.name, err, d.Status(), want.to)
				}
			}
		})
	}
	t.Run("an outcome keeps the evidence and the time when it came, also long after the due moment", func(t *testing.T) {
		decided := opened.AddDate(0, 0, 40)
		for _, end := range []func(*disputes.Dispute, time.Time) error{(*disputes.Dispute).Win, (*disputes.Dispute).Lose} {
			d := at(t, disputes.EvidenceSent)
			if err := end(&d, decided); err != nil || d.Evidence() != delivered || !d.ClosedAt().Equal(decided) {
				t.Errorf("40 days after opening, an outcome returned the error %v and left the evidence %q, ended at %v; want none, the evidence, and that day", err, d.Evidence(), d.ClosedAt())
			}
		}
	})
	t.Run("nothing starts from the empty dispute, and that's our own trouble", func(t *testing.T) {
		for _, action := range actions {
			var d disputes.Dispute
			if err := action.do(&d); err == nil || disputes.KindOf(err) != disputes.KindBroken {
				t.Errorf("%s of a dispute that was never opened returned the error %v; want an error of the kind %q", action.name, err, disputes.KindBroken)
			}
			wantSame(t, disputes.Dispute{}, d)
		}
	})
}

func TestStatus(t *testing.T) {
	five := []disputes.Status{disputes.NeedsEvidence, disputes.EvidenceSent, disputes.Accepted, disputes.Won, disputes.Lost}
	t.Run("the words are the ones in the contract", func(t *testing.T) {
		for i, want := range []string{"needs_evidence", "evidence_sent", "accepted", "won", "lost"} {
			if got := five[i].String(); got != want {
				t.Errorf("a status says %q; want %q", got, want)
			}
		}
	})
	t.Run("nobody outside can make a status from a text or a number", func(t *testing.T) {
		status := reflect.TypeFor[disputes.Status]()
		for _, from := range []reflect.Type{reflect.TypeFor[string](), reflect.TypeFor[int]()} {
			if from.ConvertibleTo(status) {
				t.Errorf(`any %v can become a Status, so somebody can write disputes.Status(...) around a misspelled word`, from)
			}
		}
		if status.Kind() == reflect.Struct {
			for i := range status.NumField() {
				if f := status.Field(i); f.IsExported() {
					t.Errorf("Status has the field %s with a capital letter, so every package can fill it", f.Name)
				}
			}
		}
	})
	t.Run("the empty status is none of the five", func(t *testing.T) {
		var forgotten disputes.Status
		for _, s := range five {
			if s == forgotten {
				t.Errorf("a status that somebody forgot to set is the same as %q", s)
			}
		}
	})
}
