// Session prints what the chapter shows of the broker at work.
package main

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"log/slog"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"

	"meridian/internal/messaging"
	"meridian/measure/brokerd"
	"meridian/measure/load"
)

var ctx = context.Background()

func main() {
	brokerd.Main()
	switch os.Args[1] {
	case "ways":
		ways()
	case "holders":
		holders()
	case "lines":
		lines()
	case "grow":
		grow()
	}
}

func start() (string, func()) {
	dir, err := os.MkdirTemp(os.TempDir(), "ch18-")
	brokerd.Check(err)
	b := brokerd.Start(dir, "")
	return b.URL, func() { b.Kill(); os.RemoveAll(dir) }
}

// program is one copy of a program, with a connection of its own.
func program(url string) (jetstream.JetStream, *nats.Conn) {
	nc, err := nats.Connect(url)
	brokerd.Check(err)
	js, err := jetstream.New(nc)
	brokerd.Check(err)
	return js, nc
}

// ways compares what a consumer of one partition can promise.
func ways() {
	const wait, ttl = 2 * time.Second, 4 * time.Second
	url, end := start()
	defer end()
	js, _ := program(url)
	_, err := js.CreateStream(ctx, jetstream.StreamConfig{Name: "T", Subjects: []string{"t.*"}})
	brokerd.Check(err)
	const count = 5000
	for i := range count {
		_, err := js.Publish(ctx, "t.p2", fmt.Append(nil, i+1))
		brokerd.Check(err)
	}
	for _, w := range []struct {
		name   string
		config jetstream.ConsumerConfig
		pull   []jetstream.PullMessagesOpt
	}{
		{"MaxAckPending 1", jetstream.ConsumerConfig{MaxAckPending: 1}, nil},
		{"pinned client", jetstream.ConsumerConfig{PriorityPolicy: jetstream.PriorityPolicyPinned, PriorityGroups: []string{"g"}, PinnedTTL: ttl}, []jetstream.PullMessagesOpt{jetstream.PullPriorityGroup("g")}},
		{"pinned client and MaxAckPending 1", jetstream.ConsumerConfig{MaxAckPending: 1, PriorityPolicy: jetstream.PriorityPolicyPinned, PriorityGroups: []string{"g"}, PinnedTTL: ttl}, []jetstream.PullMessagesOpt{jetstream.PullPriorityGroup("g")}},
	} {
		w.config.AckPolicy, w.config.AckWait = jetstream.AckExplicitPolicy, wait
		if w.config.MaxAckPending == 1 {
			w.pull = append(w.pull, jetstream.PullMaxMessages(1)) // it can't get more anyway
		} else {
			w.pull = append(w.pull, jetstream.PullMaxMessages(10))
		}
		fmt.Println(w.name)

		// How fast can one client go through messages that need no work?
		var speeds []float64
		for range 5 {
			w.config.Durable = "speed"
			_, err := js.CreateConsumer(ctx, "T", w.config)
			brokerd.Check(err)
			in, stop := messages(js, "speed", w.pull)
			began := time.Now()
			for range count {
				brokerd.Check((<-in).Ack())
			}
			speeds = append(speeds, count/time.Since(began).Seconds())
			stop()
			brokerd.Check(js.DeleteConsumer(ctx, "T", "speed"))
		}
		fmt.Printf("  %s messages a second\n", load.Show(speeds, "%.0f"))

		// Message 3 fails once and has a pause of 5 ms.
		w.config.Durable = "fail"
		_, err := js.CreateConsumer(ctx, "T", w.config)
		brokerd.Check(err)
		in, stop := messages(js, "fail", w.pull)
		failed := false
		var done []string
		for len(done) < 8 || !failed {
			m := <-in
			if string(m.Data()) == "3" && !failed {
				failed = true
				brokerd.Check(m.NakWithDelay(5 * time.Millisecond))
				continue
			}
			time.Sleep(time.Millisecond) // the work
			brokerd.Check(m.Ack())
			done = append(done, string(m.Data()))
		}
		stop()
		brokerd.Check(js.DeleteConsumer(ctx, "T", "fail"))
		fmt.Printf("  3 fails once; finished in this order: %s\n", strings.Join(done, " "))

		// The first of two clients dies with message 3 in hand.
		w.config.Durable = "die"
		_, err = js.CreateConsumer(ctx, "T", w.config)
		brokerd.Check(err)
		first, nc := program(url)
		in, _ = messages(first, "die", w.pull)
		brokerd.Check((<-in).Ack())
		brokerd.Check((<-in).Ack())
		<-in
		nc.Close()
		died := time.Now()
		in, stop = messages(js, "die", w.pull)
		done = nil
		m := <-in
		took := time.Since(died)
		for {
			brokerd.Check(m.Ack())
			if done = append(done, string(m.Data())); len(done) == 9 {
				break
			}
			m = <-in
		}
		stop()
		brokerd.Check(js.DeleteConsumer(ctx, "T", "die"))
		fmt.Printf("  a client dies with 3 in hand; %.1f s later the other one goes on: %s\n\n", took.Seconds(), strings.Join(done, " "))
	}
}

// messages gives what a consumer hands out to a channel.
func messages(js jetstream.JetStream, name string, pull []jetstream.PullMessagesOpt) (<-chan jetstream.Msg, func()) {
	c, err := js.Consumer(ctx, "T", name)
	brokerd.Check(err)
	it, err := c.Messages(pull...)
	brokerd.Check(err)
	in, gone := make(chan jetstream.Msg), make(chan struct{})
	go func() {
		for {
			m, err := it.Next(jetstream.NextMaxWait(100 * time.Millisecond)) // as in broker.go
			if errors.Is(err, nats.ErrTimeout) {
				m, err = it.Next()
			}
			if err != nil {
				return
			}
			select {
			case in <- m:
			case <-gone:
				return
			}
		}
	}()
	return in, func() { close(gone); it.Stop() }
}

// holders shows two copies of a listener with the same event in hand.
func holders() {
	url, end := start()
	defer end()
	began := time.Now()
	var mu sync.Mutex
	say := func(who, what string) {
		mu.Lock()
		defer mu.Unlock()
		fmt.Printf("%3.1f s  %-7s %s\n", time.Since(began).Seconds(), who, what)
	}
	connect := func() *messaging.Broker {
		b, err := messaging.Connect(ctx, url, messaging.Options{AckWait: time.Second, Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
		brokerd.Check(err)
		return b
	}
	load.Publish(url, []load.Event{{Dispute: "D-17", N: 1}, {Dispute: "D-17", N: 2}}, func(e load.Event) string { return e.Dispute })
	first, second := connect(), connect()
	has := make(chan struct{})
	var both sync.WaitGroup
	both.Add(3)
	var once sync.Once
	brokerd.Check(first.SubscribeInOrder(ctx, "worklist", []string{load.Subject}, func(_ context.Context, m messaging.Message) error {
		once.Do(func() {
			say("copy 1", "gets "+m.ID+" and hangs")
			close(has)
			time.Sleep(1500 * time.Millisecond)
			say("copy 1", "wakes up and finishes "+m.ID)
			both.Done()
		})
		return nil
	}))
	<-has
	brokerd.Check(second.SubscribeInOrder(ctx, "worklist", []string{load.Subject}, func(_ context.Context, m messaging.Message) error {
		say("copy 2", "gets "+m.ID+" and finishes it")
		both.Done()
		return nil
	}))
	both.Wait()
	first.Close()
	second.Close()
}

// lines asks the broker's own function for the partitions of some disputes.
func lines() {
	url, end := start()
	defer end()
	js, _ := program(url)
	_, err := js.CreateStream(ctx, jetstream.StreamConfig{Name: "P", Subjects: []string{"in.*"},
		SubjectTransform: &jetstream.SubjectTransformConfig{Source: "in.*", Destination: "out.{{partition(8,1)}}.{{wildcard(1)}}"}})
	brokerd.Check(err)
	s, err := js.Stream(ctx, "P")
	brokerd.Check(err)
	same := 0
	const count = 10000
	for i := range count {
		id := fmt.Sprint("D-", i+1)
		receipt, err := js.Publish(ctx, "in."+id, nil)
		brokerd.Check(err)
		if n := messaging.PartitionOf(id); n < messaging.Partitions {
			m, err := s.GetMsg(ctx, receipt.Sequence)
			brokerd.Check(err)
			if m.Subject == fmt.Sprintf("out.%d.%s", n, id) {
				same++
			}
			if id == "D-17" || id == "D-22" || id == "D-31" {
				fmt.Printf("the broker keeps in.%s as %s\n", id, m.Subject)
			}
		}
	}
	fmt.Printf("PartitionOf gives the same number for %d of %d disputes\n", same, count)
}

// grow counts the disputes that get another line when the number of lines changes.
func grow() {
	const count = 100000
	lineOf := func(id string, n uint32) uint32 {
		h := fnv.New32a()
		h.Write([]byte(id))
		return h.Sum32() % n
	}
	for _, n := range []uint32{9, 12, 16} {
		moved := 0
		for i := range count {
			if id := fmt.Sprint("D-", i+1); lineOf(id, 8) != lineOf(id, n) {
				moved++
			}
		}
		fmt.Printf("from 8 lines to %2d: %.1f %% of %d disputes move\n", n, 100*float64(moved)/count, count)
	}
}
