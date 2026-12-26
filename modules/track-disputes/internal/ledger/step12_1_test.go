package ledger

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// shown returns lines as text, such as held/M-4 +42.50, in the order of the accounts.
func shown(lines []line) string {
	var list []string
	for _, l := range lines {
		list = append(list, fmt.Sprintf("%s %+.2f", l.account, float64(l.minor)/100)) // for a message only
	}
	slices.Sort(list)
	return strings.Join(list, ", ")
}

func TestBothSides(t *testing.T) {
	want := func(t *testing.T, what string, got []line, want ...line) {
		t.Helper()
		if shown(got) != shown(want) {
			t.Errorf("%s:\n  got  %s\n  want %s", what, shown(got), shown(want))
		}
		var sum int64
		for _, l := range got {
			sum += l.minor
		}
		if sum != 0 {
			t.Errorf("%s: the lines add up to %d cents; want 0, because money comes from somewhere and goes somewhere", what, sum)
		}
	}
	const acme = "M-4"
	t.Run("a win without early credits gives the merchant everything that was held", func(t *testing.T) {
		want(t, "42.50 are held, and M-4 wins", release(acme, openAmounts{held: 4250}),
			line{"held/M-4", 4250}, line{"merchant/M-4", -4250})
	})
	t.Run("a win after an early credit gives the merchant the rest", func(t *testing.T) {
		want(t, "42.50 are held, 20.00 were given early, and M-4 wins", release(acme, openAmounts{held: 4250, early: 2000}),
			line{"held/M-4", 4250}, line{"early/M-4", -2000}, line{"merchant/M-4", -2250})
	})
	t.Run("a win after everything was given early has no line for the merchant", func(t *testing.T) {
		want(t, "42.50 are held, 42.50 were given early, and M-4 wins", release(acme, openAmounts{held: 4250, early: 4250}),
			line{"held/M-4", 4250}, line{"early/M-4", -4250})
	})
	t.Run("a loss without early credits leaves the merchant's account alone", func(t *testing.T) {
		want(t, "42.50 are held, and M-4 loses", loss(acme, openAmounts{held: 4250}),
			line{"held/M-4", 4250}, line{"network", -4250})
	})
	t.Run("a loss after an early credit takes that credit back from the merchant", func(t *testing.T) {
		want(t, "42.50 are held, 20.00 were given early, and M-4 loses", loss(acme, openAmounts{held: 4250, early: 2000}),
			line{"held/M-4", 4250}, line{"network", -4250}, line{"early/M-4", -2000}, line{"merchant/M-4", 2000})
	})
	t.Run("after a win nothing is left on any account, and after a loss only what the network keeps", func(t *testing.T) {
		for _, early := range []int64{0, 1, 2000, 4250} {
			for _, end := range []struct {
				name string
				last func(string, openAmounts) []line
				want string
			}{
				{"wins", release, ""},
				{"loses", loss, "merchant/M-4 +42.50, network -42.50"},
			} {
				entries := [][]line{hold(acme, 4250), end.last(acme, openAmounts{held: 4250, early: early})}
				if early > 0 {
					entries = append(entries, earlyCredit(acme, early))
				}
				sums := map[account]int64{}
				for _, l := range slices.Concat(entries...) {
					sums[l.account] += l.minor
				}
				var left []line
				for a, minor := range sums {
					if minor != 0 {
						left = append(left, line{a, minor})
					}
				}
				if shown(left) != end.want {
					t.Errorf("42.50 were held, %d cents were given early, and M-4 %s. All entries together leave %q; want %q", early, end.name, shown(left), end.want)
				}
			}
		}
	})
}
