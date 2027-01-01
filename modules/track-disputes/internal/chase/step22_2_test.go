package chase

import (
	"testing"
	"time"
)

// D-17 opened on Monday, 1 March 2027 at 9:00. Acme can answer for a week, and the card
// network waits three days longer.
var (
	opened   = time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC)
	due      = opened.AddDate(0, 0, 7)
	answerBy = opened.AddDate(0, 0, 10)
)

func d17() Chase { return Start(Round{"D-17", 1}, "M-4", due, answerBy, opened) }

func TestChase(t *testing.T) {
	t.Run("a merchant who says nothing hears from us two days before the end, and at the end the round is closed", func(t *testing.T) {
		c := d17()
		c = wake(t, c, due.Add(-49*time.Hour), Nothing, "49 hours before the end")
		c = wake(t, c, due.Add(-48*time.Hour), Remind, "48 hours before the end")
		c = wake(t, c, due.Add(-time.Minute), Nothing, "one minute before the end, and Acme can still answer")
		c = wake(t, c, due, Expire, "at the end")
		_, o := c.Hear(Ended, due.Add(time.Second))
		wantOrder(t, "the disputes say that the round is over", o, Nothing)
	})
	t.Run("a round that opens 30 hours before its end gets no reminder, because the first letter has only just left", func(t *testing.T) {
		now := due.Add(-30 * time.Hour)
		c := Start(Round{"D-17", 2}, "M-4", due, answerBy, now)
		c = wake(t, c, now, Nothing, "in the moment when the round opens, 30 hours before its end")
		wake(t, c, due, Expire, "at the end")
	})
	t.Run("a merchant who answers isn't reminded, and nobody closes the round", func(t *testing.T) {
		c := hear(t, d17(), Answered, opened.Add(time.Hour), PassOn, "Acme answers after an hour")
		c = wake(t, c, due.Add(-48*time.Hour), Nothing, "48 hours before the end, and the evidence has been here for days")
		wake(t, c, due, Nothing, "at the end, and the evidence has been here for a week")
	})
	t.Run("the clock was faster than the news: the evidence is passed on all the same", func(t *testing.T) {
		c := wake(t, d17(), due, Expire, "at the end, and we've heard of no evidence")
		hear(t, c, Answered, due.Add(time.Second), PassOn, "one second later we hear that Acme had answered in time")
	})
	t.Run("news that took so long that a person was called still counts", func(t *testing.T) {
		c := wake(t, d17(), due, Expire, "at the end")
		c = wake(t, c, due.Add(time.Hour), Alarm, "an hour later, and nobody has closed the round")
		hear(t, c, Answered, due.Add(2*time.Hour), PassOn, "after two hours we hear that Acme had answered in time")
	})
	t.Run("we were down for three days: the round is closed, and nobody reads that there are two days left", func(t *testing.T) {
		c := wake(t, d17(), due.Add(24*time.Hour), Expire, "a day after the end, with the reminder still to do")
		wake(t, c, due.Add(24*time.Hour), Nothing, "in the same second, when nobody had time to close the round")
		wake(t, c, due.Add(25*time.Hour), Alarm, "an hour after we asked to close it, and nothing has happened")
	})
	t.Run("when nobody does what we asked for, a person hears of it, once", func(t *testing.T) {
		c := wake(t, d17(), due, Expire, "at the end")
		c = wake(t, c, due.Add(59*time.Minute), Nothing, "59 minutes after we asked to close the round")
		c = wake(t, c, due.Add(time.Hour), Alarm, "an hour after we asked to close it")
		wake(t, c, due.Add(300*time.Hour), Nothing, "days later, and Ben knows about it already")
	})
	t.Run("evidence that isn't with the network a day before its date is a case for a person", func(t *testing.T) {
		c := hear(t, d17(), Answered, opened.Add(time.Hour), PassOn, "Acme answers")
		c = wake(t, c, answerBy.Add(-25*time.Hour), Nothing, "25 hours before the network's date")
		c = wake(t, c, answerBy.Add(-24*time.Hour), Alarm, "24 hours before the network's date")
		hear(t, c, PassedOn, answerBy.Add(-20*time.Hour), Nothing, "Ben has seen to it, and the network has the evidence")
	})
	t.Run("evidence that we hear of on the last day gets an hour before a person is called", func(t *testing.T) {
		late := answerBy.Add(-2 * time.Hour)
		c := hear(t, d17(), Answered, late, PassOn, "two hours before the network's date we hear of the evidence")
		c = wake(t, c, late, Nothing, "in the same second")
		wake(t, c, late.Add(time.Hour), Alarm, "an hour later, and the network still has nothing")
	})
	t.Run("the same news again gives no second order", func(t *testing.T) {
		c := hear(t, d17(), Answered, opened.Add(time.Hour), PassOn, "Acme answers")
		hear(t, c, Answered, opened.Add(2*time.Hour), Nothing, "we hear it a second time")
	})
	t.Run("when it's over, it's over", func(t *testing.T) {
		for _, end := range []News{Ended, PassedOn} {
			c := hear(t, d17(), end, opened.Add(time.Hour), Nothing, "we hear \""+string(end)+"\"")
			c = hear(t, c, Answered, opened.Add(2*time.Hour), Nothing, "after \""+string(end)+"\" we hear of evidence")
			if at := c.WakeAt(); !at.IsZero() {
				t.Errorf("after %q, WakeAt returned %v; want the zero time, because nobody waits for anything", end, at)
			}
			wake(t, c, due, Nothing, "at the end of a round that was over long before")
		}
	})
}

// wake lets the clock ring, and compares what the chase asks for.
func wake(t *testing.T, c Chase, now time.Time, want Order, when string) Chase {
	t.Helper()
	next, got := c.Wake(now)
	wantOrder(t, when, got, want)
	return next
}

// hear tells the chase something, and compares what it asks for.
func hear(t *testing.T, c Chase, n News, now time.Time, want Order, when string) Chase {
	t.Helper()
	next, got := c.Hear(n, now)
	wantOrder(t, when, got, want)
	return next
}

func wantOrder(t *testing.T, when string, got, want Order) {
	t.Helper()
	name := func(o Order) string {
		if o == Nothing {
			return "nothing"
		}
		return "\"" + string(o) + "\""
	}
	if got != want {
		t.Errorf("%s: the chase asks for %s; want %s", when, name(got), name(want))
	}
}
