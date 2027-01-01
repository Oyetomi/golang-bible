package chase

import "time"

// Start begins to follow a round. When it opens so late that the reminder would come
// together with the first letter, there is no reminder.
func Start(r Round, merchant string, due, answerBy, now time.Time) Chase {
	c := Chase{Round: r, Merchant: merchant, DueAt: due, AnswerBy: answerBy, State: Waiting, Since: now}
	if !now.Before(c.WakeAt()) {
		c.State = Reminded
	}
	return c
}

// WakeAt returns when Wake has something to do. The zero time means never: then only
// news can change something.
func (c Chase) WakeAt() time.Time {
	switch c.State {
	case Waiting:
		return c.DueAt.Add(-RemindBefore)
	case Reminded:
		return c.DueAt
	case Closing:
		return c.Since.Add(Patience)
	case Passing:
		alarm, soonest := c.AnswerBy.Add(-AlarmBefore), c.Since.Add(Patience)
		if alarm.Before(soonest) {
			return soonest
		}
		return alarm
	}
	return time.Time{}
}

// enter returns the chase in another state, which begins now.
func (c Chase) enter(s State, now time.Time) Chase {
	c.State, c.Since = s, now
	return c
}

// Wake says what the clock changes. It can be called late, when the program has been
// down. So it looks at the time as it is now, and not at what it was called for.
func (c Chase) Wake(now time.Time) (Chase, Order) {
	at := c.WakeAt()
	if at.IsZero() || now.Before(at) {
		return c, Nothing
	}
	switch c.State {
	case Waiting, Reminded:
		if now.Before(c.DueAt) {
			return c.enter(Reminded, now), Remind
		}
		return c.enter(Closing, now), Expire
	case Closing, Passing:
		return c.enter(Stuck, now), Alarm
	}
	return c, Nothing
}

// Hear says what a piece of news changes. The same news can come twice, and any news can
// come late.
func (c Chase) Hear(n News, now time.Time) (Chase, Order) {
	switch {
	case c.State == Done:
		// It's over, and nothing that comes now changes that.
	case n == PassedOn || n == Ended:
		return c.enter(Done, now), Nothing
	case n == Answered && c.State != Passing:
		// Also when we've asked to close the round, or called for a person. The disputes
		// took the evidence, so it was there in time. Only the news took long.
		return c.enter(Passing, now), PassOn
	}
	return c, Nothing
}
