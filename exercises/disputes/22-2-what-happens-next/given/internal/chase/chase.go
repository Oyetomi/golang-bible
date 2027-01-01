// Package chase follows one round of a dispute, from the day it opens until the card
// network has the merchant's evidence, or nobody waits for it any more. It decides what
// has to happen next, and when.
//
// It does nothing itself. It says what should be done, and others do it.
package chase

import "time"

const (
	// RemindBefore is how long before the end a silent merchant hears from us again.
	RemindBefore = 48 * time.Hour
	// AlarmBefore is how long before the network's date a person hears that it still
	// has no evidence from us.
	AlarmBefore = 24 * time.Hour
	// Patience is how long others may take to do what we asked for.
	Patience = time.Hour
)

// A State says what we're waiting for.
type State string

const (
	Waiting  State = "waiting"  // for the merchant
	Reminded State = "reminded" // still for the merchant, who has heard from us twice
	Closing  State = "closing"  // for the disputes, which should close the round
	Passing  State = "passing"  // for the card network, which should get the evidence
	Stuck    State = "stuck"    // for a person
	Done     State = "done"     // for nothing any more
)

// News is what others tell us.
type News string

const (
	Answered News = "answered"  // the merchant has sent evidence
	PassedOn News = "passed on" // the card network has it
	Ended    News = "ended"     // the round is over, however it ended
)

// An Order is what we ask others to do.
type Order string

const (
	Nothing Order = ""
	Remind  Order = "remind"  // write to the merchant once more
	Expire  Order = "expire"  // close the round, if nobody has answered
	PassOn  Order = "pass on" // give the evidence to the card network
	Alarm   Order = "alarm"   // tell a person that something is stuck
)

// A Round is one round of one dispute, such as D-17 and 1.
type Round struct {
	Dispute string
	Number  int
}

// A Chase is what we know about one round.
type Chase struct {
	Round
	Merchant string
	DueAt    time.Time // evidence counts before this moment
	AnswerBy time.Time // when the card network wants it
	State    State
	Since    time.Time // when this state began
}
