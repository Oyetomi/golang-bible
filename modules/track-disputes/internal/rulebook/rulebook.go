// Package rulebook holds what the card network prescribes for each reason, as plain
// data. The network and its numbers are invented.
//
// The data is in network.go. This file only knows how to look something up.
package rulebook

import "time"

// networkTime is the clock on the network's wall: five hours behind UTC, in summer and
// in winter. The network counts its days with it.
var networkTime = time.FixedZone("network time", -5*60*60)

// A Rule is what the network says about one reason.
type Rule struct {
	Days            int      // for our answer, counted from the day after the case was opened
	SecondRoundDays int      // the same for a second round; 0 when there is none
	Evidence        []string // what the network wants to see
}

// An Edition is a complete list of the rules. It holds from one moment on, until the
// next edition begins. It doesn't say when it ends, so there can't be a gap between
// two editions, and they can't overlap.
type Edition struct {
	From  time.Time       // always the first moment of one of the network's days
	Rules map[string]Rule // for each reason
}

// Name returns the first day of the edition, such as 2027-04-01. A dispute keeps it, so
// that we can say later which rules it was opened under.
func (e Edition) Name() string { return e.From.In(networkTime).Format(time.DateOnly) }

// A Book has all editions, the oldest one first. Nothing is ever taken out of it.
type Book []Edition

// On returns the edition that held at this moment. It reports false for a moment before
// the first one.
func (b Book) On(at time.Time) (Edition, bool) {
	for i := len(b) - 1; i >= 0; i-- { // from the newest back
		if !at.Before(b[i].From) {
			return b[i], true
		}
	}
	return Edition{}, false
}

// Named finds an edition by its name.
func (b Book) Named(name string) (Edition, bool) {
	for _, e := range b {
		if e.Name() == name {
			return e, true
		}
	}
	return Edition{}, false
}

// Deadline returns the moment when the last of so many days is over. It counts the
// network's days, and the one in which opened lies isn't counted.
func Deadline(opened time.Time, days int) time.Time {
	year, month, day := opened.In(networkTime).Date()
	return startOfDay(year, month, day+days+1).UTC()
}

// startOfDay returns the first moment of one of the network's days. Date takes a 32nd
// of March, and makes it the 1st of April.
func startOfDay(year int, month time.Month, day int) time.Time {
	return time.Date(year, month, day, 0, 0, 0, 0, networkTime)
}
