package storetest

import (
	"errors"
	"testing"
	"time"

	"meridian/internal/disputes"
)

// rounds checks that a store keeps what a dispute knows about its rules, and both rounds.
func rounds(rule func(name string, check func(t *testing.T, s disputes.Store))) {
	var (
		won    = opened.AddDate(0, 0, 23)
		second = opened.AddDate(0, 0, 32)
	)
	// again wins a dispute and opens its second round.
	again := func(t *testing.T) func(d *disputes.Dispute) error {
		return func(d *disputes.Dispute) error {
			send(t, d)
			return errors.Join(d.Win(won), d.OpenSecondRound(second, second))
		}
	}
	rule("the network's moment, its rules and its deadline come back with their dispute", func(t *testing.T, s disputes.Store) {
		in := details("M-4", "P-88")
		in.CaseAt = opened.Add(-48 * time.Hour)
		d, err := disputes.Open(in, opened)
		if err != nil {
			t.Fatal(err)
		}
		got := get(t, s, add(t, s, d).ID())
		if !got.CaseAt().Equal(in.CaseAt) || got.RulesFrom() != "2026-01-01" || !got.AnswerBy().Equal(d.AnswerBy()) {
			t.Errorf("Get returned a case from %v, the rules from %q and an answer until %v; want %v, 2026-01-01 and %v", got.CaseAt(), got.RulesFrom(), got.AnswerBy(), in.CaseAt, d.AnswerBy())
		}
	})
	rule("a second round comes back with everything that the first one came to", func(t *testing.T, s disputes.Store) {
		d, other := add(t, s, NewDispute(t)), add(t, s, NewDispute(t))
		mine := d
		if err := again(t)(&mine); err != nil {
			t.Fatal(err)
		}
		want := mine.Stored()
		want.Version = 2
		kept, err := s.Update(limit(t), staff, d.ID(), again(t))
		if err != nil {
			t.Fatalf("Update to a second round returned the error %v; want none", err)
		}
		same(t, "Update", kept, want)
		same(t, "Get, after Update,", get(t, s, d.ID()), want)
		same(t, "after a second round for "+string(d.ID())+", Get of "+string(other.ID()), get(t, s, other.ID()), other.Stored())

		// The second answer and the outcome leave the first round alone.
		if kept, err = s.Update(limit(t), staff, d.ID(), func(d *disputes.Dispute) error {
			return errors.Join(d.SendEvidence("a letter from the courier", second), d.Lose(second.AddDate(0, 0, 26)))
		}); err != nil {
			t.Fatalf("Update with a second answer returned the error %v; want none", err)
		}
		first, _ := get(t, s, d.ID()).FirstRound()
		if was, _ := mine.FirstRound(); first != was || kept.Status() != disputes.Lost {
			t.Errorf("after the second round was lost, the first one is %+v and the status %q; want %+v and lost", first, kept.Status(), was)
		}
	})
	rule("a dispute that is in its second round already can be added", func(t *testing.T, s disputes.Store) {
		d := NewDispute(t)
		if err := again(t)(&d); err != nil {
			t.Fatal(err)
		}
		want := d.Stored()
		added := add(t, s, d)
		want.ID, want.Version = added.ID(), 1
		same(t, "Get, after Add,", get(t, s, added.ID()), want)
	})
}
