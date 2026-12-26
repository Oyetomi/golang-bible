package messaging_test

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"meridian/internal/messaging"
	"meridian/internal/messaging/natstest"
)

// travelsOn returns the subject of the newest message in the stream EVENTS.
func travelsOn(t *testing.T, url string) string {
	t.Helper()
	s, err := ask(t, url).Stream(t.Context(), "EVENTS")
	if err != nil {
		t.Fatal(err)
	}
	last, err := s.GetMsg(t.Context(), s.CachedInfo().State.LastSeq)
	if err != nil {
		t.Fatal(err)
	}
	return last.Subject
}

// A note has no dispute behind it, so it's about nothing in particular.
type note struct{ Text string }

func (note) EventName() string { return "office.note_written" }
func (note) About() string     { return "" }

func TestPartitions(t *testing.T) {
	t.Run("every dispute has its line, and it's the one that the broker's own function gives", func(t *testing.T) {
		// These numbers come from partition(8, 1) of a NATS server.
		for id, want := range map[string]int{"D-17": 2, "D-18": 3, "D-22": 6, "D-31": 6, "D-9": 1, "D-5": 5} {
			if got := messaging.PartitionOf(id); got != want {
				t.Errorf("PartitionOf(%q) = %d, want %d", id, got, want)
			}
		}
	})

	t.Run("the disputes are spread over all lines", func(t *testing.T) {
		waiting := map[int]int{}
		for i := range 8000 {
			waiting[messaging.PartitionOf(fmt.Sprint("D-", i+1))]++
		}
		for number, n := range waiting {
			if number < 0 || number >= messaging.Partitions {
				t.Fatalf("there's a dispute in line %d; the lines are 0 to %d", number, messaging.Partitions-1)
			}
			if n > 1500 {
				t.Errorf("of 8,000 disputes, %d are in line %d; want about 1,000 in each", n, number)
			}
		}
	})

	t.Run("a message travels in the line of its dispute, and its handler doesn't notice", func(t *testing.T) {
		srv := natstest.Start(t)
		b := connect(t, srv.URL, quick)
		defer b.Close()
		var got pile[messaging.Message]
		listen(t, b, "notify", opened, got.add)
		publish(t, b, news(t, "D-17"))
		if got, want := travelsOn(t, srv.URL), opened+".p2"; got != want {
			t.Errorf("the message about D-17 is in the stream with the subject\n     %q\nwant %q", got, want)
		}
		eventually(t, "notify has the message", func() bool { return len(got.got()) > 0 })
		if m := got.got()[0]; m.Subject != opened || m.About != "D-17" {
			t.Errorf("notify was given a message on %q about %q, want %q about %q", m.Subject, m.About, opened, "D-17")
		}
	})

	t.Run("a message about nothing in particular keeps its subject", func(t *testing.T) {
		srv := natstest.Start(t)
		b := connect(t, srv.URL, quick)
		defer b.Close()
		m, err := messaging.NewEvent(t.Context(), note{"the coffee machine works again"}, time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC))
		if err != nil {
			t.Fatal(err)
		}
		publish(t, b, m)
		if got, want := travelsOn(t, srv.URL), messaging.EventSubject(note{}); got != want {
			t.Errorf("the message is about nothing in particular, and travels on %q, want %q", got, want)
		}
	})

	t.Run("a letter that is sent back stands in the line of its dispute again", func(t *testing.T) {
		srv := natstest.Start(t)
		b := connect(t, srv.URL, patient(15))
		defer b.Close()
		var got pile[messaging.Message]
		fixed := make(chan struct{})
		listen(t, b, "notify", opened, func(ctx context.Context, m messaging.Message) error {
			select {
			case <-fixed:
				return got.add(ctx, m)
			default:
				return messaging.Permanent(errNobody)
			}
		})
		publish(t, b, news(t, "D-17"))
		eventually(t, "D-17 is put aside", func() bool { return len(letters(t, b)) == 1 })
		close(fixed)
		if err := b.SendBack(t.Context(), letters(t, b)[0].Number); err != nil {
			t.Fatal(err)
		}
		if got, want := travelsOn(t, srv.URL), "again.notify."+opened+".p2"; got != want {
			t.Errorf("the letter about D-17 went back on %q, want %q", got, want)
		}
		eventually(t, "notify has the message", func() bool { return len(got.got()) > 0 })
		if m := got.got()[0]; m.Subject != opened || !json.Valid(m.Data) {
			t.Errorf("notify was given %s with the content %q, want %s and the content that it had before", cmp.Or(m.Subject, "no subject"), m.Data, opened)
		}
	})
}
