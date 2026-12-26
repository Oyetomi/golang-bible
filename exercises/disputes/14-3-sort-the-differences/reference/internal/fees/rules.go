package fees

import "time"

// terms are what a merchant pays, in cents.
type terms struct {
	round int64 // for each round of a dispute
	extra int64 // on top of that, once for each dispute
	limit int64 // the most that one dispute costs; 0 means there is no limit
	free  bool
}

var (
	standard   = terms{round: 1500}
	before2016 = terms{round: 900}
)

// agreed holds every merchant without the standard terms, and the reason.
var agreed = map[string]terms{
	"M-1":  {round: 1500, extra: 1000}, // Kestrel Tickets: so many disputes, agreed in June 2019
	"M-2":  before2016,
	"M-3":  before2016,
	"M-9":  before2016,                 // Harbour Hotels
	"M-21": {free: true},               // our own test shop
	"M-22": {round: 1500, limit: 2500}, // Juniper Books: in their contract since December 2018
	"M-30": before2016,                 // signed in 2017, but we promised it to them
}

// A Part is one line of a fee.
type Part struct {
	Name  string
	Cents int64 // below zero when it takes something off
}

// Parts works out what one dispute costs and shows how. nth says which dispute
// of the merchant's night it is. A dispute that costs nothing has no parts.
func Parts(d Dispute, nth int) []Part {
	t, ok := agreed[d.MerchantID]
	if !ok {
		t = standard
	}
	if t.free || ourMistake(d.Reason) {
		return nil
	}

	var parts []Part
	add := func(name string, cents int64) {
		if cents != 0 {
			parts = append(parts, Part{name, cents})
		}
	}
	add("first round", t.round)
	if d.Round > 1 {
		add("second round", t.round)
	}
	add("extra for many disputes", t.extra)
	if d.AmountCents > 100_000 { // above $1,000.00
		add("0.35% of a large amount", d.AmountCents*35/10_000)
	}
	if nth > 10 && d.OpenedAt.UTC().Month() != time.December {
		add("more than ten in one night", 500)
	}
	// Harbour Hotels has this in its contract. Everybody else gets it too,
	// because a second way to round would cost more than the cents.
	add("rounded down to 5 cents", -(sum(parts) % 5))
	if t.limit > 0 && sum(parts) > t.limit {
		add("limit in the contract", t.limit-sum(parts))
	}
	return parts
}

// ourMistake says whether Meridian caused the dispute.
func ourMistake(reason string) bool {
	// The import from Lagos still sends the old name.
	return reason == "processing_error" || reason == "proc_err"
}

// Fee is what one dispute costs, in cents.
func Fee(d Dispute, nth int) int64 { return sum(Parts(d, nth)) }

func sum(parts []Part) (cents int64) {
	for _, p := range parts {
		cents += p.Cents
	}
	return cents
}

// Rules answers with the rules in this file.
type Rules struct{}

func (Rules) Fees(n Night) ([]int64, error) {
	fees := make([]int64, len(n.Disputes))
	count := map[string]int{}
	for i, d := range n.Disputes {
		count[d.MerchantID]++
		fees[i] = Fee(d, count[d.MerchantID])
	}
	return fees, nil
}
