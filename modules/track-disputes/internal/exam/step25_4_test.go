package exam

import "testing"

func TestQuiet(t *testing.T) {
	rest := Look{Written: 300, Stored: 341}
	for _, c := range []struct {
		name        string
		before, now Look
		want        bool
	}{
		{"nothing moves, and nothing has happened since the look before", rest, rest, true},
		{"a message is still in the outbox", rest, Look{Waiting: 1, Written: 300, Stored: 341}, false},
		{"a listener still has a message in hand", rest, Look{InHand: 1, Written: 300, Stored: 341}, false},
		{"a notice of the card network waits for us", rest, Look{Notices: 1, Written: 300, Stored: 341}, false},
		{"the chase will look at a round again tomorrow", rest, Look{Following: 1, Written: 300, Stored: 341}, false},
		{"all is empty, and a message was written since the look before", rest, Look{Written: 301, Stored: 341}, false},
		{"all is empty, and the broker has stored a message since the look before", rest, Look{Written: 300, Stored: 342}, false},
		{"the last message was handled since the look before, and nothing came of it", Look{InHand: 1, Written: 300, Stored: 341}, rest, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := Quiet(c.before, c.now); got != c.want {
				t.Errorf("Quiet(%+v, %+v) = %t; want %t", c.before, c.now, got, c.want)
			}
		})
	}
	t.Run("a message that always moves behind our back is noticed", func(t *testing.T) {
		written, stored, hops := int64(1), uint64(0), 5 // it's in the outbox now
		look := func() (l Look) {
			l.InHand = 0 // we ask the broker: the message is in the outbox
			if hops > 0 {
				stored++ // now it leaves
			}
			l.Waiting = 0 // we ask the outbox: the message is at the broker
			if hops > 0 {
				hops--
			}
			if hops > 0 {
				written++ // now a listener handles it, and writes the next one
			}
			l.Written, l.Stored = written, stored
			return l
		}
		before := look()
		for n := 2; ; n++ {
			moving := hops > 0
			now := look()
			quiet := Quiet(before, now)
			if quiet && moving {
				t.Fatalf("look %d said that all is quiet, and the message was on its way: before %+v, now %+v", n, before, now)
			}
			if quiet {
				return
			}
			if n == 10 {
				t.Fatalf("the message arrived long ago, and look %d still isn't quiet: before %+v, now %+v", n, before, now)
			}
			before = now
		}
	})
}
