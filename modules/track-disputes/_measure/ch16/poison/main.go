// Poison measures what one message that can never be handled does to 1,000 good
// ones that share a line with it, for several ways to deal with a failure.
//
// A message is published every 2 milliseconds, and each takes 1 millisecond of work,
// so the listener has time to spare. The bad one is the 101st.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"

	"meridian/internal/messaging"
	"meridian/internal/messaging/contracts"
	"meridian/measure/brokerd"
)

const (
	count = 1000
	bad   = 100
	every = 2 * time.Millisecond
	work  = time.Millisecond

	patience = 5 * time.Second // after the last message was sent
)

var (
	runs = flag.Int("runs", 5, "how often to measure each way")
	fail = flag.Duration("fail", 20*time.Millisecond, "how long the bad one takes to fail")

	ctx    = context.Background()
	opened = messaging.EventSubject(contracts.DisputeOpened{})
	errBug = errors.New("a bug that only this message hits")
	silent = slog.New(slog.NewTextHandler(io.Discard, nil))
)

// A run is one message after the other, and when each was sent and handled.
type run struct {
	mu    sync.Mutex
	sent  map[string]time.Time
	waits []time.Duration
	tries int
	all   chan struct{} // closed when every good one is handled
}

func (r *run) handle(id string) error {
	if id == fmt.Sprint("D-", bad) {
		time.Sleep(*fail)
		r.mu.Lock()
		defer r.mu.Unlock()
		r.tries++
		return errBug
	}
	time.Sleep(work)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.waits = append(r.waits, time.Since(r.sent[id]))
	if len(r.waits) == count {
		close(r.all)
	}
	return nil
}

// A way starts a listener that calls handle for each message.
type way struct {
	name   string
	poison bool
	listen func(url string, r *run) (stop func())
}

func main() {
	brokerd.Main()
	flag.Parse()
	ways := []way{
		{"no bad message", false, ours(func(err error) error { return err })},
		{"in hand, for ever", true, plain(true, nil)},
		{"back at once, for ever", true, plain(false, func(m jetstream.Msg) error { return m.Nak() })},
		{"back after 1 s, for ever", true, plain(false, func(m jetstream.Msg) error { return m.NakWithDelay(time.Second) })},
		{"ours, nobody marked it", true, ours(func(err error) error { return err })},
		{"ours, marked as permanent", true, ours(messaging.Permanent)},
	}
	fmt.Printf("%d good messages, one every %v, %v of work each; medians of %d runs\n\n", count, every, work, *runs)
	fmt.Printf("%-27s %-23s %-26s %-9s %s\n", "", "median wait of a good one", "slowest", "waiting", "tries of the bad one")
	for _, w := range ways {
		var medians, slowest, left, tries []float64
		for range *runs {
			waits, n := once(w)
			medians = append(medians, ms(waits[len(waits)/2]))
			slowest = append(slowest, ms(waits[len(waits)-1]))
			left, tries = append(left, float64(count-len(waits))), append(tries, float64(n))
		}
		fmt.Printf("%-27s %-25s %-26s %-9s %s\n", w.name, show(medians, "%.1f", " ms"), show(slowest, "%.0f", " ms"), show(left, "%.0f", ""), show(tries, "%.0f", ""))
	}
}

func ms(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }

func show(values []float64, format, unit string) string {
	slices.Sort(values)
	low, high := fmt.Sprintf(format, values[0]), fmt.Sprintf(format, values[len(values)-1])
	s := fmt.Sprintf(format, values[len(values)/2]) + unit
	if low != high {
		s += " (" + low + " to " + high + ")"
	}
	return s
}

func once(w way) ([]time.Duration, int) {
	dir, err := os.MkdirTemp(os.TempDir(), "ch16-")
	brokerd.Check(err)
	defer os.RemoveAll(dir)
	server := brokerd.Start(dir, "")
	defer server.Kill()
	b, err := messaging.Connect(ctx, server.URL, messaging.Options{Log: silent})
	brokerd.Check(err)
	defer b.Close()
	r := &run{sent: map[string]time.Time{}, all: make(chan struct{})}
	stop := w.listen(server.URL, r)
	tick := time.NewTicker(every)
	for n := range count + 1 {
		if n == bad && !w.poison {
			continue
		}
		id := fmt.Sprint("D-", n)
		m, err := messaging.NewEvent(ctx, contracts.DisputeOpened{DisputeID: id, MerchantID: "M-4"}, time.Now())
		brokerd.Check(err)
		<-tick.C
		r.mu.Lock()
		r.sent[id] = time.Now()
		r.mu.Unlock()
		brokerd.Check(b.Publish(ctx, m))
	}
	select {
	case <-r.all:
	case <-time.After(patience): // somebody will wait for ever
	}
	r.mu.Lock()
	waits, tries := slices.Clone(r.waits), r.tries
	r.mu.Unlock()
	stop()
	slices.Sort(waits)
	return waits, tries
}

// ours is the listener of this chapter: a Router on a Broker, as in production.
func ours(mark func(error) error) func(string, *run) func() {
	return func(url string, r *run) func() {
		b, err := messaging.Connect(ctx, url, messaging.Options{Log: silent})
		brokerd.Check(err)
		router := messaging.NewRouter(b, silent)
		router.Listen("notify", messaging.On(func(_ context.Context, e contracts.DisputeOpened) error {
			return mark(r.handle(e.DisputeID))
		}))
		brokerd.Check(router.Start(ctx))
		return func() { brokerd.Check(router.Stop(ctx)) }
	}
}

// plain is a listener without a Router. After a failure it either calls the handler
// again until it works, or gives the broker the answer that failed says.
func plain(inHand bool, failed func(jetstream.Msg) error) func(string, *run) func() {
	return func(url string, r *run) func() {
		nc, err := nats.Connect(url)
		brokerd.Check(err)
		js, err := jetstream.New(nc)
		brokerd.Check(err)
		c, err := js.CreateOrUpdateConsumer(ctx, "EVENTS", jetstream.ConsumerConfig{
			Durable: "notify", FilterSubject: opened, AckPolicy: jetstream.AckExplicitPolicy,
		})
		brokerd.Check(err)
		messages, err := c.Messages(jetstream.PullMaxMessages(10))
		brokerd.Check(err)
		stopping := make(chan struct{})
		var working sync.WaitGroup
		working.Go(func() {
			for {
				msg, err := messages.Next()
				if err != nil {
					return
				}
				var e contracts.DisputeOpened
				brokerd.Check(json.Unmarshal(msg.Data(), &e))
				err = r.handle(e.DisputeID)
				for inHand && err != nil {
					select {
					case <-stopping:
						return
					default:
						err = r.handle(e.DisputeID)
					}
				}
				if err != nil {
					brokerd.Check(failed(msg))
				} else {
					brokerd.Check(msg.Ack())
				}
			}
		})
		return func() { close(stopping); messages.Stop(); working.Wait(); nc.Close() }
	}
}
