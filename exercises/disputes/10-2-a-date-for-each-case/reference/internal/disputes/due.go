package disputes

import "time"

// Both are Meridian's own, and Ana decides about them. What the card network
// prescribes is in package rulebook.
const (
	// EvidenceWindow is how long a merchant has to send evidence.
	EvidenceWindow = 7 * 24 * time.Hour
	// HandOver is how long we need to read the evidence and pass it on. A letter from
	// Friday evening still gets there when nobody reads it before Monday.
	HandOver = 3 * 24 * time.Hour
)

// evidenceDue is Meridian's rule for the merchant's time. It's 7 days from the moment
// when the network opened the round, and never later than we can still pass it on.
func evidenceDue(opened, answerBy time.Time) time.Time {
	due, latest := opened.Add(EvidenceWindow), answerBy.Add(-HandOver)
	if latest.Before(due) {
		return latest
	}
	return due
}
