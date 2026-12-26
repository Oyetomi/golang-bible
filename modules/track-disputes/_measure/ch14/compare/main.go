// Compare asks the old and the new fee code about a year of made-up disputes,
// at three stages of the work, and groups the differences by cause.
//
// To name a cause, it has a model of its own with one switch for each cause.
// For every dispute the model must give the same answer as the real old code
// and as the real new code. If it ever doesn't, the program stops. So a cause
// that isn't in the list can't hide.
package main

import (
	"fmt"
	"log"
	"math/bits"
	"slices"
	"strings"
	"time"

	"meridian/internal/fees"
	"meridian/measure/stages/forgot"
	"meridian/measure/stages/one"
	"meridian/measure/stages/two"
	"meridian/measure/traffic"
)

// The causes. Each is one bit, and a set of causes is a number.
const (
	boundary = 1 << iota
	oldName
	limit
	fiveCents
	kestrel
	december
	floats
	causes = iota
)

var names = [causes]string{
	"$1,000.00 counted as above $1,000.00",
	"proc_err not known",
	"Juniper's limit not known",
	"no rounding down to 5 cents",
	"Kestrel's extra for M-10 to M-19",
	"December by the run, not the dispute",
	"a float64 a hair too low",
}

var whose = [causes]string{"our mistake", "our mistake", "our mistake", "quirk", "their bug", "unclear rule", "their bug"}

// model works out a fee. The causes in the set are done the new way, the
// others the old way.
func model(d fees.Dispute, nth int, run time.Time, set int) int64 {
	newWay := func(cause int) bool { return set&cause != 0 }
	if d.MerchantID == "M-21" || d.Reason == "processing_error" || d.Reason == "proc_err" && !newWay(oldName) {
		return 0
	}
	round := int64(1500)
	if slices.Contains([]string{"M-2", "M-3", "M-9", "M-30"}, d.MerchantID) {
		round = 900
	}
	fee := round
	if d.Round > 1 {
		fee += round
	}
	if d.MerchantID == "M-1" || strings.HasPrefix(d.MerchantID, "M-1") && !newWay(kestrel) {
		fee += 1000
	}
	if d.AmountCents > 100_000 || d.AmountCents == 100_000 && newWay(boundary) {
		switch {
		case newWay(fiveCents):
			fee += (d.AmountCents*35 + 5_000) / 10_000
		case newWay(floats):
			fee += d.AmountCents * 35 / 10_000
		default:
			fee += int64(float64(d.AmountCents) * 0.35 / 100)
		}
	}
	month := run.Month()
	if newWay(december) {
		month = d.OpenedAt.Month()
	}
	if nth > 10 && month != time.December {
		fee += 500
	}
	if !newWay(fiveCents) {
		fee -= fee % 5
	}
	if d.MerchantID == "M-22" && !newWay(limit) {
		fee = min(fee, 2500)
	}
	return fee
}

type stage struct {
	name string
	code interface {
		Fees(fees.Night) ([]int64, error)
	}
	open int // the causes that make a difference at this stage

	count       [causes]int
	money       [causes]int64 // old minus new, in cents
	first       [causes]int   // the night on which it was first seen
	several     int
	differences int
}

func main() {
	nights := traffic.Nights(time.Date(2027, time.January, 1, 0, 0, 0, 0, time.UTC), 365)
	stages := []*stage{
		{name: "first draft", code: one.Rules{}, open: 1<<causes - 1},
		{name: "mistakes fixed", code: two.Rules{}, open: fiveCents | kestrel | december | floats},
		{name: "quirk kept", code: fees.Rules{}, open: kestrel | december | floats},
	}
	decisions := fees.Decisions
	all, undecided := 0, make([]int, len(decisions)+1) // after no decision, after one, and so on
	var charged, kept, tooMuch int64
	for night, made := range nights {
		n := toNight(made)
		all += len(n.Disputes)
		before, err := fees.Old{}.Fees(n)
		if err != nil {
			log.Fatal(err)
		}
		for _, s := range stages {
			after, err := s.code.Fees(n)
			if err != nil {
				log.Fatal(err)
			}
			count := map[string]int{}
			for i, d := range n.Disputes {
				count[d.MerchantID]++
				nth := count[d.MerchantID]
				if got := model(d, nth, n.Run, 0); got != before[i] {
					log.Fatalf("%+v: the old code says %d and the model %d", d, before[i], got)
				}
				if got := model(d, nth, n.Run, s.open); got != after[i] {
					log.Fatalf("%s: %+v: the new code says %d and the model %d", s.name, d, after[i], got)
				}
				if s == stages[2] {
					charged += before[i]
					tooMuch += before[i] - model(d, nth, n.Run, kestrel)
					for _, p := range fees.Parts(d, nth) {
						if p.Name == "rounded down to 5 cents" {
							kept -= p.Cents
						}
					}
				}
				if before[i] == after[i] {
					continue
				}
				s.differences++
				for k := 0; s == stages[2] && k <= len(decisions); k++ {
					fees.Decisions = decisions[:k]
					if fees.Explain(fees.Difference{Run: n.Run, Dispute: d, Nth: nth, Old: before[i], New: after[i]}) == "" {
						undecided[k]++
					}
				}
				s.add(d, nth, n.Run, night+1)
			}
		}
	}

	fmt.Printf("%d disputes in %d nights, all made up with a fixed seed\n\n", all, len(nights))
	fmt.Printf("%-13s %-37s", "whose", "cause")
	for _, s := range stages {
		fmt.Printf(" %14s", s.name)
	}
	fmt.Println()
	row := func(who, what string, value func(*stage) int) {
		fmt.Printf("%-13s %-37s", who, what)
		for _, s := range stages {
			fmt.Printf(" %14d", value(s))
		}
		fmt.Println()
	}
	for c := range causes {
		row(whose[c], names[c], func(s *stage) int { return s.count[c] })
	}
	row("", "more than one of these at once", func(s *stage) int { return s.several })
	row("", "ALL DIFFERENCES", func(s *stage) int { return s.differences })
	fmt.Printf("%-13s %-37s", "", "share of all disputes")
	for _, s := range stages {
		fmt.Printf(" %13.2f%%", 100*float64(s.differences)/float64(all))
	}
	last := stages[2]
	fmt.Printf("\n\nDifferences that nobody has decided about, at the last stage\n")
	fmt.Printf("%-48s %6d\n", "before the first decision", undecided[0])
	for k, d := range decisions {
		fmt.Printf("%-48s %6d\n", "and "+d.Name, undecided[k+1])
	}

	fmt.Printf("\n%-37s %12s %22s\n", "cause, when it is alone", "first seen", "old minus new, year")
	for c := range causes {
		s := stages[0]
		if last.open&(1<<c) != 0 {
			s = last
		} else if c == bits.TrailingZeros(fiveCents) {
			s = stages[1]
		}
		seen := "never"
		if s.first[c] > 0 {
			seen = fmt.Sprintf("night %d", s.first[c])
		}
		fmt.Printf("%-37s %12s %22s\n", names[c], seen, dollars(s.money[c]))
	}
	fmt.Printf("\nAll fees of the old code in the year: %s\n", dollars(charged))
	fmt.Printf("M-10 to M-19 paid too much:           %s\n", dollars(tooMuch))
	fmt.Printf("Rounding down to 5 cents gives away:  %s\n", dollars(kept))
	share(nights)
	tooWide(nights)
}

// add files a difference under its cause.
func (s *stage) add(d fees.Dispute, nth int, run time.Time, night int) {
	was, is := model(d, nth, run, 0), model(d, nth, run, s.open)
	for c := range causes {
		// Is this cause enough on its own to get from the old answer to the new?
		if s.open&(1<<c) != 0 && model(d, nth, run, 1<<c) == is {
			s.count[c]++
			s.money[c] += was - is
			if s.first[c] == 0 {
				s.first[c] = night
			}
			return
		}
	}
	s.several++
}

// share shows who moves at each step of FEES_SHARE.
func share(nights []traffic.Night) {
	fmt.Printf("\n%-12s %10s %22s\n", "FEES_SHARE", "merchants", "share of the disputes")
	for _, percent := range []int{0, 5, 10, 25, 50, 100} {
		side := fees.SideBySide{
			Old: constant(1), New: constant(2), Share: percent,
			Report: func(fees.Difference) {}, Trouble: func(err error) { log.Fatal(err) },
		}
		moved, disputes, all := map[string]bool{}, 0, 0
		for _, made := range nights {
			n := toNight(made)
			got, err := side.Fees(n)
			if err != nil {
				log.Fatal(err)
			}
			for i, d := range n.Disputes {
				all++
				if got[i] == 2 {
					moved[d.MerchantID] = true
					disputes++
				}
			}
		}
		fmt.Printf("%-12d %7d/60 %21.1f%%\n", percent, len(moved), 100*float64(disputes)/float64(all))
	}
}

// tooWide takes a copy of the finished code with a mistake in it: it forgets
// the second round. Then it counts how many of the wrong fees go unnoticed when
// a decision only looks at the merchant and not at the amount.
func tooWide(nights []traffic.Night) {
	wrong, strict, wide := 0, 0, 0
	for _, made := range nights {
		n := toNight(made)
		before, err := fees.Old{}.Fees(n)
		if err != nil {
			log.Fatal(err)
		}
		for i, d := range n.Disputes {
			nth := n.Nth(i)
			got := forgot.Fee(d, nth)
			if got == fees.Fee(d, nth) {
				continue
			}
			wrong++
			if got == before[i] {
				continue // the comparison sees no difference
			}
			if forgot.Explain(fees.Difference{Run: n.Run, Dispute: d, Nth: nth, Old: before[i], New: got}) != "" {
				strict++
			}
			if d.MerchantID != "M-1" && strings.HasPrefix(d.MerchantID, "M-1") {
				wide++
			}
		}
	}
	fmt.Printf("\nA new code that forgets the second round gets %d fees wrong.\n", wrong)
	fmt.Println("How many of them would count as decided?")
	fmt.Printf("%-48s %6d\n", "a decision has to give the old fee", strict)
	fmt.Printf("%-48s %6d\n", "everything of M-10 to M-19 is decided", wide)
}

// constant answers every dispute with the same number.
type constant int64

func (c constant) Fees(n fees.Night) ([]int64, error) {
	return slices.Repeat([]int64{int64(c)}, len(n.Disputes)), nil
}

func toNight(made traffic.Night) fees.Night {
	n := fees.Night{Run: made.Run}
	for _, d := range made.Disputes {
		n.Disputes = append(n.Disputes, fees.Dispute{ID: d.ID, MerchantID: d.Merchant, AmountCents: d.Cents, Reason: d.Reason, OpenedAt: d.Opened, Round: d.Round})
	}
	return n
}

func dollars(cents int64) string {
	sign := ""
	if cents < 0 {
		sign, cents = "-", -cents
	}
	return fmt.Sprintf("%s$%d.%02d", sign, cents/100, cents%100)
}
