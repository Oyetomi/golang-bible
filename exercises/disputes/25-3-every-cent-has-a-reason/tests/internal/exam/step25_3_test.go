package exam

import (
	"slices"
	"strings"
	"testing"
)

func TestBooks(t *testing.T) {
	type cents = map[string]int64
	hold := func(round int) Entry {
		return Entry{"D-17", round, "hold", cents{"merchant/M-4": 4250, "held/M-4": -4250}}
	}
	won := func(round int) Entry {
		return Entry{"D-17", round, "won", cents{"held/M-4": 4250, "merchant/M-4": -4250}}
	}
	ends := func(round int, how string) Entry {
		return Entry{"D-17", round, how, cents{"held/M-4": 4250, "network": -4250}}
	}
	ours := Entry{"D-17", 1, "our fault", cents{"meridian": 4250, "merchant/M-4": -4250}}
	d := func(round int, status string) []Dispute {
		return []Dispute{{ID: "D-17", Merchant: "M-4", Payment: "P-88", Case: "88-1042", Cents: 4250, Round: round, Status: status}}
	}
	both := map[Pass]bool{{"88-1042", 1}: true, {"88-1042", 2}: true}
	for _, c := range []struct {
		name     string
		disputes []Dispute
		entries  []Entry
		passed   map[Pass]bool
		names    string // what a breach has to name, or empty when all is well
	}{
		{"it's open, and the money is held", d(1, "evidence_sent"), []Entry{hold(1)}, both, ""},
		{"it's open, and nothing is held: the books add up to zero, and Acme can spend the money", d(1, "needs_evidence"), nil, nil, "hold"},
		{"it was won, and the hold has ended", d(1, "won"), []Entry{hold(1), won(1)}, both, ""},
		{"it was won, and Acme's money is still held", d(1, "won"), []Entry{hold(1)}, both, "won"},
		{"nobody answered in time, and the cardholder keeps the money", d(1, "expired"), []Entry{hold(1), ends(1, "expired")}, nil, ""},
		{"it was lost, and Acme has paid twice", d(1, "lost"), []Entry{hold(1), ends(1, "lost"), ends(1, "lost")}, both, "lost"},
		{"it was won, and the books say lost", d(1, "won"), []Entry{hold(1), ends(1, "lost")}, both, "lost"},
		{"won, opened again and lost: each round has its own entries", d(2, "lost"), []Entry{hold(1), won(1), hold(2), ends(2, "lost")}, both, ""},
		{"in the second round, nobody held the money again", d(2, "needs_evidence"), []Entry{hold(1), won(1)}, both, "round 2"},
		{"we were too late for the card network, so Meridian pays", d(1, "lost"), []Entry{hold(1), ends(1, "lost"), ours}, nil, ""},
		{"we were too late for the card network, and Acme has paid for it", d(1, "lost"), []Entry{hold(1), ends(1, "lost")}, nil, "our fault"},
		{"the card network had it in time, and Meridian pays all the same", d(1, "lost"), []Entry{hold(1), ends(1, "lost"), ours}, both, "our fault"},
		{"a cent is missing from the hold", d(1, "needs_evidence"), []Entry{{"D-17", 1, "hold", cents{"merchant/M-4": 4249, "held/M-4": -4249}}}, nil, "hold"},
		{"the books know a dispute that isn't there", nil, []Entry{hold(1)}, nil, "D-17"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := Books(c.disputes, c.entries, c.passed)
			if c.names == "" {
				if len(got) != 0 {
					t.Errorf("the books are right, and Books found %v; want nothing", got)
				}
				return
			}
			if !slices.ContainsFunc(got, func(b Breach) bool { return b.Promise == Money && strings.Contains(b.What, c.names) }) {
				t.Errorf("the books are wrong. A breach has to name %q, and Books found %v", c.names, got)
			}
		})
	}
	t.Run("a dispute that our staff opened by hand never goes to the card network", func(t *testing.T) {
		byHand := d(1, "lost")
		byHand[0].Case = ""
		if got := Books(byHand, []Entry{hold(1), ends(1, "lost")}, nil); len(got) != 0 {
			t.Errorf("nobody was late, and Books found %v; want nothing", got)
		}
	})
}
