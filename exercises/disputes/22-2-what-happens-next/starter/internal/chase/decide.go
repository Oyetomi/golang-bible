package chase

import "time"

// Start begins to follow a round. When it opens so late that the reminder would come
// together with the first letter, there is no reminder.
func Start(r Round, merchant string, due, answerBy, now time.Time) Chase {
	return Chase{Round: r, Merchant: merchant, DueAt: due, AnswerBy: answerBy, State: Waiting, Since: now}
}

// WakeAt returns when Wake has something to do. The zero time means never: then only
// news can change something.
func (c Chase) WakeAt() time.Time {
	switch c.State {
	case Waiting:
		return c.DueAt.Add(-RemindBefore)
	case Reminded:
		return c.DueAt
	}
	return time.Time{}
}

// enter returns the chase in another state, which begins now.
func (c Chase) enter(s State, now time.Time) Chase {
	c.State, c.Since = s, now
	return c
}

// Wake says what the clock changes.
//
// This is a draft: it does what the clock was set for. It doesn't ask how late it is,
// and nobody notices when an order isn't carried out.
func (c Chase) Wake(now time.Time) (Chase, Order) {
	switch c.State {
	case Waiting:
		return c.enter(Reminded, now), Remind
	case Reminded:
		return c.enter(Closing, now), Expire
	}
	return c, Nothing
}

// Hear says what a piece of news changes. The same news can come twice, and any news can
// come late.
//
// This is a draft, too: it expects every piece of news once, and at the right time.
func (c Chase) Hear(n News, now time.Time) (Chase, Order) {
	switch n {
	case Answered:
		return c.enter(Passing, now), PassOn
	case PassedOn, Ended:
		return c.enter(Done, now), Nothing
	}
	return c, Nothing
}
