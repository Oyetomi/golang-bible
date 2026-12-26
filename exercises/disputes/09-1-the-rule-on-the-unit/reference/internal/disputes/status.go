package disputes

import (
	"fmt"
	"slices"
)

// Status says where a dispute stands. Outside this package there are only the five
// below, and the empty one that the empty Dispute has. Its field has a small letter,
// so nobody else can make a sixth.
type Status struct{ name string }

var (
	NeedsEvidence = Status{"needs_evidence"} // we wait for the merchant
	EvidenceSent  = Status{"evidence_sent"}  // the merchant has answered
	Accepted      = Status{"accepted"}       // the merchant gave up; this is an end
	Won           = Status{"won"}            // the merchant keeps the money
	Lost          = Status{"lost"}           // the cardholder keeps it
)

// String returns the word that the contract and the table use.
func (s Status) String() string { return s.name }

// statusNamed finds a status by that word. It reports false for a word that this
// program doesn't know.
func statusNamed(name string) (Status, bool) {
	for _, s := range []Status{NeedsEvidence, EvidenceSent, Accepted, Won, Lost} {
		if s.name == name {
			return s, true
		}
	}
	return Status{}, false
}

// mustBe guards every change. It returns nil when d has a status that the change
// starts from. Otherwise it says why this change is too late, or too early.
func (d Dispute) mustBe(from ...Status) error {
	if slices.Contains(from, d.status) {
		return nil
	}
	switch d.status {
	case NeedsEvidence:
		return ErrNoEvidence
	case EvidenceSent:
		return ErrAlreadySent
	case Accepted:
		return ErrAlreadyAccepted
	case Won, Lost:
		return ErrAlreadyDecided
	}
	// The empty dispute ends up here, and so would a sixth status that somebody
	// forgot above. That's our mistake and not a caller's, so it isn't an *Error.
	return fmt.Errorf("nothing can happen to a dispute with the status %q", d.status)
}
