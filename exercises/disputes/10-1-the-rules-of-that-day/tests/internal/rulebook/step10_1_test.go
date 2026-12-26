package rulebook_test

import (
	"testing"
	"time"

	"meridian/internal/rulebook"
)

// first returns the first moment of a day for the network, whose clock is five hours
// behind UTC.
func first(year int, month time.Month, day int) time.Time {
	return time.Date(year, month, day, 5, 0, 0, 0, time.UTC)
}

// three is a book of our own, so that these tests don't change with the network's rules.
var three = rulebook.Book{
	{From: first(2025, time.July, 1), Rules: map[string]rulebook.Rule{"late": {Days: 5, Evidence: []string{"a letter"}}}},
	{From: first(2026, time.March, 1), Rules: map[string]rulebook.Rule{"late": {Days: 9, Evidence: []string{"a letter"}}}},
	{From: first(2026, time.November, 1), Rules: map[string]rulebook.Rule{"late": {Days: 7, Evidence: []string{"a letter"}}}},
}

func TestOn(t *testing.T) {
	want := func(t *testing.T, at time.Time, name string) {
		t.Helper()
		if e, ok := three.On(at); !ok || e.Name() != name {
			t.Errorf("at %v, On returned the edition %q and %t; want %s and true", at, e.Name(), ok, name)
		}
	}
	t.Run("a day gets the rules that held on it, and not the newest ones", func(t *testing.T) {
		want(t, time.Date(2025, time.December, 24, 12, 0, 0, 0, time.UTC), "2025-07-01")
		want(t, time.Date(2026, time.June, 24, 12, 0, 0, 0, time.UTC), "2026-03-01")
		want(t, time.Date(2030, time.June, 24, 12, 0, 0, 0, time.UTC), "2026-11-01")
	})
	t.Run("an edition holds from its first moment, and the one before it until just before that", func(t *testing.T) {
		for i, name := range []string{"2025-07-01", "2026-03-01", "2026-11-01"} {
			want(t, three[i].From, name)
			if i > 0 {
				want(t, three[i].From.Add(-time.Nanosecond), three[i-1].Name())
			}
		}
	})
	t.Run("before the first edition, and in an empty book, there are no rules", func(t *testing.T) {
		if e, ok := three.On(three[0].From.Add(-time.Nanosecond)); ok {
			t.Errorf("just before the first edition, On returned %s and true; want false", e.Name())
		}
		if e, ok := (rulebook.Book{}).On(first(2027, time.March, 1)); ok {
			t.Errorf("On of an empty book returned %q and true; want false", e.Name())
		}
	})
	t.Run("at two in the morning of 1 April in UTC, the network's rules of March still hold", func(t *testing.T) {
		at := time.Date(2027, time.April, 1, 2, 0, 0, 0, time.UTC)
		if e, ok := rulebook.Network.On(at); !ok || e.Name() != "2026-01-01" {
			t.Errorf("at %v, On returned the edition %q and %t; want 2026-01-01, because for the network it's nine in the evening of 31 March", at, e.Name(), ok)
		}
	})
}

func TestDeadline(t *testing.T) {
	want := func(t *testing.T, opened time.Time, days int, deadline time.Time) {
		t.Helper()
		if got := rulebook.Deadline(opened, days); !got.Equal(deadline) {
			t.Errorf("Deadline(%v, %d) is %v; want %v", opened, days, got, deadline)
		}
	}
	t.Run("the case of D-17: 24 days from 1 March end when the network's 25 March is over", func(t *testing.T) {
		want(t, time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC), 24, first(2027, time.March, 26))
	})
	t.Run("the hour doesn't matter, only the day on the network's calendar", func(t *testing.T) {
		start := first(2027, time.March, 1)
		want(t, start, 24, first(2027, time.March, 26))
		want(t, start.Add(24*time.Hour-time.Nanosecond), 24, first(2027, time.March, 26))
		want(t, start.Add(-time.Nanosecond), 24, first(2027, time.March, 25))
	})
	t.Run("it finds the end of a month, of a year and of a February with 29 days", func(t *testing.T) {
		want(t, first(2027, time.March, 20), 24, first(2027, time.April, 14))
		want(t, first(2027, time.December, 20), 24, first(2028, time.January, 14))
		want(t, first(2028, time.February, 10), 24, first(2028, time.March, 6))
	})
	t.Run("the clocks that change in spring don't change it, wherever the caller sits", func(t *testing.T) {
		berlin, err := time.LoadLocation("Europe/Berlin")
		if err != nil {
			t.Skip("this computer has no list of time zones")
		}
		want(t, time.Date(2027, time.March, 20, 10, 0, 0, 0, berlin), 12, first(2027, time.April, 2))
	})
	t.Run("it comes back in UTC", func(t *testing.T) {
		if at := rulebook.Deadline(first(2027, time.March, 1), 24); at.Location() != time.UTC {
			t.Errorf("Deadline returned %v; want it in UTC", at)
		}
	})
}
