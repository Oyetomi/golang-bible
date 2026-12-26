// Package load makes the events that chapter 18 measures with, and looks at the order
// in which they were finished.
package load

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"meridian/internal/messaging"
	"meridian/measure/brokerd"
)

// Each dispute has so many events.
const Each = 5

// An Event is number N about its dispute, from 1 to Each.
type Event struct {
	Dispute  string `json:"dispute_id"`
	Merchant string `json:"merchant_id"`
	N        int64  `json:"dispute_version"`

	about string
}

// EventName and About implement messaging.Event.
func (Event) EventName() string { return "disputes.something_happened" }
func (e Event) About() string   { return e.about }

// Subject is what a listener asks for.
var Subject = messaging.EventSubject(Event{})

// Mix returns the events of count/Each disputes. Those of one dispute are in order, and
// between two of them stand about apart events of others. With hot, every second
// dispute belongs to one merchant, M-4, and the others to a thousand.
func Mix(count, apart int, hot bool) []Event {
	r := rand.New(rand.NewPCG(18, 18)) // the same events for everybody
	var all, now []Event
	for next := 1; len(all) < count; {
		for ; len(now) < apart+1 && next <= count/Each; next++ {
			e := Event{Dispute: fmt.Sprint("D-", next), Merchant: fmt.Sprint("M-", 100+r.IntN(1000))}
			if hot && next%2 == 0 {
				e.Merchant = "M-4"
			}
			now = append(now, e)
		}
		i := r.IntN(len(now))
		now[i].N++
		all = append(all, now[i])
		if now[i].N == Each {
			now = slices.Delete(now, i, i+1)
		}
	}
	return all
}

// Publish puts events into the stream, one after the other. About says what each is
// about, and with that its partition.
func Publish(url string, events []Event, about func(Event) string) {
	b := Connect(url)
	defer b.Close()
	for _, e := range events {
		e.about = about(e)
		m, err := messaging.NewEvent(context.Background(), e, time.Now())
		brokerd.Check(err)
		m.ID = fmt.Sprint(e.Dispute, "/", e.N) // so that a listener needn't read the JSON
		brokerd.Check(b.Publish(context.Background(), m))
	}
}

// Read returns the dispute and the number of an event from its message.
func Read(m messaging.Message) (dispute string, n int64) {
	dispute, number, _ := strings.Cut(m.ID, "/")
	n, err := strconv.ParseInt(number, 10, 64)
	brokerd.Check(err)
	return dispute, n
}

// Connect is one copy of a program. Its log is silent.
func Connect(url string) *messaging.Broker {
	b, err := messaging.Connect(context.Background(), url, messaging.Options{Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	brokerd.Check(err)
	return b
}

// A Tally sees in which order events were finished.
type Tally struct {
	Done chan struct{} // closed when all are finished

	mu     sync.Mutex
	left   int
	late   int
	newest map[string]int64
	last   map[string]int64
}

// NewTally returns a tally for count events.
func NewTally(count int) *Tally {
	return &Tally{Done: make(chan struct{}), left: count, newest: map[string]int64{}, last: map[string]int64{}}
}

// Finished notes that an event was finished just now.
func (t *Tally) Finished(dispute string, n int64) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if n < t.newest[dispute] {
		t.late++
	}
	t.last[dispute], t.newest[dispute] = n, max(n, t.newest[dispute])
	if t.left--; t.left == 0 {
		close(t.Done)
	}
}

// Late is how many events were finished after a later one about the same dispute.
// Wrong is how many disputes ended with another event than their last one.
func (t *Tally) Late() (late, wrong int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, n := range t.last {
		if n != Each {
			wrong++
		}
	}
	return t.late, wrong
}

// Show prints the median of some runs, and the range when they differ.
func Show(values []float64, format string) string {
	slices.Sort(values)
	middle, low, high := fmt.Sprintf(format, values[len(values)/2]), fmt.Sprintf(format, values[0]), fmt.Sprintf(format, values[len(values)-1])
	if low == high {
		return middle
	}
	return fmt.Sprintf("%s (%s to %s)", middle, low, high)
}
