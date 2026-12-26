// Cost measures how long one night of fees takes with the old code, with the
// new code, and with both side by side. The nights are the same each time.
package main

import (
	"flag"
	"fmt"
	"io"
	"log"
	"slices"
	"time"

	"meridian/internal/fees"
	"meridian/measure/traffic"
)

func main() {
	runs := flag.Int("runs", 9, "how often each of them does the whole year")
	flag.Parse()

	disputes := 0
	var nights []fees.Night
	for _, made := range traffic.Nights(time.Date(2027, time.January, 1, 0, 0, 0, 0, time.UTC), 365) {
		n := fees.Night{Run: made.Run}
		for _, d := range made.Disputes {
			n.Disputes = append(n.Disputes, fees.Dispute{ID: d.ID, MerchantID: d.Merchant, AmountCents: d.Cents, Reason: d.Reason, OpenedAt: d.Opened, Round: d.Round})
		}
		disputes += len(n.Disputes)
		nights = append(nights, n)
	}

	differences := 0
	both := fees.SideBySide{
		Old: fees.Old{}, New: fees.Rules{},
		Report:  func(fees.Difference) { differences++ },
		Trouble: func(err error) { log.Fatal(err) },
	}
	cases := []struct {
		name string
		code interface {
			Fees(fees.Night) ([]int64, error)
		}
		perNight []time.Duration
	}{{name: "old code, through the seam", code: fees.Old{}}, {name: "new code", code: fees.Rules{}}, {name: "side by side", code: both}}

	// Round after round, so that a busy moment of the machine hits all three.
	for run := range *runs + 1 {
		for i := range cases {
			start := time.Now()
			for _, n := range nights {
				got, err := cases[i].code.Fees(n)
				if err != nil {
					log.Fatal(err)
				}
				fmt.Fprint(io.Discard, got[0])
			}
			if took := time.Since(start); run > 0 { // the first round warms up
				cases[i].perNight = append(cases[i].perNight, took/time.Duration(len(nights)))
			}
		}
	}

	fmt.Printf("%d runs over %d nights, %.0f disputes in a night on average\n", *runs, len(nights), float64(disputes)/float64(len(nights)))
	fmt.Printf("times for one night, in microseconds\n\n%-28s %8s %8s %8s\n", "", "median", "fastest", "slowest")
	for _, c := range cases {
		slices.Sort(c.perNight)
		us := func(d time.Duration) float64 { return float64(d.Nanoseconds()) / 1000 }
		fmt.Printf("%-28s %8.1f %8.1f %8.1f\n", c.name, us(c.perNight[len(c.perNight)/2]), us(c.perNight[0]), us(c.perNight[len(c.perNight)-1]))
	}
	fmt.Printf("\n%d differences were reported in each run of side by side\n", differences/(*runs+1))
}
