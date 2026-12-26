// Session prints what the chapter shows of the broker at work.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"time"

	"meridian/internal/messaging"
	"meridian/internal/messaging/contracts"
	"meridian/measure/brokerd"
)

var (
	ctx    = context.Background()
	opened = messaging.EventSubject(contracts.DisputeOpened{})
	sent   = messaging.EventSubject(contracts.EvidenceSent{})
	passOn = messaging.CommandSubject(contracts.PassEvidenceOn{})
	start  time.Time
)

func say(format string, args ...any) {
	fmt.Printf("%.1f s  %s\n", time.Since(start).Seconds(), fmt.Sprintf(format, args...))
}

func main() {
	brokerd.Main()
	dir, err := os.MkdirTemp(os.TempDir(), "ch15-")
	brokerd.Check(err)
	b, err := messaging.Connect(ctx, brokerd.Start(dir, "").URL, messaging.Options{})
	brokerd.Check(err)
	start = time.Now()
	switch os.Args[1] {
	case "again":
		again(b)
	case "commands":
		commands(b)
	case "thread":
		thread(b)
	}
	b.Close()
}

func publish(b *messaging.Broker, id string) {
	m, err := messaging.NewEvent(ctx, contracts.DisputeOpened{DisputeID: id, MerchantID: "M-4"}, time.Now())
	brokerd.Check(err)
	brokerd.Check(b.Publish(ctx, m))
	say("the broker has the news about %s", id)
}

func disputeIn(m messaging.Message) string {
	var e contracts.DisputeOpened
	brokerd.Check(json.Unmarshal(m.Data, &e))
	return e.DisputeID
}

// again shows a message that comes back, and a listener that comes late.
func again(b *messaging.Broker) {
	publish(b, "D-17")
	publish(b, "D-22")
	tries := 0
	done := make(chan struct{}, 10)
	brokerd.Check(b.Subscribe(ctx, "notify", []string{opened}, func(_ context.Context, m messaging.Message) error {
		if tries++; tries == 1 {
			say("notify: %s, the mail server doesn't answer", disputeIn(m))
			return errors.New("the mail server doesn't answer")
		}
		say("notify: %s, mailed", disputeIn(m))
		done <- struct{}{}
		return nil
	}))
	<-done
	<-done
	say("archive listens for the first time")
	brokerd.Check(b.Subscribe(ctx, "archive", []string{opened}, func(_ context.Context, m messaging.Message) error {
		say("archive: %s, filed", disputeIn(m))
		done <- struct{}{}
		return nil
	}))
	<-done
	<-done
}

// commands shows that only one part can listen to a command.
func commands(b *messaging.Broker) {
	nothing := func(context.Context, messaging.Message) error { return nil }
	for _, name := range []string{"network", "network", "archive"} {
		fmt.Printf("%s listens to %s: %v\n", name, passOn, b.Subscribe(ctx, name, []string{passOn}, nothing))
	}
}

// thread shows the ids of what one request set off.
func thread(b *messaging.Broker) {
	var all sync.WaitGroup
	all.Add(2)
	short := func(id string) string { return (id + "--------")[:8] }
	show := func(m messaging.Message) {
		fmt.Printf("%-34s %s  %s  %s\n", m.Subject, short(m.ID), short(m.CorrelationID), short(m.CausationID))
		all.Done()
	}
	brokerd.Check(b.Subscribe(ctx, "policy", []string{sent}, func(ctx context.Context, m messaging.Message) error {
		show(m)
		next, err := messaging.NewCommand(ctx, contracts.PassEvidenceOn{DisputeID: "D-17"}, time.Now())
		if err != nil {
			return err
		}
		return b.Publish(ctx, next)
	}))
	brokerd.Check(b.Subscribe(ctx, "network", []string{passOn}, func(_ context.Context, m messaging.Message) error {
		show(m)
		return nil
	}))
	evidence := messaging.Correlate(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m, err := messaging.NewEvent(r.Context(), contracts.EvidenceSent{DisputeID: "D-17", MerchantID: "M-4"}, time.Now())
		brokerd.Check(err)
		brokerd.Check(b.Publish(r.Context(), m))
	}))
	w := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/disputes/D-17/evidence", nil)
	fmt.Printf("%-34s %-8s  %-8s  %-8s\n", "message", "id", "request", "cause")
	evidence.ServeHTTP(w, r)
	all.Wait()
	fmt.Printf("\nthe answer says %s: %s...\n", messaging.CorrelationHeader, short(w.Header().Get(messaging.CorrelationHeader)))
}
