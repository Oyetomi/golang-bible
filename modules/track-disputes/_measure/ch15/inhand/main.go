// Inhand counts how often a handler does the same work twice, only because its
// messages waited too long inside our own program. The client library takes up to
// 500 messages in advance, and the time to answer runs for all of them.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"slices"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"

	"meridian/measure/brokerd"
)

const (
	waiting = 200                   // messages at the start
	work    = 10 * time.Millisecond // for each
	ackWait = time.Second
)

func main() {
	brokerd.Main()
	runs := flag.Int("runs", 5, "how often to measure each one")
	flag.Parse()
	dir, err := os.MkdirTemp(os.TempDir(), "ch15-")
	brokerd.Check(err)
	nc, err := nats.Connect(brokerd.Start(dir, "").URL)
	brokerd.Check(err)
	js, err := jetstream.New(nc)
	brokerd.Check(err)
	fmt.Printf("%d messages, %v of work for each, %v to answer\n", waiting, work, ackWait)
	for _, inHand := range []int{jetstream.DefaultMaxMessages, 10} {
		var handled []int
		for run := range *runs {
			handled = append(handled, once(js, fmt.Sprintf("S-%d-%d", inHand, run), inHand))
		}
		slices.Sort(handled)
		fmt.Printf("  at most %3d in hand: the work was done %d times (%d runs, from %d to %d)\n",
			inHand, handled[*runs/2], *runs, handled[0], handled[*runs-1])
	}
}

func once(js jetstream.JetStream, name string, inHand int) (handled int) {
	ctx := context.Background()
	s, err := js.CreateStream(ctx, jetstream.StreamConfig{Name: name, Subjects: []string{name}})
	brokerd.Check(err)
	for range waiting {
		_, err := js.Publish(ctx, name, nil)
		brokerd.Check(err)
	}
	c, err := s.CreateConsumer(ctx, jetstream.ConsumerConfig{Durable: "notify", AckPolicy: jetstream.AckExplicitPolicy, AckWait: ackWait})
	brokerd.Check(err)
	messages, err := c.Messages(jetstream.PullMaxMessages(inHand))
	brokerd.Check(err)
	for {
		msg, err := messages.Next()
		if errors.Is(err, jetstream.ErrMsgIteratorClosed) {
			return handled
		}
		brokerd.Check(err)
		time.Sleep(work)
		handled++
		brokerd.Check(msg.DoubleAck(ctx)) // so that Info below knows about it
		info, err := c.Info(ctx)
		brokerd.Check(err)
		if info.NumPending == 0 && info.NumAckPending == 0 {
			messages.Drain() // the broker has no more; handle what is still in our hands
		}
	}
}
