package messaging_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"

	"meridian/internal/messaging"
	"meridian/internal/messaging/natstest"
)

// limit is how long a test waits for something that should happen at once. No test
// waits for a time to pass: each one waits until a certain thing is true.
const limit = 10 * time.Second

func connect(t *testing.T, url string, o messaging.Options) *messaging.Broker {
	t.Helper()
	b, err := messaging.Connect(t.Context(), url, o)
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}
	return b
}

// quick lets a message that failed come back almost at once.
var quick = messaging.Options{RetryAfter: time.Millisecond}

// ask gives a test its own view of the broker, beside the one of our code.
func ask(t *testing.T, url string) jetstream.JetStream {
	t.Helper()
	nc, err := nats.Connect(url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(nc.Close)
	js, err := jetstream.New(nc)
	if err != nil {
		t.Fatal(err)
	}
	return js
}

// eventually waits until ok is true.
func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(limit); !ok(); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("waited %v until %s", limit, what)
		}
	}
}

// settled reports whether the broker has nothing more for a listener: no message
// that it didn't hand out yet, and none that it handed out and has no answer for.
// Until the listener was given count messages, there is more to come.
func settled(t *testing.T, js jetstream.JetStream, stream, name string, count uint64) bool {
	t.Helper()
	c, err := js.Consumer(t.Context(), stream, name)
	if err != nil {
		t.Fatalf("the broker doesn't know %s: %v", name, err)
	}
	info, err := c.Info(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return info.Delivered.Stream >= count && info.NumPending == 0 && info.NumAckPending == 0
}

func publish(t *testing.T, p messaging.Publisher, m messaging.Message) {
	t.Helper()
	if err := p.Publish(t.Context(), m); err != nil {
		t.Fatalf("Publish = %v, want nil", err)
	}
}

func TestBroker(t *testing.T) {
	t.Run("a message that no stream takes is an error for the publisher", func(t *testing.T) {
		b := connect(t, natstest.Start(t).URL, quick)
		defer b.Close()
		m := news(t, "D-17")
		m.Subject = "evnt.disputes.dispute_opened" // somebody can't type
		if err := b.Publish(t.Context(), m); err == nil {
			t.Errorf("Publish on %s = nil, but the message is in no stream, so it's lost", m.Subject)
		}
	})

	t.Run("a broker that is gone is an error for the publisher", func(t *testing.T) {
		srv := natstest.Start(t)
		b := connect(t, srv.URL, quick)
		defer b.Close()
		srv.Stop()
		ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
		defer cancel()
		if err := b.Publish(ctx, news(t, "D-17")); err == nil {
			t.Error("Publish = nil, but nobody can have taken the message: the broker is stopped")
		}
	})

	t.Run("a message whose handler failed comes again", func(t *testing.T) {
		srv := natstest.Start(t)
		b := connect(t, srv.URL, quick)
		defer b.Close()
		var done diary
		m, tries := news(t, "D-17"), 0
		listen(t, b, "notify", opened, func(ctx context.Context, m messaging.Message) error {
			if tries++; tries == 1 {
				return errors.New("the mail server is down")
			}
			return done.handle(ctx, m)
		})
		publish(t, b, m)
		js := ask(t, srv.URL)
		eventually(t, "the broker has nothing more for notify", func() bool { return settled(t, js, "EVENTS", "notify", 1) })
		if got := done.got(); !slices.Equal(got, []string{m.ID}) {
			t.Errorf("the handler failed the first time, and the broker has nothing more for it. The work was done %d times, want 1", len(got))
		}
	})

	t.Run("a message whose handler never answered goes to another copy of the program", func(t *testing.T) {
		srv := natstest.Start(t)
		o := messaging.Options{AckWait: 200 * time.Millisecond, RetryAfter: time.Millisecond}
		first, second := connect(t, srv.URL, o), connect(t, srv.URL, o)
		taken, dead := make(chan struct{}, 10), make(chan struct{})
		defer second.Close()
		defer first.Close()
		defer close(dead)
		listen(t, first, "notify", opened, func(context.Context, messaging.Message) error {
			taken <- struct{}{}
			<-dead // like a program that was killed: no answer, whatever happens
			return errors.New("killed")
		})
		m := news(t, "D-17")
		publish(t, first, m)
		<-taken
		var done diary
		listen(t, second, "notify", opened, done.handle)
		js := ask(t, srv.URL)
		eventually(t, "the second copy has the message, or the broker has nothing more", func() bool {
			return len(done.got()) > 0 || settled(t, js, "EVENTS", "notify", 1)
		})
		if got := done.got(); !slices.Equal(got, []string{m.ID}) {
			t.Error("the first copy took the message and died. The broker has nothing more for notify, so nobody ever does the work")
		}
	})

	t.Run("a message whose work is done doesn't come again", func(t *testing.T) {
		srv := natstest.Start(t)
		b := connect(t, srv.URL, quick)
		var done diary
		listen(t, b, "notify", opened, done.handle)
		var want []string
		for range 20 {
			m := news(t, "D-17")
			want = append(want, m.ID)
			publish(t, b, m)
		}
		js := ask(t, srv.URL)
		eventually(t, "the broker has nothing more for notify", func() bool { return settled(t, js, "EVENTS", "notify", 20) })
		b.Close()
		if got := done.got(); !slices.Equal(got, want) {
			t.Errorf("20 messages, and the work was done %d times, or not in order", len(got))
		}
		again := connect(t, srv.URL, quick)
		defer again.Close()
		listen(t, again, "notify", opened, done.handle)
		last := news(t, "D-18")
		publish(t, again, last)
		eventually(t, "notify has the new message", func() bool { return slices.Contains(done.got(), last.ID) })
		if got := done.got(); len(got) != 21 {
			t.Errorf("after a restart of the program, notify was given %d messages, want only the new one", len(got)-20)
		}
	})

	t.Run("a message that is sent twice is kept once", func(t *testing.T) {
		b := connect(t, natstest.Start(t).URL, quick)
		defer b.Close()
		var done diary
		listen(t, b, "notify", opened, done.handle)
		m, last := news(t, "D-17"), news(t, "D-18")
		publish(t, b, m)
		publish(t, b, m) // the first receipt got lost, for example
		publish(t, b, last)
		eventually(t, "notify has the last message", func() bool { return slices.Contains(done.got(), last.ID) })
		if got := done.got(); !slices.Equal(got, []string{m.ID, last.ID}) {
			t.Errorf("notify was given %d messages, want 2", len(got))
		}
	})

	t.Run("news waits for a listener that isn't there yet, also while the broker restarts", func(t *testing.T) {
		srv := natstest.Start(t)
		b := connect(t, srv.URL, quick)
		defer b.Close()
		var notify, archive diary
		listen(t, b, "notify", opened, notify.handle)
		m := news(t, "D-17")
		publish(t, b, m)
		eventually(t, "notify has the message", func() bool { return len(notify.got()) == 1 })
		srv.Stop()
		srv.Restart()
		eventually(t, "a new listener can come", func() bool {
			return b.Subscribe(t.Context(), "archive", []string{opened}, archive.handle) == nil
		})
		eventually(t, "archive has the message", func() bool { return len(archive.got()) == 1 })
		if got := archive.got(); got[0] != m.ID {
			t.Errorf("archive was given %s, want %s", got[0], m.ID)
		}
	})

	t.Run("a message arrives as it was sent", func(t *testing.T) {
		b := connect(t, natstest.Start(t).URL, quick)
		defer b.Close()
		arrived := make(chan messaging.Message, 1)
		listen(t, b, "notify", opened, func(_ context.Context, m messaging.Message) error { arrived <- m; return nil })
		want := news(t, "D-17")
		want.CorrelationID, want.CausationID = "request-1", "message-0"
		publish(t, b, want)
		select {
		case got := <-arrived:
			if got.ID != want.ID || got.Subject != want.Subject || !got.Time.Equal(want.Time) || got.CorrelationID != want.CorrelationID ||
				got.CausationID != want.CausationID || string(got.Data) != string(want.Data) {
				t.Errorf("sent    %+v\narrived %+v", want, got)
			}
		case <-time.After(limit):
			t.Errorf("nothing arrived in %v", limit)
		}
	})
}
