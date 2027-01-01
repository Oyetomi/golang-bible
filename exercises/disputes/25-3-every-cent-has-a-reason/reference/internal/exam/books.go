package exam

import "maps"

// Books compares the ledger with the disputes. passed has the evidence that the card network
// has got from us.
func Books(disputes []Dispute, entries []Entry, passed map[Pass]bool) []Breach {
	type key struct {
		dispute string
		round   int
		reason  string
	}
	want := map[key]map[string]int64{}
	for _, d := range disputes {
		merchant, held := "merchant/"+d.Merchant, "held/"+d.Merchant
		for round := 1; round <= d.Round; round++ {
			end := d.Status
			if round < d.Round {
				end = "won" // or there wouldn't be a next round
			}
			want[key{d.ID, round, "hold"}] = map[string]int64{merchant: d.Cents, held: -d.Cents}
			switch end {
			case "won":
				want[key{d.ID, round, end}] = map[string]int64{held: d.Cents, merchant: -d.Cents}
			case "lost", "accepted", "expired":
				want[key{d.ID, round, end}] = map[string]int64{held: d.Cents, "network": -d.Cents}
			}
			// The merchant answered in time, and the card network never got it. That's our fault.
			if end == "lost" && d.Case != "" && !passed[Pass{d.Case, round}] {
				want[key{d.ID, round, "our fault"}] = map[string]int64{"meridian": d.Cents, merchant: -d.Cents}
			}
		}
	}

	var found []Breach
	for _, e := range entries {
		k := key{e.Dispute, e.Round, e.Reason}
		lines, ok := want[k]
		switch {
		case !ok:
			found = append(found, breach(Money, "%q is booked for round %d of %s, and there's no reason for it, or it's there twice", e.Reason, e.Round, e.Dispute))
		case !maps.Equal(lines, e.Lines):
			found = append(found, breach(Money, "%q for round %d of %s is booked as %v; want %v", e.Reason, e.Round, e.Dispute, e.Lines, lines))
		}
		delete(want, k) // found, so what's left at the end is missing
	}
	for k := range want {
		found = append(found, breach(Money, "%q for round %d of %s isn't in the books", k.reason, k.round, k.dispute))
	}
	return found
}
