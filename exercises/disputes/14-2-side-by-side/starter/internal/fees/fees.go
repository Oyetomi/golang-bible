// Package fees works out what merchants pay for their disputes, and writes the
// file that billing books every night.
package fees

import "time"

// A Dispute has the facts that a fee depends on, and nothing else.
type Dispute struct {
	ID          string
	MerchantID  string
	AmountCents int64
	Reason      string
	OpenedAt    time.Time
	Round       int // 1, or 2 when the issuer didn't accept the evidence
}

// A Night is the work of one nightly run.
type Night struct {
	Run      time.Time // when the job starts: 00:30, for the day before
	Disputes []Dispute // in the order in which they were opened
}

// Nth says which dispute of its merchant's night the one at index i is. The
// first is 1.
func (n Night) Nth(i int) int {
	nth := 0
	for _, d := range n.Disputes[:i+1] {
		if d.MerchantID == n.Disputes[i].MerchantID {
			nth++
		}
	}
	return nth
}

// A Calculator works out fees. It charges nobody.
type Calculator interface {
	// Fees returns the fee in whole cents for each dispute, in the same order.
	Fees(Night) ([]int64, error)
}
