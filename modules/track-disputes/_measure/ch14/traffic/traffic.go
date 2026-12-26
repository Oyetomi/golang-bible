// Package traffic makes up nights of disputes. The merchants, amounts and
// shares are invented. The same seed always gives the same nights.
package traffic

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"time"
)

// A Dispute has every field that the fee can depend on.
type Dispute struct {
	ID       string
	Merchant string
	Cents    int64
	Reason   string
	Opened   time.Time
	Round    int
}

// A Night is one run of the job, at 00:30 for the disputes of the day before.
type Night struct {
	Run      time.Time
	Disputes []Dispute
}

// usual is how many disputes a merchant has on an average day. The other
// merchants up to M-60 have two.
var usual = map[int]float64{1: 24, 7: 12, 13: 10, 9: 4, 4: 3, 22: 2.5, 30: 2.5}

const merchants = 60

// Nights returns one night for each day from first on.
func Nights(first time.Time, days int) []Night {
	rng := rand.New(rand.NewPCG(14, 2027))
	id := 10_000
	nights := make([]Night, days)
	for day := range nights {
		date := first.AddDate(0, 0, day)
		n := Night{Run: date.AddDate(0, 0, 1).Add(30 * time.Minute)}
		for m := 1; m <= merchants; m++ {
			mean := 2.0
			if special, ok := usual[m]; ok {
				mean = special
			}
			for range int(max(0, mean+rng.NormFloat64()*mean/3+rng.Float64())) {
				n.Disputes = append(n.Disputes, Dispute{
					Merchant: fmt.Sprintf("M-%d", m),
					Cents:    amount(rng),
					Reason:   reason(rng),
					Opened:   date.Add(time.Duration(rng.IntN(24*60*60)) * time.Second),
					Round:    1 + chance(rng, 6),
				})
			}
		}
		slices.SortStableFunc(n.Disputes, func(a, b Dispute) int { return a.Opened.Compare(b.Opened) })
		for i := range n.Disputes {
			id++
			n.Disputes[i].ID = fmt.Sprintf("D-%d", id)
		}
		nights[day] = n
	}
	return nights
}

func amount(rng *rand.Rand) int64 {
	switch p := rng.IntN(100); {
	case p < 45: // everyday prices, such as $42.50
		return int64(5+rng.IntN(75))*100 + []int64{0, 50, 95, 99}[rng.IntN(4)]
	case p < 88:
		return 8_000 + rng.Int64N(92_000)
	case p < 89: // exactly $1,000.00
		return 100_000
	case p < 94: // a round price: $1,100.00, $1,200.00 and so on
		return int64(11+rng.IntN(60)) * 10_000
	default:
		return 100_001 + rng.Int64N(600_000)
	}
}

func reason(rng *rand.Rand) string {
	switch p := rng.IntN(100); {
	case p < 40:
		return "not_recognised"
	case p < 75:
		return "goods_not_received"
	case p < 89:
		return "not_as_described"
	case p < 97:
		return "duplicate"
	case p < 99:
		return "processing_error"
	default:
		return "proc_err"
	}
}

// chance is 1 in percent of the cases, and 0 in the others.
func chance(rng *rand.Rand, percent int) int {
	if rng.IntN(100) < percent {
		return 1
	}
	return 0
}
