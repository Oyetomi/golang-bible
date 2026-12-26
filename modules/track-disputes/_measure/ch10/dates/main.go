// Dates opens the same 10,000 invented cases under the old rules and under the new ones,
// and counts the days in four ways. All moments are invented too: evenly spread over the
// hours of March and April 2027, with a fixed seed, so every run prints the same.
package main

import (
	"fmt"
	"log"
	"math/rand/v2"
	"slices"
	"time"

	"meridian/internal/disputes"
	"meridian/internal/rulebook"
)

const cases = 10_000

// One is one invented case, with what the finished program says about it.
type one struct {
	reason            string
	opened            time.Time
	network, merchant time.Time
}

func main() {
	log.SetFlags(0)
	start := time.Date(2027, time.March, 1, 5, 0, 0, 0, time.UTC) // the first moment of March for the network
	change := rulebook.Network[1].From
	random := rand.New(rand.NewPCG(10, 2027))
	all := make([]one, cases)
	for i := range all {
		// Half are about goods that never came, and one in ten about a processing error.
		reason := "goods_not_received"
		switch n := random.IntN(100); {
		case n < 25:
			reason = "not_as_described"
		case n < 40:
			reason = "duplicate"
		case n < 50:
			reason = "processing_error"
		}
		opened := start.Add(time.Duration(random.Int64N(int64(61 * 24 * time.Hour)))).Truncate(time.Second)
		d, err := disputes.Open(disputes.Details{MerchantID: "M-4", PaymentID: "P-88", AmountMinor: 4250, Currency: "USD", Reason: reason}, opened)
		if err != nil {
			log.Fatal(err)
		}
		all[i] = one{reason, opened, d.AnswerBy(), d.EvidenceDueAt()}
	}
	var march, april []one
	for _, c := range all {
		if c.opened.Before(change) {
			march = append(march, c)
		} else {
			april = append(april, c)
		}
	}
	fmt.Printf("%d cases: %d from March, %d from April\n\n", cases, len(march), len(april))

	fmt.Println("1. The same cases under the rules from January and under those from April")
	compare(all, "January", "April", rulebook.Network[0], rulebook.Network[1])

	fmt.Println("\n2. A program that always takes today's rules")
	fmt.Println("   Its answers for the cases from March, after 1 April:")
	wrong(march, rulebook.Network[1])
	fmt.Println("   Its answers for the cases from April, as long as nobody has typed in the new rules:")
	wrong(april, rulebook.Network[0])

	fmt.Println("\n3. Four ways to count the same days, against the network's own calendar")
	newYork, berlin := zone("America/New_York"), zone("Europe/Berlin")
	for _, way := range []struct {
		name  string
		until func(opened time.Time, days int) time.Time
	}{
		{"24 hours for each day", func(opened time.Time, days int) time.Time { return opened.Add(time.Duration(days) * 24 * time.Hour) }},
		{"calendar days in UTC", endOfDay(time.UTC)},
		{"calendar days in Berlin", endOfDay(berlin)},
		{"calendar days in New York", endOfDay(newYork)},
	} {
		count(way.name, all, way.until)
	}
}

// merchant is what evidenceDue does, for a deadline that somebody else has worked out.
func merchant(opened, network time.Time) time.Time {
	due := opened.Add(disputes.EvidenceWindow)
	if latest := network.Add(-disputes.HandOver); latest.Before(due) {
		return latest
	}
	return due
}

func compare(all []one, oldName, newName string, before, after rulebook.Edition) {
	var network, merchants int
	perReason := map[string][2]int{}
	for _, c := range all {
		a, b := rulebook.Deadline(c.opened, before.Rules[c.reason].Days), rulebook.Deadline(c.opened, after.Rules[c.reason].Days)
		n := perReason[c.reason]
		if !a.Equal(b) {
			network++
			n[0]++
		}
		if !merchant(c.opened, a).Equal(merchant(c.opened, b)) {
			merchants++
			n[1]++
		}
		perReason[c.reason] = n
	}
	fmt.Printf("   the network's date differs for %d, the merchant's for %d\n", network, merchants)
	for _, reason := range []string{"goods_not_received", "not_as_described", "duplicate", "processing_error"} {
		fmt.Printf("     %-18s  %2d and %2d days: network %4d, merchant %4d\n", reason, before.Rules[reason].Days, after.Rules[reason].Days, perReason[reason][0], perReason[reason][1])
	}
}

func wrong(some []one, rules rulebook.Edition) {
	var network, merchants int
	for _, c := range some {
		got := rulebook.Deadline(c.opened, rules.Rules[c.reason].Days)
		if !got.Equal(c.network) {
			network++
		}
		if !merchant(c.opened, got).Equal(c.merchant) {
			merchants++
		}
	}
	fmt.Printf("     of %d, %d get a wrong date from the network, and %d merchants a wrong date from us\n", len(some), network, merchants)
}

func count(name string, all []one, until func(time.Time, int) time.Time) {
	var early, late []time.Duration
	var merchants int
	for _, c := range all {
		edition, _ := rulebook.Network.On(c.opened)
		got := until(c.opened, edition.Rules[c.reason].Days)
		switch off := got.Sub(c.network); {
		case off < 0:
			early = append(early, -off)
		case off > 0:
			late = append(late, off)
		}
		if !merchant(c.opened, got).Equal(c.merchant) {
			merchants++
		}
	}
	fmt.Printf("   %-26s right %5d  too early %5d (%s)  too late %5d (%s)  merchant's date wrong %4d\n",
		name, len(all)-len(early)-len(late), len(early), spread(early), len(late), spread(late), merchants)
}

func spread(off []time.Duration) string {
	if len(off) == 0 {
		return "-"
	}
	slices.Sort(off)
	h := func(d time.Duration) string { return fmt.Sprintf("%.1f", d.Hours()) }
	if off[0] == off[len(off)-1] {
		return h(off[0]) + " h"
	}
	return h(off[0]) + " to " + h(off[len(off)-1]) + " h"
}

// endOfDay counts like rulebook.Deadline, on somebody else's calendar.
func endOfDay(where *time.Location) func(time.Time, int) time.Time {
	return func(opened time.Time, days int) time.Time {
		year, month, day := opened.In(where).Date()
		return time.Date(year, month, day+days+1, 0, 0, 0, 0, where)
	}
}

func zone(name string) *time.Location {
	l, err := time.LoadLocation(name)
	if err != nil {
		log.Fatal(err)
	}
	return l
}
