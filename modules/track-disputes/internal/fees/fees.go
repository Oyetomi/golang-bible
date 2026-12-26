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
