// Order measures what happens to the order of events when several workers share them, and
// what it costs to keep it.
//
// All events lie in the stream before anybody listens, as after an outage. An event is
// late when one that came after it, about the same dispute, was finished before it.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"math/rand/v2"
	"os"
	"sync"
	"time"

	"meridian/internal/messaging"
	"meridian/measure/brokerd"
	"meridian/measure/load"
)

var (
	count = flag.Int("events", 20000, "how many events")
	runs  = flag.Int("runs", 5, "how often to measure each way")
	apart = flag.Int("apart", 100, "about so many events of others stand between two of one dispute")
	work  = flag.Duration("work", time.Millisecond, "the longest that one event takes; the shortest is nothing")

	ctx      = context.Background()
	dispute  = func(e load.Event) string { return e.Dispute }
	merchant = func(e load.Event) string { return e.Merchant }
)

// A way to share the work.
type way struct {
	name    string
	copies  int
	inOrder bool // then each copy has a worker for each of 8 partitions
}

var (
	one    = way{"1 worker", 1, false}
	shared = way{"8 workers share", 8, false}
	lines  = way{"8 partitions", 1, true}
)

func main() {
	brokerd.Main()
	flag.Parse()
	fmt.Printf("%d events, %d about each dispute; about %d others between two of the same dispute;\n", *count, load.Each, *apart)
	fmt.Printf("each takes 0 to %v; medians of %d runs, with the lowest and the highest\n", *work, *runs)

	usual := load.Mix(*count, *apart, false)
	broker, end := filled(usual, dispute)
	compare("nothing fails", nil, on(broker, one), on(broker, shared), on(broker, lines))
	fails := map[string]bool{}
	for i := 0; i < len(usual); i += 1000 {
		fails[id(usual[i])] = true
	}
	compare("1 event in 1,000 fails once and pauses for a second", fails, on(broker, one), on(broker, shared), on(broker, lines))
	end()

	hot := load.Mix(*count, *apart, true)
	broker, end = filled(hot, dispute)
	other, endOther := filled(hot, merchant)
	compare("one merchant has half of all disputes", nil, on(broker, shared),
		on(broker, way{"8 partitions by dispute", 1, true}), on(other, way{"8 partitions by merchant", 1, true}))
	end()
	endOther()
}

func filled(events []load.Event, about func(load.Event) string) (url string, end func()) {
	dir, err := os.MkdirTemp(os.TempDir(), "ch18-")
	brokerd.Check(err)
	b := brokerd.Start(dir, "")
	load.Publish(b.URL, events, about)
	return b.URL, func() { b.Kill(); os.RemoveAll(dir) }
}

// A candidate is a way to share the events that lie in one broker.
type candidate struct {
	way
	url                string
	late, wrong, speed []float64
}

func on(url string, w way) *candidate { return &candidate{way: w, url: url} }

// compare measures the candidates in turns, so that a busy minute hits all of them.
func compare(title string, fails map[string]bool, all ...*candidate) {
	for range *runs {
		for _, c := range all {
			late, wrong, took := run(c.url, c.way, fails)
			c.late, c.wrong, c.speed = append(c.late, float64(late)), append(c.wrong, float64(wrong)), append(c.speed, float64(*count)/took.Seconds())
		}
	}
	fmt.Printf("\n%s\n  %-26s %-22s %-28s %s\n", title, "", "late events", "disputes with a wrong end", "events a second")
	for _, c := range all {
		fmt.Printf("  %-26s %-22s %-28s %s\n", c.name, load.Show(c.late, "%.0f"), load.Show(c.wrong, "%.0f"), load.Show(c.speed, "%.0f"))
	}
}

var listeners int

func run(url string, w way, fails map[string]bool) (late, wrong int, took time.Duration) {
	listeners++
	name := fmt.Sprint("worklist-", listeners) // it starts at the beginning of the stream
	t := load.NewTally(*count)
	var failed sync.Map
	handle := func(_ context.Context, m messaging.Message) error {
		time.Sleep(rand.N(*work))
		if fails[m.ID] {
			if _, before := failed.LoadOrStore(m.ID, true); !before {
				return errors.New("the database is busy")
			}
		}
		t.Finished(load.Read(m))
		return nil
	}
	began := time.Now()
	for range w.copies {
		b := load.Connect(url)
		defer b.Close()
		if w.inOrder {
			brokerd.Check(b.SubscribeInOrder(ctx, name, []string{load.Subject}, handle))
		} else {
			brokerd.Check(b.Subscribe(ctx, name, []string{load.Subject}, handle))
		}
	}
	<-t.Done
	took = time.Since(began)
	late, wrong = t.Late()
	return late, wrong, took
}

func id(e load.Event) string { return fmt.Sprint(e.Dispute, "/", e.N) }
