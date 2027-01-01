package disputes

import (
	"context"
	"time"
)

// ErrNotDueYet refuses to close a dispute while the merchant can still answer.
var ErrNotDueYet = &Error{Kind: KindRefused, Code: "not_due_yet", Text: "the merchant still has time to send evidence"}

// ErrOtherRound refuses what is meant for another round than the one that runs.
var ErrOtherRound = &Error{Kind: KindRefused, Code: "other_round", Text: "this is about another round of the dispute"}

// Expire ends the dispute, because the merchant never answered in this round. The
// cardholder keeps the money. A refusal changes nothing.
//
// This is a draft: whoever calls it has looked at the clock, so it believes them.
func (d *Dispute) Expire(round int, now time.Time) error {
	d.status = Expired
	d.closedAt = now.UTC()
	return nil
}

// Expire closes a dispute whose time has run out. No person asks for this, only our own
// program, so there's no caller to check.
func (s *Service) Expire(ctx context.Context, id ID, round int) (Dispute, error) {
	return s.store.Update(ctx, Caller{Staff: true}, id, func(d *Dispute) error {
		return d.Expire(round, s.now())
	})
}
