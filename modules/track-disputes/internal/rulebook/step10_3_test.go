package rulebook_test

import (
	"strings"
	"testing"
	"time"

	"meridian/internal/rulebook"
)

// good returns a small book without a mistake. Each test spoils a new one.
func good() rulebook.Book {
	rules := func(days int) map[string]rulebook.Rule {
		return map[string]rulebook.Rule{
			"late":   {Days: days, SecondRoundDays: 5, Evidence: []string{"a letter"}},
			"broken": {Days: days + 1, Evidence: []string{"a photo", "a letter"}},
		}
	}
	return rulebook.Book{
		{From: first(2025, time.July, 1), Rules: rules(9)},
		{From: first(2026, time.March, 1), Rules: rules(21)},
		{From: first(2026, time.November, 1), Rules: rules(5)},
	}
}

// with returns a change of the rule for "late" in the edition of March.
func with(spoil func(*rulebook.Rule)) func(*rulebook.Book) {
	return func(b *rulebook.Book) {
		r := (*b)[1].Rules["late"]
		spoil(&r)
		(*b)[1].Rules["late"] = r
	}
}

func TestCheck(t *testing.T) {
	t.Run("a book without a mistake passes, whatever its reasons are called", func(t *testing.T) {
		if err := good().Check(); err != nil {
			t.Errorf("Check of a good book returned the error %v; want none", err)
		}
	})
	for _, tc := range []struct {
		mistake string
		spoil   func(*rulebook.Book)
		names   []string // what the message has to point at
	}{
		{"no editions at all", func(b *rulebook.Book) { *b = nil }, nil},
		{"an edition without rules", func(b *rulebook.Book) { (*b)[1].Rules = nil }, []string{"2026-03-01"}},
		{"an edition that forgot a reason of the one before", func(b *rulebook.Book) { delete((*b)[1].Rules, "broken") }, []string{"2026-03-01", "broken"}},
		{"a newest edition with a typing mistake in a reason", func(b *rulebook.Book) {
			last := (*b)[2].Rules
			last["brokn"] = last["broken"]
			delete(last, "broken")
		}, []string{"2026-11-01", "broken"}},
		{"two editions that begin on the same day", func(b *rulebook.Book) { (*b)[2].From = (*b)[1].From }, []string{"2026-03-01"}},
		{"an edition that stands behind a newer one", func(b *rulebook.Book) { (*b)[0], (*b)[1] = (*b)[1], (*b)[0] }, []string{"2025-07-01"}},
		{"an edition that begins at midnight in UTC", func(b *rulebook.Book) { (*b)[1].From = time.Date(2026, time.March, 1, 0, 0, 0, 0, time.UTC) }, nil},
		{"a rule without days", with(func(r *rulebook.Rule) { r.Days = 0 }), []string{"2026-03-01", "late"}},
		{"a rule with days below zero", with(func(r *rulebook.Rule) { r.Days = -21 }), []string{"2026-03-01", "late"}},
		{"210 days, where the network said 21", with(func(r *rulebook.Rule) { r.Days = 210 }), []string{"2026-03-01", "late", "210"}},
		{"a second round with days below zero", with(func(r *rulebook.Rule) { r.SecondRoundDays = -1 }), []string{"2026-03-01", "late"}},
		{"a second round that's longer than the first", with(func(r *rulebook.Rule) { r.SecondRoundDays = 50 }), []string{"2026-03-01", "late"}},
		{"a rule that names no evidence", with(func(r *rulebook.Rule) { r.Evidence = nil }), []string{"2026-03-01", "late"}},
		{"evidence without a word in it", with(func(r *rulebook.Rule) { r.Evidence = []string{"a letter", " "} }), []string{"2026-03-01", "late"}},
	} {
		t.Run("it notices "+tc.mistake, func(t *testing.T) {
			b := good()
			tc.spoil(&b)
			err := b.Check()
			if err == nil {
				t.Fatalf("Check of a book with %s returned no error", tc.mistake)
			}
			for _, name := range tc.names {
				if !strings.Contains(err.Error(), name) {
					t.Errorf("the message is %q; want it to name %s, so that somebody finds the place", err, name)
				}
			}
		})
	}
	t.Run("it names every mistake and not only the first", func(t *testing.T) {
		b := good()
		b[0].Rules["late"] = rulebook.Rule{Days: 400, Evidence: []string{"a letter"}}
		b[2].Rules["broken"] = rulebook.Rule{Days: 5}
		err := b.Check()
		if err == nil || !strings.Contains(err.Error(), "2025-07-01, late") || !strings.Contains(err.Error(), "2026-11-01, broken") {
			t.Errorf("a book with 400 days for late and no evidence for broken has the message %q; want it to name both places, as \"2025-07-01, late\" and \"2026-11-01, broken\"", err)
		}
	})
}

func TestNetwork(t *testing.T) {
	t.Run("our copy of the network's rules has no mistake that Check can see", func(t *testing.T) {
		if err := rulebook.Network.Check(); err != nil {
			t.Error(err)
		}
	})
	t.Run("Idris's examples: until when the network waits", func(t *testing.T) {
		// Idris worked these out by hand, from the network's letters. They name a date for
		// the case, so a new edition never changes them. It brings new lines.
		for _, tc := range []struct {
			reason   string
			opened   time.Time
			answerBy time.Time
			second   int
		}{
			{"goods_not_received", time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC), first(2027, time.March, 26), 10}, // D-17
			{"goods_not_received", time.Date(2027, time.March, 31, 15, 0, 0, 0, time.UTC), first(2027, time.April, 25), 10},
			{"goods_not_received", time.Date(2027, time.April, 1, 15, 0, 0, 0, time.UTC), first(2027, time.April, 22), 6},
			{"not_as_described", time.Date(2027, time.April, 1, 15, 0, 0, 0, time.UTC), first(2027, time.April, 28), 6},
			{"duplicate", time.Date(2027, time.April, 1, 15, 0, 0, 0, time.UTC), first(2027, time.April, 20), 0},
			{"processing_error", time.Date(2027, time.March, 31, 15, 0, 0, 0, time.UTC), first(2027, time.April, 13), 0},
			{"processing_error", time.Date(2027, time.April, 5, 15, 0, 0, 0, time.UTC), first(2027, time.April, 14), 0},
		} {
			edition, _ := rulebook.Network.On(tc.opened)
			rule := edition.Rules[tc.reason]
			if got := rulebook.Deadline(tc.opened, rule.Days); !got.Equal(tc.answerBy) || rule.SecondRoundDays != tc.second {
				t.Errorf("%s, opened %v: the network waits until %v, with %d days for a second round; Idris says %v and %d", tc.reason, tc.opened, got, rule.SecondRoundDays, tc.answerBy, tc.second)
			}
		}
	})
}
