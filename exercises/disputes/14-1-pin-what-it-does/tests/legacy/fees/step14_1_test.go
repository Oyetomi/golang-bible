package fees

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestClock(t *testing.T) {
	real := Now
	t.Cleanup(func() { Now = real; clear(Count) })
	at := func(month time.Month, day int) string {
		Now = func() time.Time { return time.Date(2027, month, day, 0, 30, 0, 0, time.UTC) }
		clear(Count)
		rows := make([]Row, 11)
		for i := range rows {
			rows[i] = Row{ID: fmt.Sprintf("D-%d", i+1), Merchant: "M-4", Cents: 4250, Reason: "not_recognised", Round: 1}
		}
		var file bytes.Buffer
		if err := ChargeNight(rows, &file); err != nil {
			t.Fatalf("ChargeNight returned the error %v", err)
		}
		return file.String()
	}

	t.Run("the first line of billing's file has the date that Now returns", func(t *testing.T) {
		got, _, _ := strings.Cut(at(time.March, 2), "\n")
		if want := "H;2027-03-02;11"; got != want {
			t.Errorf("with Now set to 2 March 2027, the file starts with %q; want %q", got, want)
		}
	})
	t.Run("whether it is December is up to Now as well", func(t *testing.T) {
		for _, tc := range []struct {
			month time.Month
			want  string
		}{{time.March, "D-11;M-4;2000"}, {time.December, "D-11;M-4;1500"}} {
			if file := at(tc.month, 2); !strings.Contains(file, tc.want+"\n") {
				t.Errorf("with Now set to 2 %v, the eleventh dispute of the night should give the line %q. The file is:\n%s", tc.month, tc.want, file)
			}
		}
	})
	t.Run("when no test has changed it, Now is the real clock", func(t *testing.T) {
		if off := time.Since(real()); off < -time.Minute || off > time.Minute {
			t.Errorf("Now is %v away from the real time; want it to start as time.Now", off)
		}
	})
}

// Each of these is a small change that somebody could make by accident. The
// made-up nights are good enough when the fees differ after every one of them.
func TestEdges(t *testing.T) {
	nights := edges()
	for _, n := range nights {
		got, want := charge(t, n), asItIs().charge(n)
		if date := "H;" + n.Run.Format(time.DateOnly); !strings.HasPrefix(got, date) {
			t.Fatalf("made-up nights can't be judged while ChargeNight has a clock of its own. It ran for the night of %s and wrote %q", date[2:], got[:len(date)])
		}
		if got != want {
			t.Fatalf("this test has its own copy of the rules, and it doesn't agree with ChargeNight for the night of %v.\nChargeNight: %s\nthe copy:    %s\nDid a rule in fees.go change, apart from the clock?", n.Run, got, want)
		}
	}
	for _, change := range []struct {
		when string
		hint string
		to   func(*rules)
	}{
		{"the amount on top starts at $1,000.00 instead of above it", "Which amounts does the condition r.Cents > 100000 treat differently from r.Cents >= 100000?",
			func(r *rules) { r.largeAbove = 99_999 }},
		{"fees are no longer rounded down to 5 cents", "Every fee in your nights is a multiple of 5 cents before the rounding.",
			func(r *rules) { r.step = 1 }},
		{"Kestrel's extra is charged to M-1 only", "Whose id begins with M-1?",
			func(r *rules) { r.kestrel = func(id string) bool { return id == "M-1" } }},
		{"proc_err is no longer understood", "No row has the old name for a processing error.",
			func(r *rules) { r.oldName = "" }},
		{"M-22 has no limit any more", "No row of M-22 costs more than 2500 without the limit.",
			func(r *rules) { r.limit = 1 << 40 }},
		{"M-30 pays the normal price", "Somebody promised M-30 something.",
			func(r *rules) { r.cheap = []string{"M-2", "M-3", "M-9"} }},
		{"our own test shop pays", "No row belongs to the test shop.",
			func(r *rules) { r.free = "" }},
		{"the second round is free for merchants from before 2016", "The condition r.Round > 1 stands in more than one place.",
			func(r *rules) { r.cheapSecond = 0 }},
		{"the extra charge starts at the tenth dispute of a night", "Count[r.Merchant] > 10 needs a merchant with at least ten disputes in one night.",
			func(r *rules) { r.included = 9 }},
		{"a dispute that costs nothing doesn't count towards the ten", "Look at where Count goes up, and at the two places after it where a row is skipped.",
			func(r *rules) { r.countFree = false }},
		{"the promise about December is forgotten", "No night runs in December, or nobody has more than ten disputes in it.",
			func(r *rules) { r.december = false }},
	} {
		t.Run("the made-up nights notice when "+change.when, func(t *testing.T) {
			changed := asItIs()
			change.to(&changed)
			for _, n := range nights {
				if changed.charge(n) != asItIs().charge(n) {
					return
				}
			}
			t.Errorf("all %d nights cost the same after this change, so nobody would notice it. %s", len(nights), change.hint)
		})
	}
}

// rules is a second copy of ChargeNight in which one thing can be changed.
type rules struct {
	largeAbove, step, limit, cheapSecond int64
	included                             int
	kestrel                              func(string) bool
	oldName, free                        string
	cheap                                []string
	countFree, december                  bool
}

func asItIs() rules {
	return rules{
		largeAbove: 100_000, step: 5, limit: 2500, cheapSecond: 900, included: 10,
		kestrel: func(id string) bool { return strings.HasPrefix(id, "M-1") },
		oldName: "proc_err", free: "M-21", cheap: []string{"M-2", "M-3", "M-9", "M-30"},
		countFree: true, december: true,
	}
}

func (c rules) charge(n Night) string {
	var file bytes.Buffer
	fmt.Fprintf(&file, "H;%s;%d\n", n.Run.Format(time.DateOnly), len(n.Rows))
	count, total := map[string]int{}, int64(0)
	for _, r := range n.Rows {
		costs := r.Merchant != c.free && r.Reason != "processing_error" && r.Reason != c.oldName
		if costs || c.countFree {
			count[r.Merchant]++
		}
		if !costs {
			continue
		}
		fee, second := int64(1500), int64(1500)
		if slices.Contains(c.cheap, r.Merchant) {
			fee, second = 900, c.cheapSecond
		}
		if r.Round > 1 {
			fee += second
		}
		if c.kestrel(r.Merchant) {
			fee += 1000
		}
		if r.Cents > c.largeAbove {
			fee += int64(float64(r.Cents) * percent / 100)
		}
		if count[r.Merchant] > c.included && (n.Run.Month() != time.December || !c.december) {
			fee += 500
		}
		fee -= fee % c.step
		if r.Merchant == "M-22" {
			fee = min(fee, c.limit)
		}
		fmt.Fprintf(&file, "%s;%s;%d\n", r.ID, r.Merchant, fee)
		total += fee
	}
	fmt.Fprintf(&file, "T;%d\n", total)
	return file.String()
}
