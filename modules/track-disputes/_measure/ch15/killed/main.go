// Killed counts the news that is lost when a program dies with "kill -9" while it
// opens disputes and mails merchants. The news travels through a Bus or a Broker.
//
// The program that dies opens a dispute every millisecond. For each it publishes
// DisputeOpened, and when Publish has returned nil it prints the message's ID: this
// is what it promised. A listener called notify writes the ID into a file, which
// stands for an e-mail that has left, and then waits 3 milliseconds for the mail
// server's answer. So the mails can't keep up, and news waits.
package main

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"

	"meridian/internal/messaging"
	"meridian/internal/messaging/contracts"
	"meridian/measure/brokerd"
)

var patience = messaging.Options{AckWait: 500 * time.Millisecond, RetryAfter: 10 * time.Millisecond}

func main() {
	brokerd.Main()
	kills := flag.Int("kills", 20, "how often to kill each program")
	flag.Parse()
	if flag.Arg(0) == "run-the-program" {
		openDisputes(flag.Arg(1), flag.Arg(2))
		return
	}
	for _, url := range []string{"", brokerd.Start(folder(), "").URL} {
		var promised, lost, twice []int
		for range *kills {
			p, l, t := once(url)
			promised, lost, twice = append(promised, p), append(lost, l), append(twice, t)
		}
		name := "a bus in the program"
		if url != "" {
			name = "a broker beside it"
		}
		fmt.Printf("%s, %d kills\n", name, *kills)
		row("disputes opened", promised)
		row("merchants never mailed", lost)
		row("merchants mailed twice", twice)
	}

	// Now the broker dies, and the program that publishes lives.
	broker := brokerd.Start(folder(), "")
	var receipts, missing []int
	for range *kills {
		r, m := killBroker(broker)
		receipts, missing = append(receipts, r), append(missing, m)
	}
	fmt.Printf("the broker itself, %d kills\n", *kills)
	row("receipts it gave", receipts)
	row("messages it lost", missing)
}

func row(what string, counts []int) {
	sum := 0
	for _, n := range counts {
		sum += n
	}
	slices.Sort(counts)
	fmt.Printf("  %-22s %6d   (per kill: median %d, from %d to %d)\n", what, sum, counts[len(counts)/2], counts[0], counts[len(counts)-1])
}

func folder() string {
	dir, err := os.MkdirTemp(os.TempDir(), "ch15-")
	brokerd.Check(err)
	return dir
}

func dispute(n int) messaging.Message {
	m, err := messaging.NewEvent(context.Background(), contracts.DisputeOpened{
		DisputeID: fmt.Sprintf("D-%d", n), MerchantID: "M-4", PaymentID: "P-88", AmountCents: 4250, Currency: "USD", Reason: "product_not_received",
	}, time.Now())
	brokerd.Check(err)
	return m
}

// mail returns the listener notify.
func mail(file string) messaging.Handler {
	f, err := os.OpenFile(file, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	brokerd.Check(err)
	return func(_ context.Context, m messaging.Message) error {
		if _, err := fmt.Fprintln(f, m.ID); err != nil { // the mail has left
			return err
		}
		time.Sleep(3 * time.Millisecond) // the mail server's answer
		return nil
	}
}

// openDisputes is the program that dies.
func openDisputes(url, file string) {
	ctx := context.Background()
	var p messaging.Publisher
	var s messaging.Subscriber
	if url == "" {
		b := messaging.NewBus(10_000)
		p, s = b, b
	} else {
		b, err := messaging.Connect(ctx, url, patience)
		brokerd.Check(err)
		p, s = b, b
	}
	brokerd.Check(s.Subscribe(ctx, "notify", []string{messaging.EventSubject(contracts.DisputeOpened{})}, mail(file)))
	for n := range 10_000 {
		m := dispute(n)
		brokerd.Check(p.Publish(ctx, m))
		fmt.Println(m.ID)
		time.Sleep(time.Millisecond)
	}
}

// once kills the program one time, starts it again to finish what is left, and
// compares what it promised with the mails that have left.
func once(url string) (promised, lost, twice int) {
	dir := folder()
	defer os.RemoveAll(dir)
	file := filepath.Join(dir, "mails")
	self, err := os.Executable()
	brokerd.Check(err)
	cmd := exec.Command(self, "run-the-program", url, file)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, os.Stderr
	brokerd.Check(cmd.Start())
	time.Sleep(200*time.Millisecond + rand.N(200*time.Millisecond))
	brokerd.Check(cmd.Process.Kill())
	_ = cmd.Wait()
	ids := strings.Split(out.String(), "\n")
	ids = ids[:len(ids)-1] // the last one ends with no newline, so it's empty or cut off

	if url != "" { // a bus has nothing left to finish
		b, err := messaging.Connect(context.Background(), url, patience)
		brokerd.Check(err)
		brokerd.Check(b.Subscribe(context.Background(), "notify", []string{messaging.EventSubject(contracts.DisputeOpened{})}, mail(file)))
		waitUntilNothingIsLeft(url)
		b.Close()
	}
	mails, err := os.ReadFile(file)
	brokerd.Check(err)
	left := map[string]int{}
	for _, id := range strings.Fields(string(mails)) {
		if left[id]++; left[id] == 2 {
			twice++
		}
	}
	for _, id := range ids {
		if left[id] == 0 {
			lost++
		}
	}
	return len(ids), lost, twice
}

func events(url string) (jetstream.Stream, func()) {
	nc, err := nats.Connect(url)
	brokerd.Check(err)
	js, err := jetstream.New(nc)
	brokerd.Check(err)
	s, err := js.Stream(context.Background(), "EVENTS")
	brokerd.Check(err)
	return s, nc.Close
}

func waitUntilNothingIsLeft(url string) {
	s, done := events(url)
	defer done()
	c, err := s.Consumer(context.Background(), "notify")
	brokerd.Check(err)
	for {
		info, err := c.Info(context.Background())
		brokerd.Check(err)
		if info.NumPending == 0 && info.NumAckPending == 0 {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// killBroker publishes until the broker is killed, starts it again and counts the
// messages that it gave a receipt for and no longer has.
func killBroker(broker *brokerd.Broker) (receipts, missing int) {
	b, err := messaging.Connect(context.Background(), broker.URL, patience)
	brokerd.Check(err)
	ctx, cancel := context.WithCancel(context.Background())
	var promised []string
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		for n := 0; ; n++ {
			m := dispute(n)
			if b.Publish(ctx, m) != nil {
				return
			}
			promised = append(promised, m.ID)
		}
	}()
	time.Sleep(50*time.Millisecond + rand.N(100*time.Millisecond))
	broker.Kill()
	cancel()
	<-stopped
	b.Close()
	broker.Restart()

	s, done := events(broker.URL)
	defer done()
	has := map[string]bool{}
	info, err := s.Info(context.Background())
	brokerd.Check(err)
	c, err := s.OrderedConsumer(context.Background(), jetstream.OrderedConsumerConfig{})
	brokerd.Check(err)
	messages, err := c.Messages()
	brokerd.Check(err)
	defer messages.Stop()
	for range info.State.Msgs {
		msg, err := messages.Next()
		brokerd.Check(err)
		has[msg.Headers().Get(jetstream.MsgIDHeader)] = true
	}
	for _, id := range promised {
		if !has[id] {
			missing++
		}
	}
	return len(promised), missing
}
