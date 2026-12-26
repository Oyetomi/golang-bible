// Outage counts how often a mail server that is down gets called, for several ways to
// try again, and how long the mails need once it's back.
//
// The server is down for 30 seconds. In that time 300 disputes are opened, ten each
// second. Every way has five listeners, each with a mail server of its own, and all
// of them hear the same news from one broker.
package main

import (
	"context"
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
	disputes = 300
	every    = 100 * time.Millisecond
	outage   = disputes * every
)

var (
	ctx     = context.Background()
	opened  = messaging.EventSubject(contracts.DisputeOpened{})
	errDown = errors.New("the mail server is down")
	silent  = slog.New(slog.NewTextHandler(io.Discard, nil))
)

// A server takes a millisecond for each call, and answers only when it's up.
type server struct {
	mu     sync.Mutex
	begin  time.Time
	calls  int   // while it was down
	second []int // the same, for each second
	mails  int
	last   time.Duration // from the end of the outage to the last mail
	done   chan struct{}
}

func (s *server) mail(_ context.Context, _ messaging.Message) error {
	time.Sleep(time.Millisecond)
	s.mu.Lock()
	defer s.mu.Unlock()
	if t := time.Since(s.begin); t < outage {
		s.calls++
		s.second[int(t/time.Second)]++
		return errDown
	} else {
		s.last = t - outage
	}
	if s.mails++; s.mails == disputes {
		close(s.done)
	}
	return nil
}

func main() {
	brokerd.Main()
	runs := flag.Int("runs", 5, "how many listeners each way has")
	flag.Parse()
	dir, err := os.MkdirTemp(os.TempDir(), "ch16-")
	brokerd.Check(err)
	defer os.RemoveAll(dir)
	url := brokerd.Start(dir, "").URL
	b, err := messaging.Connect(ctx, url, messaging.Options{Log: silent})
	brokerd.Check(err)

	retry := messaging.Retry(3, 50*time.Millisecond)
	grow := func(tries int) time.Duration { return messaging.Pause(time.Second, 10*time.Minute, tries) }
	ways := []struct {
		name  string
		layer messaging.Middleware
		pause func(tries int) time.Duration
	}{
		{"at once", messaging.Recovery, func(int) time.Duration { return 0 }},
		{"after 1 s", messaging.Recovery, func(int) time.Duration { return time.Second }},
		{"growing pause", messaging.Recovery, grow},
		{"3 in hand, then growing", retry, grow},
	}
	servers := map[string][]*server{}
	begin := time.Now().Add(time.Second)
	for w, way := range ways {
		for run := range *runs {
			s := &server{begin: begin, second: make([]int, outage/time.Second), done: make(chan struct{})}
			servers[way.name] = append(servers[way.name], s)
			listen(url, fmt.Sprintf("notify-%d-%d", w, run), way.layer(s.mail), way.pause)
		}
	}
	time.Sleep(time.Until(begin))
	tick := time.NewTicker(every)
	for n := range disputes {
		m, err := messaging.NewEvent(ctx, contracts.DisputeOpened{DisputeID: fmt.Sprint("D-", n), MerchantID: "M-4"}, time.Now())
		brokerd.Check(err)
		brokerd.Check(b.Publish(ctx, m))
		<-tick.C
	}
	fmt.Printf("a mail server is down for %v, and %d disputes are opened in that time; %d listeners for each way\n\n", outage, disputes, *runs)
	fmt.Printf("%-25s %-27s %-24s %s\n", "", "calls while it was down", "in the last second", "back again: the last mail left after")
	for _, way := range ways {
		var calls, end, last []float64
		for _, s := range servers[way.name] {
			<-s.done
			calls = append(calls, float64(s.calls))
			end = append(end, float64(s.second[len(s.second)-1]))
			last = append(last, s.last.Seconds())
		}
		fmt.Printf("%-25s %-27s %-24s %s\n", way.name, show(calls, "%.0f", ""), show(end, "%.0f", ""), show(last, "%.1f", " s"))
	}
}

func show(values []float64, format, unit string) string {
	slices.Sort(values)
	low, high := fmt.Sprintf(format, values[0]), fmt.Sprintf(format, values[len(values)-1])
	s := fmt.Sprintf(format, values[len(values)/2]) + unit
	if low != high {
		s += " (" + low + " to " + high + ")"
	}
	return s
}

func listen(url, name string, handle messaging.Handler, pause func(tries int) time.Duration) {
	nc, err := nats.Connect(url)
	brokerd.Check(err)
	js, err := jetstream.New(nc)
	brokerd.Check(err)
	c, err := js.CreateOrUpdateConsumer(ctx, "EVENTS", jetstream.ConsumerConfig{
		Durable: name, FilterSubject: opened, AckPolicy: jetstream.AckExplicitPolicy,
	})
	brokerd.Check(err)
	messages, err := c.Messages(jetstream.PullMaxMessages(10))
	brokerd.Check(err)
	go func() {
		for {
			msg, err := messages.Next()
			brokerd.Check(err)
			md, err := msg.Metadata()
			brokerd.Check(err)
			if handle(ctx, messaging.Message{}) == nil {
				brokerd.Check(msg.Ack())
			} else {
				brokerd.Check(msg.NakWithDelay(pause(int(md.NumDelivered))))
			}
		}
	}()
}
