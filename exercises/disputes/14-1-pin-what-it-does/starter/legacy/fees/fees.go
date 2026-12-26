// Package fees charges merchants for their disputes.
//
// Cron starts it at 00:30 for the disputes of the day before. Billing fetches
// the file at 06:00 and books it. Nobody looks at it in between, so be careful
// in here.
package fees

import (
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
)

// Now is the clock. A test can put another one here.
// TODO: the code below doesn't use it yet.
var Now = time.Now

// Row is one line of the nightly export.
type Row struct {
	ID       string // D-17
	Merchant string // M-4
	Cents    int64  // the disputed amount
	Reason   string
	Opened   time.Time
	Round    int // 2 when the issuer came back for more
}

// Merchants who don't pay the normal price:
//
//	o  signed before 2016, old price
//	f  free
//	l  has a limit, see limits
//	g  gold. We stopped that in 2018, but leave it in, M-12 may come back
var kinds = map[string]string{
	"M-2":  "o",
	"M-3":  "o",
	"M-9":  "o",
	"M-21": "f", // our own test shop
	"M-22": "l",
	"M-30": "o", // signed in 2017, but Petra promised it to them
}

// The most that a merchant pays for one dispute. Petra's mail of 12 Dec 2018.
var limits = map[string]int64{
	"M-22": 2500,
}

// Count is how many disputes each merchant had tonight, for the extra charge.
// It has to be empty when a night starts. Cron starts a new process every
// time, so it is.
var Count = map[string]int{}

// Version is the layout of the file. Billing takes 2 since March 2017.
var Version = 2

const percent = 0.35 // on top, for the big ones

// ChargeNight works out what everybody pays and writes the file for billing.
func ChargeNight(rows []Row, out io.Writer) error {
	if Version >= 2 {
		fmt.Fprintf(out, "H;%s;%d\n", time.Now().Format("2006-01-02"), len(rows))
	}
	var total int64
	for _, r := range rows {
		if r.ID == "" || r.Merchant == "" {
			// the export of 4 May 2018 had an empty line in the middle
			return errors.New("fees: bad row, total so far " + strconv.FormatInt(total, 10))
		}
		Count[r.Merchant] = Count[r.Merchant] + 1
		kind := kinds[r.Merchant]
		if kind == "f" {
			continue
		}
		// Our own mistake, so they don't pay. proc_err is from the Lagos
		// import, it still sends the old names.
		if r.Reason == "processing_error" || r.Reason == "proc_err" {
			continue
		}

		var fee int64
		if kind == "o" {
			fee = 900
			if r.Round > 1 {
				fee = fee + 900
			}
		} else if kind == "g" {
			fee = 700
			if r.Cents < 2000 {
				fee = 500
			}
			if r.Round > 1 {
				fee = fee + 700
			}
		} else {
			fee = 1500
			if r.Round > 1 {
				// all the work twice
				fee = fee * 2
			}
		}
		// Kestrel Tickets has so many that they pay more. Agreed June 2019.
		if strings.HasPrefix(r.Merchant, "M-1") {
			fee = fee + 1000
		}
		// a bit on top for the big ones
		if r.Cents > 100000 {
			fee = fee + int64(float64(r.Cents)*percent/100)
		}
		// More than ten in one night is extra work for the team. Not in
		// December, sales promised that on stage.
		if Count[r.Merchant] > 10 && time.Now().Month() != time.December {
			fee = fee + 500
		}
		// Billing can't book single cents. (2015. Still true??)
		fee = fee / 5 * 5
		if kind == "l" && fee > limits[r.Merchant] {
			fee = limits[r.Merchant]
		}

		total = total + fee
		if Version >= 2 {
			fmt.Fprintf(out, "%s;%s;%d\n", r.ID, r.Merchant, fee)
		} else {
			fmt.Fprintf(out, "%-10s%-10s%10s\n", r.ID, r.Merchant, dollars(fee))
		}
	}
	if Version >= 2 {
		fmt.Fprintf(out, "T;%d\n", total)
	}
	return nil
}

// dollars is for the old layout. They wanted a comma.
func dollars(cents int64) string {
	s := strconv.FormatInt(cents, 10)
	for len(s) < 3 {
		s = "0" + s
	}
	return s[:len(s)-2] + "," + s[len(s)-2:]
}

// Quote is for the support page: what would a dispute cost this merchant?
// Copied from ChargeNight. KEEP THEM THE SAME!
func Quote(merchant string, cents int64) string {
	kind := kinds[merchant]
	if kind == "f" {
		return "free"
	}
	var fee int64
	if kind == "o" {
		fee = 900
	} else if kind == "g" {
		fee = 700
		if cents < 2000 {
			fee = 500
		}
	} else {
		fee = 1500
	}
	if merchant == "M-1" {
		fee = fee + 1000
	}
	if cents > 50000 {
		fee = fee + int64(float64(cents)*percent/100)
	}
	return dollars(fee)
}
