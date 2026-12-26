package disputes_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"meridian/internal/disputes"
)

var (
	won    = utc(time.March, 24, 10) // when Acme won D-17
	second = utc(time.April, 2, 9)   // when the network opened the second round
	letter = "a letter from the courier"
)

// wonAbout returns a dispute from 1 March that was won on 24 March.
func wonAbout(t *testing.T, reason string) disputes.Dispute {
	t.Helper()
	d, err := disputes.Open(about(reason, opened), opened)
	if err != nil {
		t.Fatalf("Open returned the error %v; step 2 has to work first", err)
	}
	if err := errors.Join(d.SendEvidence(delivered, later), d.Win(won)); err != nil {
		t.Fatal(err)
	}
	return d
}

// again returns D-17 in its second round.
func again(t *testing.T) disputes.Dispute {
	t.Helper()
	d := wonAbout(t, "goods_not_received")
	if err := d.OpenSecondRound(second, second); err != nil {
		t.Fatalf("OpenSecondRound for a dispute that was won returned the error %v; want none", err)
	}
	return d
}

func TestSecondRound(t *testing.T) {
	refuses := func(t *testing.T, d disputes.Dispute, opened, now time.Time, want error) {
		t.Helper()
		before := d
		if err := d.OpenSecondRound(opened, now); !errors.Is(err, want) {
			t.Errorf("OpenSecondRound for a dispute that's %q, in round %d, returned the error %v; want %v", before.Status(), before.Round(), err, want)
		}
		if !reflect.DeepEqual(d, before) {
			t.Errorf("a refusal changes nothing, but the dispute was %+v and is %+v", before.Stored(), d.Stored())
		}
	}

	t.Run("a dispute that was won needs evidence again", func(t *testing.T) {
		d := again(t)
		if d.Status() != disputes.NeedsEvidence || d.Round() != 2 || d.Evidence() != "" || !d.ClosedAt().IsZero() || !d.SecondAt().Equal(second) {
			t.Errorf("in the second round the dispute has the status %q, round %d, the evidence %q, the end %v, and a second round from %v; want needs_evidence, 2, no evidence, no end, and %v",
				d.Status(), d.Round(), d.Evidence(), d.ClosedAt(), d.SecondAt(), second)
		}
	})
	t.Run("its days are those of the rules it was opened under, and not of today's", func(t *testing.T) {
		d := again(t)
		if answerBy, due := utc(time.April, 13, 5), utc(time.April, 9, 9); !d.AnswerBy().Equal(answerBy) || !d.EvidenceDueAt().Equal(due) {
			t.Errorf("the network waits until %v, and evidence is due at %v; want %v and %v, because the rules from January give 10 days, and not 6", d.AnswerBy(), d.EvidenceDueAt(), answerBy, due)
		}
		if d.RulesFrom() != "2026-01-01" || !d.CaseAt().Equal(opened) {
			t.Errorf("the dispute has the rules from %q and a case from %v now; want 2026-01-01 and %v, as before", d.RulesFrom(), d.CaseAt(), opened)
		}
	})
	t.Run("what the first round came to is still there", func(t *testing.T) {
		want := disputes.PastRound{EvidenceDueAt: opened.AddDate(0, 0, 7), Evidence: delivered, ClosedAt: won}
		if first, over := again(t).FirstRound(); !over || first != want {
			t.Errorf("FirstRound returned %+v and %t; want %+v and true", first, over, want)
		}
		if first, over := wonAbout(t, "goods_not_received").FirstRound(); over || first != (disputes.PastRound{}) {
			t.Errorf("without a second round, FirstRound returned %+v and %t; want nothing and false", first, over)
		}
	})
	t.Run("the second answer has the same rules as the first", func(t *testing.T) {
		d := again(t)
		if err := d.SendEvidence(letter, d.EvidenceDueAt()); !errors.Is(err, disputes.ErrTooLate) {
			t.Errorf("SendEvidence at the new due moment returned the error %v; want ErrTooLate", err)
		}
		if err := d.Win(second); !errors.Is(err, disputes.ErrNoEvidence) {
			t.Errorf("Win without a second answer returned the error %v; want ErrNoEvidence", err)
		}
		if err := errors.Join(d.SendEvidence(letter, utc(time.April, 6, 10)), d.Lose(utc(time.April, 28, 9))); err != nil {
			t.Fatalf("a second answer on 6 April, and an outcome on the 28th, returned the error %v; want none", err)
		}
		if first, _ := d.FirstRound(); d.Status() != disputes.Lost || d.Evidence() != letter || first.Evidence != delivered {
			t.Errorf("afterwards the status is %q, the evidence is %q and that of the first round is %q; want lost, %q and %q", d.Status(), d.Evidence(), first.Evidence, letter, delivered)
		}
	})
	t.Run("there is no third round", func(t *testing.T) {
		d := again(t)
		if err := errors.Join(d.SendEvidence(letter, second), d.Win(utc(time.April, 28, 9))); err != nil {
			t.Fatal(err)
		}
		refuses(t, d, utc(time.May, 5, 9), utc(time.May, 5, 9), disputes.ErrNoFurtherRound)
	})
	t.Run("the same news twice is ErrRoundOpened, whatever has happened since", func(t *testing.T) {
		d := again(t)
		refuses(t, d, second, second.Add(time.Hour), disputes.ErrRoundOpened)
		if err := d.SendEvidence(letter, second); err != nil {
			t.Fatal(err)
		}
		refuses(t, d, second, second.Add(time.Hour), disputes.ErrRoundOpened)
		if err := d.Lose(utc(time.April, 28, 9)); err != nil {
			t.Fatal(err)
		}
		refuses(t, d, second, utc(time.June, 1, 9), disputes.ErrRoundOpened)
	})
	t.Run("only a dispute that was won gets one", func(t *testing.T) {
		for _, status := range []disputes.Status{disputes.NeedsEvidence, disputes.EvidenceSent, disputes.Accepted, disputes.Lost} {
			refuses(t, at(t, status), second, second, disputes.ErrNotWon)
		}
		refuses(t, again(t), second.Add(time.Hour), second.Add(time.Hour), disputes.ErrNotWon) // it's open again
	})
	t.Run("a reason without a second round gets none", func(t *testing.T) {
		refuses(t, wonAbout(t, "duplicate"), second, second, disputes.ErrNoFurtherRound)
		refuses(t, wonAbout(t, "processing_error"), second, second, disputes.ErrNoFurtherRound)
	})
	t.Run("a round at an impossible time is refused, and the error names the field", func(t *testing.T) {
		for what, tc := range map[string]struct{ opened, now time.Time }{
			"no time at all":           {time.Time{}, second},
			"a time from tomorrow":     {second.AddDate(0, 0, 1), second},
			"a time before the case":   {opened.Add(-time.Hour), won},
			"a time from a month back": {second, second.AddDate(0, 1, 0)},
		} {
			d := wonAbout(t, "goods_not_received")
			before := d
			err := d.OpenSecondRound(tc.opened, tc.now)
			wantFields(t, "OpenSecondRound with "+what, err, "opened_at")
			wantSame(t, before, d)
		}
	})
	t.Run("early credits stay, and those of both rounds together fit into the amount", func(t *testing.T) {
		d := waiting(t) // 42.50 USD
		give(t, &d, "F-301", 2000)
		if err := errors.Join(d.SendEvidence(delivered, later), d.Win(won), d.OpenSecondRound(second, second)); err != nil {
			t.Fatal(err)
		}
		if n := len(d.EarlyCredits()); n != 1 {
			t.Fatalf("in the second round the dispute has %d early credits; want the one from the first round", n)
		}
		for cents, want := range map[int64]error{2251: disputes.ErrTooMuch, 2250: nil} {
			c, err := disputes.NewEarlyCredit(disputes.CreditDetails{ID: "F-302", AmountMinor: cents, Currency: "USD"}, second)
			if err != nil {
				t.Fatal(err)
			}
			copied := d
			if err := copied.GiveEarlyCredit(c); !errors.Is(err, want) {
				t.Errorf("after 20.00 in the first round, a credit of %d cents in the second returned the error %v; want %v", cents, err, want)
			}
		}
	})
	t.Run("a dispute from before we kept the rules gets those that held when it was opened", func(t *testing.T) {
		s := wonAbout(t, "goods_not_received").Stored()
		s.ID, s.Version = "D-3", 3
		s.CaseAt, s.RulesFrom, s.AnswerBy = time.Time{}, "", time.Time{}
		d, err := disputes.Restore(s)
		if err != nil {
			t.Fatalf("Restore of a dispute without a case date and without rules returned the error %v; want none", err)
		}
		if err := d.OpenSecondRound(second, second); err != nil {
			t.Fatalf("OpenSecondRound for it returned the error %v; want none", err)
		}
		if d.RulesFrom() != "2026-01-01" || !d.CaseAt().Equal(opened) || !d.AnswerBy().Equal(utc(time.April, 13, 5)) {
			t.Errorf("afterwards it has the rules from %q, a case from %v and an answer until %v; want 2026-01-01, %v and %v", d.RulesFrom(), d.CaseAt(), d.AnswerBy(), opened, utc(time.April, 13, 5))
		}
		if _, err := disputes.Restore(d.Stored()); err != nil {
			t.Errorf("and it can't be read back from a store: %v", err)
		}
	})
	t.Run("rules that this program doesn't have are our own trouble, and no refusal", func(t *testing.T) {
		s := wonAbout(t, "goods_not_received").Stored()
		s.ID, s.Version, s.RulesFrom = "D-3", 3, "2031-01-01"
		d, err := disputes.Restore(s)
		if err != nil {
			t.Fatalf("Restore of a dispute with rules from 2031 returned the error %v; want none, because a newer program can have opened it", err)
		}
		if err := d.OpenSecondRound(second, second); err == nil || disputes.KindOf(err) != disputes.KindBroken {
			t.Errorf("OpenSecondRound for it returned the error %v; want one that is our own trouble", err)
		}
	})
}

func TestRestoreTwoRounds(t *testing.T) {
	// twice returns a row of D-17, which was lost in its second round.
	twice := func(t *testing.T) disputes.Stored {
		t.Helper()
		d := again(t)
		if err := errors.Join(d.SendEvidence(letter, second), d.Lose(utc(time.April, 28, 9))); err != nil {
			t.Fatal(err)
		}
		s := d.Stored()
		s.ID, s.Version = "D-17", 7
		return s
	}
	t.Run("a dispute in its second round comes back the same", func(t *testing.T) {
		open := again(t).Stored()
		open.ID, open.Version = "D-17", 5
		for _, want := range []disputes.Stored{open, twice(t)} {
			d, err := disputes.Restore(want)
			if err != nil {
				t.Errorf("Restore of a second round with the status %s returned the error %v; want none", want.Status, err)
				continue
			}
			if got := d.Stored(); !reflect.DeepEqual(got, want) {
				t.Errorf("a second round with the status %s went in as\n%+v\nand came back as\n%+v", want.Status, want, got)
			}
		}
	})
	t.Run("a row with half of a round can't be true", func(t *testing.T) {
		for what, spoil := range map[string]func(*disputes.Stored){
			"a second round and no evidence of the first":           func(s *disputes.Stored) { s.First.Evidence = "" },
			"a second round and only spaces in the first":           func(s *disputes.Stored) { s.First.Evidence = "  " },
			"a second round and a first one without a due moment":   func(s *disputes.Stored) { s.First.EvidenceDueAt = time.Time{} },
			"a second round and a first one that never ended":       func(s *disputes.Stored) { s.First.ClosedAt = time.Time{} },
			"a second round and nothing of the first":               func(s *disputes.Stored) { s.First = disputes.PastRound{} },
			"a first round that's over and no second one":           func(s *disputes.Stored) { s.SecondAt = time.Time{} },
			"rules, and no moment when the network opened the case": func(s *disputes.Stored) { s.CaseAt = time.Time{} },
			"evidence that's due after our own answer":              func(s *disputes.Stored) { s.EvidenceDueAt = s.AnswerBy.Add(time.Second) },
		} {
			s := twice(t)
			spoil(&s)
			if _, err := disputes.Restore(s); err == nil || !strings.Contains(err.Error(), "D-17") || disputes.KindOf(err) != disputes.KindBroken {
				t.Errorf("a row with %s: Restore returned the error %v; want one that names D-17 and that's our own trouble", what, err)
			}
		}
	})
}
