package exam

import (
	"fmt"
	"time"
)

// A Dispute is one of the disputes as the database has it at the end.
type Dispute struct {
	ID, Merchant, Payment string
	Case                  string // the card network's number, or empty
	Cents                 int64
	Status                string // such as evidence_sent
	Round                 int    // 1 or 2
	Evidence              string // of the round that runs, or ran last
	FirstEvidence         string // of the first round, when there was a second one
	Version               int64
	DueAt                 time.Time
	ClosedAt              time.Time // the zero time while it's open
}

// A Breach is a promise that wasn't kept, and how we know.
type Breach struct{ Promise, What string }

func (b Breach) String() string { return b.Promise + ": " + b.What }

// breach makes one, in the way of fmt.Sprintf.
func breach(promise, format string, args ...any) Breach {
	return Breach{promise, fmt.Sprintf(format, args...)}
}

// The promises that we check. Every one of them was made in an earlier chapter.
const (
	KeepsWord  = "a yes stays a yes"
	NothingNew = "nothing is there that nobody asked for"
	Money      = "every cent has a reason"
	Letters    = "every merchant is told how it ended"
	Messages   = "every message arrives"
	Board      = "the board shows the truth"
	Deadlines  = "every deadline is acted on"
	Network    = "the card network has each piece of evidence once"
)
