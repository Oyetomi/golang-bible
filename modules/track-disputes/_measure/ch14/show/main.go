// Show prints the files and answers that the chapter quotes.
package main

import (
	"bytes"
	"fmt"
	"log"
	"os"
	"time"

	"meridian/internal/fees"
	old "meridian/legacy/fees"
)

func main() {
	run := time.Date(2027, time.March, 2, 0, 30, 0, 0, time.UTC)
	opened := run.Add(-15*time.Hour - 30*time.Minute)
	night := fees.Night{Run: run, Disputes: []fees.Dispute{
		{ID: "D-17", MerchantID: "M-4", AmountCents: 4250, Reason: "goods_not_received", OpenedAt: opened, Round: 1},
		{ID: "D-18", MerchantID: "M-14", AmountCents: 4250, Reason: "goods_not_received", OpenedAt: opened, Round: 1},
		{ID: "D-19", MerchantID: "M-9", AmountCents: 123456, Reason: "not_as_described", OpenedAt: opened, Round: 1},
		{ID: "D-20", MerchantID: "M-21", AmountCents: 100, Reason: "duplicate", OpenedAt: opened, Round: 1},
	}}

	fmt.Println("-- billing's file, from the old code")
	check(fees.ChargeNight(night, fees.Old{}, os.Stdout))

	fmt.Println("\n-- the same night a second time in the same process, without clearing Count")
	var rows []old.Row
	for i := range 6 {
		rows = append(rows, old.Row{ID: fmt.Sprintf("D-%d", 31+i), Merchant: "M-4", Cents: 4250, Reason: "duplicate", Opened: opened, Round: 1})
	}
	clear(old.Count)
	for range 2 {
		var file bytes.Buffer
		check(old.ChargeNight(rows, &file))
		fmt.Print(file.String())
	}

	fmt.Println("\n-- one night, and the clock of the machine that runs it")
	for i := range 6 {
		rows = append(rows, old.Row{ID: fmt.Sprintf("D-%d", 37+i), Merchant: "M-4", Cents: 4250, Reason: "duplicate", Opened: opened, Round: 1})
	}
	for _, at := range []time.Time{time.Date(2027, time.November, 30, 23, 59, 0, 0, time.UTC), time.Date(2027, time.December, 1, 0, 0, 0, 0, time.UTC)} {
		clear(old.Count)
		old.Now = func() time.Time { return at }
		var file bytes.Buffer
		check(old.ChargeNight(rows, &file))
		lines := bytes.Split(bytes.TrimSpace(file.Bytes()), []byte("\n"))
		fmt.Printf("%s   %s\n", at.Format("2 Jan 15:04"), lines[len(lines)-1])
	}

	fmt.Println("\n-- what the comparison reports")
	side := fees.SideBySide{Old: fees.Old{}, New: fees.Rules{},
		Report: func(d fees.Difference) {
			fmt.Printf("%s of %s: old %d, new %d: %s\n", d.Dispute.ID, d.Dispute.MerchantID, d.Old, d.New, fees.Explain(d))
		},
		Trouble: func(err error) { log.Fatal(err) },
	}
	_, err := side.Fees(night)
	check(err)

	fmt.Println("\n-- a fee that can explain itself: Harbour Hotels, $1,234.56")
	for _, p := range fees.Parts(night.Disputes[2], 1) {
		fmt.Printf("%-26s %6d\n", p.Name, p.Cents)
	}
	fmt.Printf("%-26s %6d\n", "fee", fees.Fee(night.Disputes[2], 1))

	fmt.Println("\n-- a round amount where the float64 is a hair too low")
	for cents := int64(110_000); cents <= 1_000_000; cents += 10_000 {
		if exact := cents * 35 / 10_000; int64(float64(cents)*0.35/100) != exact {
			var c, percent = float64(cents), 0.35
			fmt.Printf("0.35%% of $%d.00 is %d cents. float64 says %.17g, and int64 of that is %d\n", cents/100, exact, c*percent/100, int64(c*percent/100))
			break
		}
	}

	fmt.Println("\n-- the support page's copy of the rules, and the real ones, for M-14 and $42.50")
	got, err := fees.Old{}.Fees(night)
	check(err)
	fmt.Printf("Quote says %s, ChargeNight charges %d cents\n", old.Quote("M-14", 4250), got[1])
}

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
