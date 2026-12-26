package fees

import (
	"fmt"
	"time"
)

// A Night is one run of ChargeNight.
type Night struct {
	Run  time.Time // when cron starts it: 00:30, for the disputes of the day before
	Rows []Row
}

// edges returns nights that we made up while reading ChargeNight. For each of
// its conditions there is a dispute on both sides.
func edges() []Night {
	// Twelve disputes of one merchant. The third is our own mistake.
	busy := make([]Row, 12)
	for i := range busy {
		busy[i] = Row{Merchant: "M-4", Cents: 4250, Reason: "not_recognised", Round: 1}
	}
	busy[2].Reason = "processing_error"

	special := []Row{
		{Merchant: "M-5", Cents: 100000, Reason: "duplicate", Round: 1},        // not above $1,000.00
		{Merchant: "M-5", Cents: 100001, Reason: "duplicate", Round: 1},        // just above it
		{Merchant: "M-5", Cents: 123456, Reason: "duplicate", Round: 1},        // 0.35% of it isn't a multiple of 5
		{Merchant: "M-1", Cents: 4250, Reason: "duplicate", Round: 1},          // Kestrel Tickets
		{Merchant: "M-14", Cents: 4250, Reason: "duplicate", Round: 1},         // not Kestrel Tickets
		{Merchant: "M-5", Cents: 4250, Reason: "proc_err", Round: 1},           // the old name
		{Merchant: "M-22", Cents: 4250, Reason: "duplicate", Round: 2},         // 3000 without the limit
		{Merchant: "M-30", Cents: 4250, Reason: "duplicate", Round: 1},         // a promise
		{Merchant: "M-21", Cents: 4250, Reason: "duplicate", Round: 1},         // our own test shop
		{Merchant: "M-2", Cents: 4250, Reason: "not_as_described", Round: 2},   // second round, old price
		{Merchant: "M-5", Cents: 4250, Reason: "not_as_described", Round: 2},   // second round, normal price
		{Merchant: "M-9", Cents: 110000, Reason: "not_as_described", Round: 1}, // a round amount
	}
	return []Night{
		night(time.March, append(special, busy...)),
		night(time.December, busy),
	}
}

// night gives the rows an id and the day before the run as their date.
func night(month time.Month, rows []Row) Night {
	n := Night{Run: time.Date(2027, month, 16, 0, 30, 0, 0, time.UTC)}
	for i, r := range rows {
		r.ID = fmt.Sprintf("D-%d", i+1)
		r.Opened = n.Run.Add(-12 * time.Hour)
		n.Rows = append(n.Rows, r)
	}
	return n
}
