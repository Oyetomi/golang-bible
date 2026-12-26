package fees_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"meridian/internal/fees"
)

// dispute returns D-17 with one thing changed.
func dispute(change func(*fees.Dispute)) fees.Dispute {
	d := fees.Dispute{
		ID: "D-17", MerchantID: "M-4", AmountCents: 4250, Reason: "goods_not_received",
		OpenedAt: time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC), Round: 1,
	}
	if change != nil {
		change(&d)
	}
	return d
}

func TestDifferencesAreDecided(t *testing.T) {
	t.Run("every difference in three real nights has a decision behind it", func(t *testing.T) {
		nights, _ := recorded(t, oldRecording)
		var open []string
		s, h := compare(fees.Old{}, fees.Rules{})
		for _, n := range nights {
			if _, err := s.Fees(n); err != nil {
				t.Fatal(err)
			}
		}
		for _, diff := range h.differences {
			if fees.Explain(diff) == "" {
				d := diff.Dispute
				open = append(open, fmt.Sprintf("%s %-5s $%d.%02d %s, round %d: old %d, new %d", d.ID, d.MerchantID, d.AmountCents/100, d.AmountCents%100, d.Reason, d.Round, diff.Old, diff.New))
			}
		}
		if len(h.trouble) > 0 {
			t.Errorf("the new rules couldn't answer: %v", h.trouble)
		}
		if len(open) > 0 {
			t.Errorf("%d differences, and nobody has decided about %d of them. The first ones:\n%s",
				len(h.differences), len(open), strings.Join(open[:min(len(open), 8)], "\n"))
		}
	})
	t.Run("a difference that nobody decided has no explanation", func(t *testing.T) {
		// M-14 paid $10.00 too much, and that's decided. One cent more isn't.
		diff := fees.Difference{Dispute: dispute(func(d *fees.Dispute) { d.MerchantID = "M-14" }), Nth: 1, Old: 2501, New: 1500}
		if got := fees.Explain(diff); got != "" {
			t.Errorf("Explain gave the reason %q for an old answer of 2501; want none, because the known mistake leads to 2500", got)
		}
	})
}

func TestRules(t *testing.T) {
	amount := func(cents int64) func(*fees.Dispute) { return func(d *fees.Dispute) { d.AmountCents = cents } }
	merchant := func(id string, round int) func(*fees.Dispute) {
		return func(d *fees.Dispute) { d.MerchantID, d.Round = id, round }
	}
	for _, tc := range []struct {
		name   string
		change func(*fees.Dispute)
		nth    int
		want   int64
	}{
		{"an ordinary dispute costs $15.00", nil, 1, 1500},
		{"a dispute of exactly $1,000.00 pays nothing on top", amount(100_000), 1, 1500},
		{"above $1,000.00 there is 0.35% on top, rounded down to 5 cents", amount(123_456), 1, 1930},
		{"proc_err is our own mistake too, so it costs nothing", func(d *fees.Dispute) { d.Reason = "proc_err" }, 1, 0},
		{"Juniper Books never pays more than $25.00 for one dispute", merchant("M-22", 2), 1, 2500},
		{"Kestrel Tickets pays $10.00 extra", merchant("M-1", 1), 1, 2500},
		{"M-14 isn't Kestrel Tickets and pays no extra", merchant("M-14", 1), 1, 1500},
		{"the eleventh dispute of a night costs $5.00 more", nil, 11, 2000},
		{"the eleventh dispute of a night costs no more in December", func(d *fees.Dispute) { d.OpenedAt = time.Date(2027, time.December, 31, 9, 0, 0, 0, time.UTC) }, 11, 1500},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := dispute(tc.change)
			if got := fees.Fee(d, tc.nth); got != tc.want {
				t.Errorf("Fee for %s of merchant %s, %d cents, reason %s, round %d, as number %d of the night = %d; want %d.\nIts parts are %+v",
					d.ID, d.MerchantID, d.AmountCents, d.Reason, d.Round, tc.nth, got, tc.want, fees.Parts(d, tc.nth))
			}
		})
	}
	t.Run("the parts of a fee add up to the fee", func(t *testing.T) {
		for _, d := range []fees.Dispute{dispute(nil), dispute(amount(123_456)), dispute(merchant("M-22", 2))} {
			var sum int64
			for _, p := range fees.Parts(d, 11) {
				sum += p.Cents
			}
			if got := fees.Fee(d, 11); got != sum {
				t.Errorf("Fee says %d, and the parts %+v add up to %d", got, fees.Parts(d, 11), sum)
			}
		}
	})
}
