package board

import "time"

const (
	// grace is how long two parts may disagree before we call a person. Their news
	// comes separately, and one is always first.
	grace = 10 * time.Minute
	// hurry is when we call a merchant who hasn't answered.
	hurry = 48 * time.Hour
)

const (
	callMerchant = "call the merchant"
	passItOn     = "the card network doesn't have the evidence"
	lookAtMoney  = "the dispute is over, and money is still held"
)

// needs says what a person has to do about a dispute, or nothing.
//
// The last two questions are the reason for this board: no part of Meridian can answer
// them alone.
func needs(r Row, now time.Time) string {
	switch r.Status {
	case "needs_evidence":
		// Only one part is asked here, so there's nothing to wait for.
		if r.DueAt.Sub(now) < hurry {
			return callMerchant
		}
	case "evidence_sent":
		if r.PassedOnRound < r.Round && now.Sub(r.StatusAt) > grace {
			return passItOn
		}
	default: // it's over, in whatever way
		if r.HeldCents != 0 && now.Sub(r.StatusAt) > grace {
			return lookAtMoney
		}
	}
	return ""
}
