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
// TODO: the draft calls somebody as soon as two parts don't say the same.
func needs(r Row, now time.Time) string {
	switch {
	case r.Status == "needs_evidence":
		return callMerchant
	case r.Status == "evidence_sent" && r.PassedOnRound == 0:
		return passItOn
	case r.Status == "lost" && r.HeldCents != 0:
		return lookAtMoney
	}
	return ""
}
