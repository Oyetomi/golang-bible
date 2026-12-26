// Session prints what the chapter shows of the broker and the router at work.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"

	"meridian/internal/messaging"
	"meridian/internal/messaging/contracts"
	"meridian/measure/brokerd"
)

var (
	ctx    = context.Background()
	opened = messaging.EventSubject(contracts.DisputeOpened{})
	passOn = messaging.CommandSubject(contracts.PassEvidenceOn{})
	silent = slog.New(slog.NewTextHandler(io.Discard, nil))
)

func main() {
	brokerd.Main()
	switch os.Args[1] {
	case "answers":
		answers()
	case "order":
		order()
	case "letter":
		letter()
	}
}

func start() (string, func()) {
	dir, err := os.MkdirTemp(os.TempDir(), "ch16-")
	brokerd.Check(err)
	b := brokerd.Start(dir, "")
	return b.URL, func() { b.Kill(); os.RemoveAll(dir) }
}

func connect(url string, log *slog.Logger) *messaging.Broker {
	b, err := messaging.Connect(ctx, url, messaging.Options{Log: log})
	brokerd.Check(err)
	return b
}

func publish(b *messaging.Broker, m messaging.Message, err error) {
	brokerd.Check(err)
	brokerd.Check(b.Publish(ctx, m))
}

// answers shows what JetStream itself does with a message after each kind of answer.
func answers() {
	const wait = 500 * time.Millisecond
	type answer func(jetstream.Msg) error
	nak := func(m jetstream.Msg) error { return m.Nak() }
	none := func(jetstream.Msg) error { return nil }
	term := func(m jetstream.Msg) error { return m.Term() }
	backOff := []time.Duration{wait, 2 * wait, 4 * wait}
	for _, tc := range []struct {
		name   string
		config jetstream.ConsumerConfig
		say    answer
	}{
		{"MaxDeliver 3, the answer is always nak", jetstream.ConsumerConfig{AckWait: wait, MaxDeliver: 3}, nak},
		{"MaxDeliver 3, there's never an answer", jetstream.ConsumerConfig{AckWait: wait, MaxDeliver: 3}, none},
		{"BackOff 0.5 s, 1 s, 2 s, never an answer", jetstream.ConsumerConfig{BackOff: backOff, MaxDeliver: 5}, none},
		{"the same BackOff, always nak", jetstream.ConsumerConfig{BackOff: backOff, MaxDeliver: 5}, nak},
		{"the answer is term", jetstream.ConsumerConfig{AckWait: wait, MaxDeliver: 3}, term},
	} {
		fmt.Println(tc.name)
		for _, stream := range []string{"EVENTS", "COMMANDS"} {
			url, end := start()
			b := connect(url, silent)
			subject := opened
			if stream == "EVENTS" {
				m, err := messaging.NewEvent(ctx, contracts.DisputeOpened{DisputeID: "D-17"}, time.Now())
				publish(b, m, err)
			} else {
				subject = passOn
				m, err := messaging.NewCommand(ctx, contracts.PassEvidenceOn{DisputeID: "D-17"}, time.Now())
				publish(b, m, err)
			}
			nc, err := nats.Connect(url)
			brokerd.Check(err)
			js, err := jetstream.New(nc)
			brokerd.Check(err)
			tc.config.Durable, tc.config.FilterSubject, tc.config.AckPolicy = "notify", subject, jetstream.AckExplicitPolicy
			c, err := js.CreateConsumer(ctx, stream, tc.config)
			brokerd.Check(err)
			var at []string
			begin := time.Now()
			for {
				msg, err := c.Next(jetstream.FetchMaxWait(3 * time.Second))
				if errors.Is(err, nats.ErrTimeout) || errors.Is(err, jetstream.ErrNoMessages) {
					break
				}
				brokerd.Check(err)
				at = append(at, fmt.Sprintf("%.1f", time.Since(begin).Seconds()))
				brokerd.Check(tc.say(msg))
			}
			if stream == "EVENTS" {
				fmt.Printf("  handed out after %s s, and then never again\n", strings.Join(at, ", "))
			}
			s, err := js.Stream(ctx, stream)
			brokerd.Check(err)
			info, err := c.Info(ctx)
			brokerd.Check(err)
			fmt.Printf("  %-9s messages in the stream: %d, to do for notify: %d\n", stream, s.CachedInfo().State.Msgs, info.NumPending+uint64(info.NumAckPending))
			nc.Close()
			b.Close()
			end()
		}
	}
}

// order shows what the same layers do when they are wrapped in another order.
func order() {
	type layers = []messaging.Middleware
	limit, retry := messaging.TimeLimit(3*time.Second), messaging.Retry(3, 50*time.Millisecond)
	fmt.Printf("%-24s %-28s %s\n", "", "panics once, then works", "hangs until it's cut off")
	fmt.Printf("%-24s %-28s %s\n", "", "calls  result  log lines", "calls  held the line")
	for _, tc := range []struct {
		name  string
		build func(logging messaging.Middleware) layers
	}{
		{"as in our router", func(l messaging.Middleware) layers { return layers{l, limit, retry, messaging.Recovery} }},
		{"Recovery outside Retry", func(l messaging.Middleware) layers { return layers{l, limit, messaging.Recovery, retry} }},
		{"TimeLimit inside Retry", func(l messaging.Middleware) layers { return layers{l, retry, limit, messaging.Recovery} }},
		{"Logging inside Retry", func(l messaging.Middleware) layers { return layers{limit, retry, l, messaging.Recovery} }},
	} {
		var log strings.Builder
		stack := tc.build(messaging.Logging(slog.New(slog.NewTextHandler(&log, nil))))
		calls := 0
		err := messaging.Wrap(func(context.Context, messaging.Message) error {
			if calls++; calls == 1 {
				panic("a map that was nil")
			}
			return nil
		}, stack...)(ctx, messaging.Message{})
		result := "done"
		if err != nil {
			result = "failed"
		}
		lines := strings.Count(log.String(), "\n")

		hangs, begin := 0, time.Now()
		_ = messaging.Wrap(func(ctx context.Context, _ messaging.Message) error {
			hangs++
			<-ctx.Done()
			return ctx.Err()
		}, stack...)(ctx, messaging.Message{})
		fmt.Printf("%-24s %-6d %-7s %-13d %-6d %.1f s\n", tc.name, calls, result, lines, hangs, time.Since(begin).Seconds())
	}
}

// letter follows one message with a bug, from the first failure to the mail.
func letter() {
	url, end := start()
	defer end()
	log := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
		switch a.Key {
		case slog.TimeKey, "took", "subject":
			return slog.Attr{}
		case "id", "correlation":
			return slog.String(a.Key, a.Value.String()[:8])
		}
		return a
	}}))
	notify := func(knowsYen bool) *messaging.Router {
		r := messaging.NewRouter(connect(url, log), log)
		r.Listen("notify", messaging.On(func(_ context.Context, e contracts.DisputeOpened) error {
			if e.Currency == "JPY" && !knowsYen {
				return messaging.Permanent(fmt.Errorf("mail about %s: no way to write %s", e.DisputeID, e.Currency))
			}
			return nil
		}))
		brokerd.Check(r.Start(ctx))
		return r
	}
	desk := connect(url, silent)
	defer desk.Close()
	show := func() (number uint64) {
		for l, err := range desk.Letters(ctx) {
			brokerd.Check(err)
			fmt.Printf("letter %d for %s, %s, %d try, sent back %d times\n  %s\n  %s\n", l.Number, l.Listener, l.Class, l.Tries, l.Returns, l.Reason, l.Data)
			number = l.Number
		}
		return number
	}
	old := notify(false)
	for _, e := range []contracts.DisputeOpened{
		{DisputeID: "D-31", MerchantID: "M-9", AmountCents: 6400, Currency: "JPY"},
		{DisputeID: "D-32", MerchantID: "M-4", AmountCents: 1995, Currency: "USD"},
	} {
		m, err := messaging.NewEvent(ctx, e, time.Now())
		publish(desk, m, err)
		time.Sleep(200 * time.Millisecond)
	}
	brokerd.Check(old.Stop(ctx))
	fmt.Println("\n-- Letters")
	number := show()
	fmt.Println("\n-- the bug is fixed, the new version runs, and Ana sends the letter back")
	fixed := notify(true)
	brokerd.Check(desk.SendBack(ctx, number))
	time.Sleep(200 * time.Millisecond)
	brokerd.Check(fixed.Stop(ctx))
	fmt.Println("\n-- Letters")
	if show() == 0 {
		fmt.Println("none")
	}
}
