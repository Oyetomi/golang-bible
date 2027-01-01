// Command rounding works out the tax of 100,000 statements in both ways and counts how
// often they differ. The fees come from the rules of chapter 14.
package main

import (
	"fmt"
	"log"
	"math/rand/v2"
	"time"

	"meridian/internal/fees"
	"meridian/internal/money"
	"meridian/internal/statements"
)

const all = 100_000

func main() {
	r := rand.New(rand.NewPCG(26, 2027))
	fmt.Printf("%d statements with 1 to 40 fees, 19%% tax\n\n", all)
	differ, most, by, sum := 0, int64(0), map[int64]int{}, int64(0)
	perSize := map[int][2]int{} // statements and differences, by number of fees
	for range all {
		var lines []statements.Line
		var each int64
		for i := range 1 + r.IntN(40) {
			// One dispute in ten is about more than $1,000. Only those have uneven fees.
			amount := 500 + r.Int64N(99_500)
			if r.IntN(10) == 0 {
				amount = 100_100 + r.Int64N(300_000)
			}
			d := fees.Dispute{
				ID: "D-1", MerchantID: "M-4", AmountCents: amount, Reason: "goods_not_received",
				OpenedAt: time.Date(2027, 3, 1+r.IntN(28), 9, 0, 0, 0, time.UTC), Round: 1,
			}
			net, err := money.New(fees.Fee(d, 1), "USD")
			if err != nil {
				log.Fatal(err)
			}
			line := statements.Line{Text: fmt.Sprint(i), Net: net, Rate: 1900}
			lines = append(lines, line)
			alone, err := statements.Add([]statements.Line{line})
			if err != nil {
				log.Fatal(err)
			}
			each += alone.Tax.Minor()
		}
		together, err := statements.Add(lines)
		if err != nil {
			log.Fatal(err)
		}
		size := (len(lines) - 1) / 10
		count := perSize[size]
		count[0]++
		if d := each - together.Tax.Minor(); d != 0 {
			differ++
			count[1]++
			by[d]++
			sum += d
			most = max(most, d, -d)
		}
		perSize[size] = count
	}
	fmt.Printf("differ:           %d of %d\n", differ, all)
	fmt.Printf("most cents apart: %d\n", most)
	fmt.Printf("all together:     %+d cents when each line is rounded\n\n", sum)
	for size := range 4 {
		fmt.Printf("%2d to %2d fees: %5.1f%% of the statements differ\n", size*10+1, size*10+10, 100*float64(perSize[size][1])/float64(perSize[size][0]))
	}
	fmt.Println()
	for d := -most; d <= most; d++ {
		if d != 0 {
			fmt.Printf("%+d cents: %d\n", d, by[d])
		}
	}
}
