package messaging_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"meridian/internal/messaging"
	"meridian/internal/messaging/contracts"
	"meridian/internal/messaging/natstest"
)

// silent is a log that nobody reads.
var silent = slog.New(slog.NewTextHandler(io.Discard, nil))

// raw returns an event with this content, for content that no Go type would give.
func raw(t *testing.T, subject, content string) messaging.Message {
	t.Helper()
	m := news(t, "D-0")
	m.Subject, m.Data = subject, json.RawMessage(content)
	return m
}

// evidence returns the event that a dispute's evidence was sent.
func evidence(t *testing.T, disputeID string) messaging.Message {
	t.Helper()
	m := raw(t, sent, "")
	m.Data = json.RawMessage(`{"dispute_id":"` + disputeID + `","merchant_id":"M-4"}`)
	return m
}

// A pile holds what a handler was given.
type pile[T any] struct {
	mu   sync.Mutex
	list []T
}

func (p *pile[T]) add(_ context.Context, content T) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.list = append(p.list, content)
	return nil
}

func (p *pile[T]) got() []T {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.list)
}

func start(t *testing.T, r *messaging.Router) {
	t.Helper()
	if err := r.Start(t.Context()); err != nil {
		t.Fatalf("Start = %v, want nil", err)
	}
}

func stop(t *testing.T, r *messaging.Router) {
	t.Helper()
	if err := r.Stop(context.WithoutCancel(t.Context())); err != nil {
		t.Errorf("Stop = %v, want nil", err)
	}
}

func TestRouter(t *testing.T) {
	t.Run("a handler gets its event as a Go type", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			bus := messaging.NewBus(10)
			r := messaging.NewRouter(bus, silent)
			var notify pile[contracts.DisputeOpened]
			r.Listen("notify", messaging.On(notify.add))
			start(t, r)
			publish(t, bus, news(t, "D-17"))
			stop(t, r)
			want := []contracts.DisputeOpened{{DisputeID: "D-17", MerchantID: "M-4", AmountCents: 4250, Currency: "USD"}}
			if got := notify.got(); !reflect.DeepEqual(got, want) {
				t.Errorf("notify was given %+v\nwant %+v", got, want)
			}
		})
	})

	t.Run("nothing of one message shows up in the next", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			bus := messaging.NewBus(10)
			r := messaging.NewRouter(bus, silent)
			var notify pile[contracts.DisputeOpened]
			r.Listen("notify", messaging.On(notify.add))
			start(t, r)
			publish(t, bus, news(t, "D-17")) // 4250 USD
			publish(t, bus, raw(t, opened, `{"dispute_id":"D-22","merchant_id":"M-9"}`))
			stop(t, r)
			got := notify.got()
			if len(got) != 2 {
				t.Fatalf("notify was given %d events, want 2", len(got))
			}
			if want := (contracts.DisputeOpened{DisputeID: "D-22", MerchantID: "M-9"}); got[1] != want {
				t.Errorf("the message about D-22 says nothing of an amount.\nnotify was given %+v\nwant             %+v", got[1], want)
			}
		})
	})

	t.Run("content that can't be read doesn't reach the handler", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			bus := messaging.NewBus(10)
			r := messaging.NewRouter(bus, silent)
			var notify pile[contracts.DisputeOpened]
			r.Listen("notify", messaging.On(notify.add))
			start(t, r)
			publish(t, bus, raw(t, opened, `{"dispute_id":"D-17","amount_cents":"a lot"}`))
			publish(t, bus, news(t, "D-22"))
			stop(t, r)
			if got := notify.got(); len(got) != 1 || got[0].DisputeID != "D-22" {
				t.Errorf("the first message says \"a lot\" where a number belongs. notify was given %+v, want only D-22", got)
			}
		})
	})

	t.Run("a listener with two handlers takes one message at a time, in the order they came", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			bus := messaging.NewBus(100)
			r := messaging.NewRouter(bus, silent)
			var got pile[string]
			r.Listen("archive",
				messaging.On(func(ctx context.Context, e contracts.DisputeOpened) error {
					return got.add(ctx, "opened "+e.DisputeID)
				}),
				messaging.On(func(ctx context.Context, e contracts.EvidenceSent) error {
					return got.add(ctx, "evidence "+e.DisputeID)
				}),
			)
			start(t, r)
			var want []string
			for _, id := range []string{"D-1", "D-2", "D-3", "D-4", "D-5"} {
				publish(t, bus, news(t, id))
				publish(t, bus, evidence(t, id))
				want = append(want, "opened "+id, "evidence "+id)
			}
			stop(t, r)
			if got := got.got(); !slices.Equal(got, want) {
				t.Errorf("archive heard %v\nwant          %v", got, want)
			}
		})
	})

	t.Run("each message finds its handler through the broker, too", func(t *testing.T) {
		srv := natstest.Start(t)
		b := connect(t, srv.URL, quick)
		r := messaging.NewRouter(b, silent)
		var disputes pile[contracts.DisputeOpened]
		var sentIn pile[contracts.EvidenceSent]
		var orders pile[contracts.PassEvidenceOn]
		r.Listen("archive", messaging.On(disputes.add), messaging.On(sentIn.add))
		r.Listen("network", messaging.Do(orders.add))
		start(t, r)
		for _, id := range []string{"D-1", "D-2", "D-3"} {
			publish(t, b, news(t, id))
			publish(t, b, evidence(t, id))
			publish(t, b, order(t, id))
		}
		js := ask(t, srv.URL)
		eventually(t, "the broker has nothing more for network", func() bool { return settled(t, js, "COMMANDS", "network", 3) })
		// The broker must have handed out all six events, or it never will.
		eventually(t, "the broker has nothing more for archive", func() bool { return settled(t, js, "EVENTS", "archive", 5) })
		stop(t, r)
		if got := disputes.got(); len(got) != 3 || got[0].DisputeID != "D-1" {
			t.Errorf("3 disputes were opened, and archive's handler for that was given %+v", got)
		}
		if got := sentIn.got(); len(got) != 3 || got[0].DisputeID != "D-1" {
			t.Errorf("evidence was sent 3 times, and archive's handler for that was given %+v", got)
		}
		if got := orders.got(); len(got) != 3 {
			t.Errorf("3 commands were given, and network's handler was given %+v", got)
		}
	})

	t.Run("two handlers for the same event in one listener are a mistake", func(t *testing.T) {
		r := messaging.NewRouter(messaging.NewBus(10), silent)
		var a, b pile[contracts.DisputeOpened]
		r.Listen("notify", messaging.On(a.add), messaging.On(b.add))
		err := r.Start(t.Context())
		if err == nil {
			t.Error("Start = nil. notify has two handlers for dispute_opened, and nobody can say which one is right")
		} else if !strings.Contains(err.Error(), "notify") || !strings.Contains(err.Error(), opened) {
			t.Errorf("the error is %q; it should name notify and %s", err, opened)
		}
		stop(t, r)
	})

	t.Run("two listeners with the same name are a mistake", func(t *testing.T) {
		r := messaging.NewRouter(messaging.NewBus(10), silent)
		var a pile[contracts.DisputeOpened]
		var b pile[contracts.EvidenceSent]
		r.Listen("archive", messaging.On(a.add))
		r.Listen("archive", messaging.On(b.add))
		err := r.Start(t.Context())
		if err == nil {
			t.Error("Start = nil. To the broker, two listeners called archive are two copies of one, and they share the messages")
		} else if !strings.Contains(err.Error(), "archive") {
			t.Errorf("the error is %q; it should name archive", err)
		}
		stop(t, r)
	})

	t.Run("when Stop runs out of time, it tells the handlers to stop", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			bus := messaging.NewBus(10)
			r := messaging.NewRouter(bus, silent)
			r.Listen("notify", messaging.On(func(ctx context.Context, _ contracts.DisputeOpened) error {
				<-ctx.Done() // a mail server that never answers
				return ctx.Err()
			}))
			start(t, r)
			publish(t, bus, news(t, "D-17"))
			synctest.Wait() // the handler is at work
			ctx, cancel := context.WithTimeout(t.Context(), time.Second)
			defer cancel()
			begin := time.Now()
			if err, took := r.Stop(ctx), time.Since(begin); err != nil || took != time.Second {
				t.Errorf("Stop had a second, and came back after %v with %v, want 1s and nil. Did the handler's context end? r.bound sees to that", took, err)
			}
		})
	})

	t.Run("a handler that doesn't look at its context can't hold up Stop", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			bus, release := messaging.NewBus(10), make(chan struct{})
			r := messaging.NewRouter(bus, silent)
			r.Listen("notify", messaging.On(func(context.Context, contracts.DisputeOpened) error {
				<-release
				return nil
			}))
			start(t, r)
			publish(t, bus, news(t, "D-17"))
			synctest.Wait()
			ctx, cancel := context.WithTimeout(t.Context(), time.Second)
			defer cancel()
			if err := r.Stop(ctx); err == nil {
				t.Error("a handler is still working, and Stop = nil")
			}
			close(release)
		})
	})
}
