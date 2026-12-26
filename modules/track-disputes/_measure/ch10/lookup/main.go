// Lookup takes the time of finding a rule and working out both dates from it, beside the
// time of opening a whole dispute.
package main

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"meridian/internal/disputes"
	"meridian/internal/rulebook"
)

var (
	sink    time.Time
	dispute disputes.Dispute
)

func main() {
	opened := time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC)
	details := disputes.Details{MerchantID: "M-4", PaymentID: "P-88", AmountMinor: 4250, Currency: "USD", Reason: "goods_not_received"}
	for _, what := range []struct {
		name string
		do   func(*testing.B)
	}{
		{"the edition and the rule", func(b *testing.B) {
			for b.Loop() {
				edition, _ := rulebook.Network.On(opened)
				if edition.Rules["goods_not_received"].Days == 24 {
					sink = opened
				}
			}
		}},
		{"with the network's deadline", func(b *testing.B) {
			for b.Loop() {
				edition, _ := rulebook.Network.On(opened)
				sink = rulebook.Deadline(opened, edition.Rules["goods_not_received"].Days)
			}
		}},
		{"a whole Open", func(b *testing.B) {
			for b.Loop() {
				dispute, _ = disputes.Open(details, opened)
			}
		}},
	} {
		var ns []float64
		for range 9 {
			r := testing.Benchmark(what.do)
			ns = append(ns, float64(r.T.Nanoseconds())/float64(r.N))
		}
		slices.Sort(ns)
		fmt.Printf("%-28s median %4.0f ns, from %4.0f to %4.0f in 9 runs\n", what.name, ns[4], ns[0], ns[8])
	}
}
