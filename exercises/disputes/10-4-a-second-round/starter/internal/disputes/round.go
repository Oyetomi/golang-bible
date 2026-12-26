package disputes

import (
	"time"

	"meridian/internal/rulebook"
)

var (
	// ErrNotWon refuses a second round for a dispute that isn't won. Only a win can be
	// questioned again.
	ErrNotWon = &Error{Kind: KindRefused, Code: "not_won", Text: "only a dispute that was won can get a second round"}
	// ErrNoFurtherRound refuses a round that the network's rules don't have: a third
	// one, or a second one for a reason that has none.
	ErrNoFurtherRound = &Error{Kind: KindRefused, Code: "no_further_round", Text: "the card network's rules give this dispute no further round"}
	// ErrRoundOpened means that this very round is there already. Whoever asks for it has
	// what they want, so the service doesn't pass it on as a refusal.
	ErrRoundOpened = &Error{Kind: KindRefused, Code: "round_opened", Text: "this round was opened before"}
)

// A PastRound is what is left of a round that's over: until when the merchant could
// answer, what the answer was, and when the round ended.
type PastRound struct {
	EvidenceDueAt time.Time
	Evidence      string
	ClosedAt      time.Time
}

// Round returns the number of the round that runs, or that came last: 1 or 2.
func (d Dispute) Round() int {
	if d.secondAt.IsZero() {
		return 1
	}
	return 2
}

// SecondAt returns when the network opened the second round. It's zero without one.
func (d Dispute) SecondAt() time.Time { return d.secondAt }

// FirstRound returns the first round, once there's a second one.
func (d Dispute) FirstRound() (PastRound, bool) { return d.first, d.Round() == 2 }

// OpenSecondRound puts a won dispute back to where we wait for the merchant, because the
// cardholder's bank doesn't accept the outcome. opened is the network's moment. There is
// one second round at most. Early credits stay, and count in both rounds together.
//
// The days are those of the rules that the dispute was opened under, whatever the
// network says today. A refusal changes nothing.
func (d *Dispute) OpenSecondRound(opened, now time.Time) error {
	if opened.IsZero() {
		return invalid(FieldError{Field: "opened_at", Message: "is missing"})
	}
	opened = opened.UTC().Truncate(time.Second) // the network counts in seconds
	if d.status != Won {
		return ErrNotWon
	}
	// A draft from here on.
	edition, _ := rulebook.Network.On(opened)
	d.answerBy = rulebook.Deadline(opened, edition.Rules[d.reason].SecondRoundDays)
	d.secondAt, d.evidenceDueAt = opened, evidenceDue(opened, d.answerBy)
	d.evidence, d.closedAt = "", time.Time{}
	d.status = NeedsEvidence
	return nil
}
