package messaging_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"meridian/internal/messaging"
	"meridian/internal/messaging/contracts"
)

// These tests run in a bubble of package synctest. Wait returns when every
// goroutine in the bubble is stuck, so a test knows that nothing more will happen.
// It never has to guess how long that takes.

var (
	opened = messaging.EventSubject(contracts.DisputeOpened{})
	sent   = messaging.EventSubject(contracts.EvidenceSent{})
)

// news returns the event that a dispute was opened.
func news(t *testing.T, disputeID string) messaging.Message {
	t.Helper()
	at := time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC)
	m, err := messaging.NewEvent(t.Context(), contracts.DisputeOpened{DisputeID: disputeID, MerchantID: "M-4", AmountCents: 4250, Currency: "USD"}, at)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// A diary writes down which messages a listener was given.
type diary struct {
	mu  sync.Mutex
	ids []string
}

func (d *diary) handle(_ context.Context, m messaging.Message) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.ids = append(d.ids, m.ID)
	return nil
}

func (d *diary) got() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.ids)
}

func listen(t *testing.T, s messaging.Subscriber, name, subject string, handle messaging.Handler) {
	t.Helper()
	if err := s.Subscribe(t.Context(), name, []string{subject}, handle); err != nil {
		t.Fatalf("Subscribe(%q): %v", name, err)
	}
}

func TestBus(t *testing.T) {
	t.Run("publishing doesn't wait for a slow listener", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			bus := messaging.NewBus(10)
			release := make(chan struct{})
			listen(t, bus, "notify", opened, func(context.Context, messaging.Message) error { <-release; return nil })
			m, returned := news(t, "D-17"), make(chan error, 1)
			go func() { returned <- bus.Publish(t.Context(), m) }()
			synctest.Wait()
			select {
			case err := <-returned:
				if err != nil {
					t.Errorf("Publish = %v, want nil", err)
				}
			default:
				t.Error("Publish hasn't returned, because notify is still busy with the message")
			}
			close(release)
			bus.Close()
		})
	})

	t.Run("a slow listener doesn't keep the news from the others", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			bus := messaging.NewBus(10)
			release := make(chan struct{})
			var ledger diary
			listen(t, bus, "notify", opened, func(context.Context, messaging.Message) error { <-release; return nil })
			listen(t, bus, "ledger", opened, ledger.handle)
			m := news(t, "D-17")
			go bus.Publish(t.Context(), m)
			synctest.Wait()
			if got := ledger.got(); len(got) != 1 {
				t.Errorf("while notify is busy, ledger was given %d messages, want 1", len(got))
			}
			close(release)
			synctest.Wait()
			bus.Close()
		})
	})

	t.Run("a failing listener doesn't keep the news from the others", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			bus := messaging.NewBus(10)
			var ledger diary
			listen(t, bus, "notify", opened, func(context.Context, messaging.Message) error { return errors.New("the mail server is down") })
			listen(t, bus, "ledger", opened, ledger.handle)
			if err := bus.Publish(t.Context(), news(t, "D-17")); err != nil {
				t.Errorf("Publish = %v, want nil: the dispute is open, whatever notify does", err)
			}
			synctest.Wait()
			if got := ledger.got(); len(got) != 1 {
				t.Errorf("after notify failed, ledger was given %d messages, want 1", len(got))
			}
			bus.Close()
		})
	})

	t.Run("a listener gets its messages in the order they were published, and no others", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			bus := messaging.NewBus(100)
			var notify, network diary
			listen(t, bus, "notify", opened, notify.handle)
			listen(t, bus, "network", sent, network.handle)
			var want []string
			for range 100 {
				m := news(t, "D-17")
				want = append(want, m.ID)
				if err := bus.Publish(t.Context(), m); err != nil {
					t.Fatalf("Publish = %v, want nil: the queue has room for 100", err)
				}
			}
			synctest.Wait()
			if got := notify.got(); !slices.Equal(got, want) {
				t.Errorf("notify was given %d messages, or not in order; want the 100 that were published, in order", len(got))
			}
			if got := network.got(); len(got) != 0 {
				t.Errorf("network was given %d messages about opened disputes; it only listens to %s", len(got), sent)
			}
			bus.Close()
		})
	})

	t.Run("a full queue is an error that names who missed the message", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			bus := messaging.NewBus(2)
			release := make(chan struct{})
			var ledger diary
			listen(t, bus, "notify", opened, func(context.Context, messaging.Message) error { <-release; return nil })
			listen(t, bus, "ledger", opened, ledger.handle)
			// Notify takes the first message and is stuck with it. Two more fit in its queue.
			messages, errs := []messaging.Message{news(t, "D-1"), news(t, "D-2"), news(t, "D-3"), news(t, "D-4")}, make(chan error, 4)
			go func() {
				for _, m := range messages {
					errs <- bus.Publish(t.Context(), m)
					time.Sleep(time.Second) // costs nothing in the bubble, and lets the listeners work
				}
				close(errs)
			}()
			time.Sleep(10 * time.Second)
			if len(errs) != 4 {
				t.Errorf("%d of 4 calls of Publish have returned; none of them may wait for notify", len(errs))
				close(release)
				for range errs { // until the last Publish has returned
				}
				return
			}
			for i := range 3 {
				if err := <-errs; err != nil {
					t.Errorf("message %d: Publish = %v, want nil: there was room", i+1, err)
				}
			}
			err := <-errs
			if !errors.Is(err, messaging.ErrFull) {
				t.Errorf("message 4: Publish = %v, want an error that wraps ErrFull", err)
			} else if !strings.Contains(err.Error(), "notify") || strings.Contains(err.Error(), "ledger") {
				t.Errorf("message 4: the error is %q; it must name notify, who missed the message, and nobody else", err)
			}
			if got := ledger.got(); len(got) != 4 {
				t.Errorf("ledger had room all the time and was given %d messages, want 4", len(got))
			}
			close(release)
			bus.Close()
		})
	})

	t.Run("close waits for the work, and for what that work publishes", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			bus := messaging.NewBus(10)
			var network diary
			listen(t, bus, "desk", opened, func(ctx context.Context, m messaging.Message) error {
				time.Sleep(time.Minute) // a minute passes at once in the bubble
				next, err := messaging.NewEvent(ctx, contracts.EvidenceSent{DisputeID: "D-17", MerchantID: "M-4"}, time.Now())
				if err != nil {
					return err
				}
				return bus.Publish(ctx, next)
			})
			listen(t, bus, "network", sent, func(ctx context.Context, m messaging.Message) error {
				time.Sleep(time.Minute)
				return network.handle(ctx, m)
			})
			for _, id := range []string{"D-1", "D-2", "D-3"} {
				if err := bus.Publish(t.Context(), news(t, id)); err != nil {
					t.Errorf("Publish = %v, want nil", err)
				}
			}
			bus.Close()
			if got := network.got(); len(got) != 3 {
				t.Errorf("when Close returned, network had handled %d messages, want 3", len(got))
			}
		})
	})
}
