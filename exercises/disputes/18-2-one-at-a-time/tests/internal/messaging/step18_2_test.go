package messaging_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"meridian/internal/messaging"
	"meridian/internal/messaging/contracts"
	"meridian/internal/messaging/natstest"
)

// story publishes count events about a dispute, one after the other. The ID of each says
// which one it is: "D-17/1", "D-17/2".
func story(t *testing.T, b *messaging.Broker, disputeID string, count int) {
	t.Helper()
	for i := range count {
		m := news(t, disputeID)
		m.ID = fmt.Sprintf("%s/%d", disputeID, i+1)
		publish(t, b, m)
	}
}

// inOrder starts a listener to opened that needs its messages in order.
func inOrder(t *testing.T, b *messaging.Broker, handle messaging.Handler) {
	t.Helper()
	if err := b.SubscribeInOrder(t.Context(), "history", []string{opened}, handle); err != nil {
		t.Fatalf("SubscribeInOrder: %v", err)
	}
}

// about returns those of the IDs that belong to a dispute, in a line.
func about(ids []string, disputeID string) string {
	var own []string
	for _, id := range ids {
		if strings.HasPrefix(id, disputeID+"/") {
			own = append(own, id)
		}
	}
	return strings.Join(own, " ")
}

func TestInOrder(t *testing.T) {
	t.Run("an event that fails once isn't overtaken by the next one about the same dispute", func(t *testing.T) {
		b := connect(t, natstest.Start(t).URL, patient(15))
		defer b.Close()
		story(t, b, "D-17", 3)
		var done diary
		var once sync.Once
		inOrder(t, b, func(ctx context.Context, m messaging.Message) (err error) {
			once.Do(func() { err = errors.New("the database is busy") })
			if err != nil {
				return err
			}
			return done.handle(ctx, m)
		})
		eventually(t, "all 3 events are finished", func() bool { return len(done.got()) >= 3 })
		if got, want := about(done.got(), "D-17"), "D-17/1 D-17/2 D-17/3"; got != want {
			t.Errorf("the first event failed once. They were finished in the order\n     %s\nwant %s", got, want)
		}
	})

	t.Run("two copies of the program never work on the same dispute at the same moment", func(t *testing.T) {
		srv := natstest.Start(t)
		b := connect(t, srv.URL, quick)
		defer b.Close()
		const each = 20
		for _, id := range []string{"D-17", "D-18", "D-22"} {
			story(t, b, id, each)
		}
		var done diary
		var mu sync.Mutex
		var together []string
		working := map[string]string{} // the event of each dispute that somebody works on
		handle := func(ctx context.Context, m messaging.Message) error {
			mu.Lock()
			if other := working[m.About]; other != "" {
				together = append(together, m.ID+" began before "+other+" was finished")
			}
			working[m.About] = m.ID
			mu.Unlock()
			time.Sleep(time.Millisecond) // the work
			_ = done.handle(ctx, m)
			mu.Lock()
			working[m.About] = ""
			mu.Unlock()
			return nil
		}
		for range 2 {
			one := connect(t, srv.URL, quick)
			defer one.Close()
			inOrder(t, one, handle)
		}
		eventually(t, "all 60 events are finished", func() bool { return len(done.got()) >= 3*each })
		mu.Lock()
		defer mu.Unlock()
		if len(together) > 0 {
			t.Errorf("this happened %d times, for example: %s", len(together), together[0])
		}
		for _, id := range []string{"D-17", "D-18", "D-22"} {
			var want []string
			for i := range each {
				want = append(want, fmt.Sprintf("%s/%d", id, i+1))
			}
			if got := about(done.got(), id); got != strings.Join(want, " ") {
				t.Errorf("the events about %s were finished in the order\n     %s\nwant them as they were published", id, got)
			}
		}
	})

	t.Run("a dispute in another line doesn't wait", func(t *testing.T) {
		b := connect(t, natstest.Start(t).URL, quick)
		defer b.Close()
		story(t, b, "D-17", 1) // line 2
		story(t, b, "D-22", 1) // line 6
		var done diary
		other := make(chan struct{})
		inOrder(t, b, func(ctx context.Context, m messaging.Message) error {
			if m.About == "D-17" {
				select { // D-17 takes as long as D-22 does
				case <-other:
				case <-time.After(limit / 2):
					t.Errorf("somebody works on D-17, and nobody has begun with D-22 in %v", limit/2)
				}
				return done.handle(ctx, m)
			}
			close(other)
			return done.handle(ctx, m)
		})
		eventually(t, "both are finished", func() bool { return len(done.got()) == 2 })
	})

	t.Run("when a copy dies, another one goes on with the event that it had in hand", func(t *testing.T) {
		srv := natstest.Start(t)
		// The broker waits only a second for an answer, and not 30.
		impatient := messaging.Options{AckWait: time.Second, Log: silent}
		dying, healthy := connect(t, srv.URL, impatient), connect(t, srv.URL, impatient)
		story(t, dying, "D-17", 3)
		has, end := make(chan struct{}), make(chan struct{})
		defer func() {
			healthy.Close()
			close(end)
			dying.Close()
		}()
		var once sync.Once
		inOrder(t, dying, func(context.Context, messaging.Message) error {
			once.Do(func() { close(has) })
			<-end // it never answers
			return errors.New("dead")
		})
		<-has
		var done diary
		inOrder(t, healthy, done.handle)
		// On a slow computer an answer can take more than a second, and then an event comes
		// twice in a row. That's all right.
		different := func() []string { return slices.Compact(done.got()) }
		eventually(t, "the other copy has finished all 3 events", func() bool { return len(different()) >= 3 })
		if got, want := about(different(), "D-17"), "D-17/1 D-17/2 D-17/3"; got != want {
			t.Errorf("the other copy finished\n     %s\nwant %s", got, want)
		}
	})

	t.Run("letters that were sent back arrive, and so does what is about nothing in particular", func(t *testing.T) {
		b := connect(t, natstest.Start(t).URL, patient(15))
		defer b.Close()
		about := messaging.EventSubject(note{})
		var got pile[string]
		fixed := make(chan struct{})
		if err := b.SubscribeInOrder(t.Context(), "history", []string{opened, about}, func(ctx context.Context, m messaging.Message) error {
			select {
			case <-fixed:
			default:
				if m.Subject == opened {
					return messaging.Permanent(errNobody)
				}
			}
			return got.add(ctx, m.Subject)
		}); err != nil {
			t.Fatal(err)
		}
		m, err := messaging.NewEvent(t.Context(), note{"hello"}, time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC))
		if err != nil {
			t.Fatal(err)
		}
		publish(t, b, m)
		publish(t, b, news(t, "D-17"))
		eventually(t, "the note has arrived", func() bool { return len(got.got()) == 1 })
		eventually(t, "D-17 is put aside", func() bool { return len(letters(t, b)) == 1 })
		close(fixed)
		if err := b.SendBack(t.Context(), letters(t, b)[0].Number); err != nil {
			t.Fatal(err)
		}
		eventually(t, "the letter about D-17 has arrived", func() bool { return len(got.got()) == 2 })
	})
}

func TestListenInOrder(t *testing.T) {
	t.Run("a router's listener can have its messages in order", func(t *testing.T) {
		b := connect(t, natstest.Start(t).URL, patient(15))
		var amounts pile[int64]
		var once sync.Once
		r := messaging.NewRouter(b, silent)
		r.ListenInOrder("history", messaging.On(func(ctx context.Context, e contracts.DisputeOpened) (err error) {
			once.Do(func() { err = fmt.Errorf("no answer: %w", context.DeadlineExceeded) })
			if err != nil {
				return err
			}
			return amounts.add(ctx, e.AmountCents)
		}))
		start(t, r)
		defer stop(t, r)
		for _, cents := range []int64{4250, 1999, 100} {
			m, err := messaging.NewEvent(t.Context(), contracts.DisputeOpened{DisputeID: "D-17", AmountCents: cents}, time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC))
			if err != nil {
				t.Fatal(err)
			}
			publish(t, b, m)
		}
		eventually(t, "all 3 are finished", func() bool { return len(amounts.got()) == 3 })
		if got := fmt.Sprint(amounts.got()); got != "[4250 1999 100]" {
			t.Errorf("the amounts came in the order %s, want [4250 1999 100]", got)
		}
	})
	t.Run("a carrier that promises no order is refused", func(t *testing.T) {
		r := messaging.NewRouter(new(desk), silent)
		r.ListenInOrder("history", messaging.On(func(context.Context, contracts.DisputeOpened) error { return nil }))
		if err := r.Start(t.Context()); err == nil {
			t.Error("Start = nil, and history would get its messages in any order")
		}
	})
}
