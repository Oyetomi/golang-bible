package outbox_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"meridian/internal/await"
	"meridian/internal/messaging"
	"meridian/internal/outbox"
)

func TestSeveralCopies(t *testing.T) {
	t.Run("what one copy has in hand, another one leaves alone, and does the rest without waiting", func(t *testing.T) {
		pool, to := newOutbox(t), &broker{}
		first, second, other := opened(t, "D-17"), opened(t, "D-17"), opened(t, "D-22")
		write(t, pool, "D-17", first)

		// Copy 1 takes D-17's first message, and the broker lets it wait for the receipt.
		inHand, answer, done := make(chan struct{}), make(chan struct{}), make(chan error, 1)
		var once sync.Once
		slow := publisher(func(ctx context.Context, m messaging.Message) error {
			once.Do(func() { close(inHand) })
			<-answer
			return to.Publish(ctx, m)
		})
		go func() {
			_, err := newForwarder(pool, slow).Forward(context.Background())
			done <- err
		}()
		finish := sync.OnceValue(func() error { close(answer); return <-done })
		defer finish()
		select {
		case <-inHand:
		case <-time.After(10 * time.Second):
			t.Fatal("one message waits, and in 10 s Forward didn't publish it")
		}

		// In the meantime there are two more, and copy 2 looks.
		write(t, pool, "D-17", second)
		write(t, pool, "D-22", other)
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		ended := make(chan error, 1)
		copy2 := newForwarder(pool, to)
		go func() {
			_, err := copy2.Forward(ctx)
			ended <- err
		}()
		select {
		case err := <-ended:
			if err != nil {
				t.Errorf("while copy 1 was at work, Forward in copy 2 returned the error %v; want none", err)
			}
		case <-ctx.Done():
			t.Error("copy 2 was still waiting for copy 1 after 5 s; it should leave out what copy 1 has in hand")
			_ = finish()
			<-ended
		}
		when := "while copy 1 had D-17's first message in hand and copy 2 looked"
		if !t.Failed() {
			to.want(t, when, "D-22", other)
			if err := to.check("D-17"); err != nil {
				to.mu.Lock()
				got := inWords(to.came["D-17"], []string{first.ID, second.ID})
				to.mu.Unlock()
				t.Errorf("%s: copy 2 sent %s about D-17; want nothing, because the first isn't through yet", when, got)
			}
		}
		if err := finish(); err != nil {
			t.Errorf("Forward in copy 1 returned the error %v; want none", err)
		}
		if !t.Failed() {
			forwardAll(t, copy2)
			to.want(t, "at the end", "D-17", first, second)
		}
	})
	t.Run("while a message is refused, the later ones about the same dispute wait behind it", func(t *testing.T) {
		pool, to := newOutbox(t), &broker{}
		first, second, other := opened(t, "D-17"), opened(t, "D-17"), opened(t, "D-22")
		write(t, pool, "D-17", first, second)
		write(t, pool, "D-22", other)
		var refusals int
		f := newForwarder(pool, publisher(func(ctx context.Context, m messaging.Message) error {
			if m.ID == first.ID && refusals < 3 {
				refusals++
				return errRefused
			}
			return to.Publish(ctx, m)
		}))
		await.NoError(t, 10*time.Second, func() error {
			round(t, f)
			if refusals < 3 {
				return errors.New("Forward didn't try the first message about D-17 again")
			}
			return errors.Join(to.check("D-17", first, second), to.check("D-22", other))
		})
	})
	t.Run("four copies share 200 messages: each arrives once, and in the order of its dispute", func(t *testing.T) {
		pool, to := newOutbox(t), &broker{}
		want := make(map[string][]messaging.Message)
		for range 10 {
			for n := range 20 {
				id := fmt.Sprintf("D-%d", n+1)
				m := opened(t, id)
				write(t, pool, id, m)
				want[id] = append(want[id], m)
			}
		}
		ctx, stop := context.WithCancel(t.Context())
		var copies sync.WaitGroup
		defer copies.Wait()
		defer stop()
		for range 4 {
			copies.Go(func() { newForwarder(pool, to).Run(ctx) })
		}
		await.NoError(t, 30*time.Second, func() error {
			if left := len(waitingIn(t, pool)); left > 0 {
				return fmt.Errorf("%d of 200 messages still wait", left)
			}
			return nil
		})
		var twice, overtaken int
		to.mu.Lock()
		defer to.mu.Unlock()
		for id, messages := range want {
			place := make(map[string]int)
			for i, m := range messages {
				place[m.ID] = i
			}
			seen, latest := make(map[string]bool), -1
			for _, came := range to.came[id] {
				if seen[came] {
					twice++
				} else if place[came] < latest {
					overtaken++
				}
				seen[came], latest = true, max(latest, place[came])
			}
		}
		if twice > 0 || overtaken > 0 {
			t.Errorf("no copy died, and %d messages came more than once, and %d came after a later one about the same dispute; want 0 and 0", twice, overtaken)
		}
	})
}

func TestRun(t *testing.T) {
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	start := func(t *testing.T, o outbox.Options) (*broker, func(about string) messaging.Message, func()) {
		pool, to := newOutbox(t), &broker{}
		o.Log = quiet
		ctx, stop := context.WithCancel(t.Context())
		ended := make(chan struct{})
		go func() { outbox.NewForwarder(pool, to, o).Run(ctx); close(ended) }()
		end := func() {
			stop()
			select {
			case <-ended:
			case <-time.After(15 * time.Second):
				t.Error("15 s after its context ended, Run hasn't returned")
			}
		}
		t.Cleanup(end)
		return to, func(about string) messaging.Message {
			m := opened(t, about)
			write(t, pool, about, m)
			return m
		}, end
	}
	t.Run("the doorbell is enough: a message leaves when Run looks only once an hour", func(t *testing.T) {
		to, write, _ := start(t, outbox.Options{Every: time.Hour})
		for _, about := range []string{"D-17", "D-22", "D-23"} {
			m := write(about)
			await.NoError(t, 10*time.Second, func() error { return to.check(about, m) })
		}
	})
	t.Run("Run returns when its context ends", func(t *testing.T) {
		_, _, end := start(t, outbox.Options{Every: time.Hour})
		end()
	})
	t.Run("what left long ago is forgotten, and what waits stays", func(t *testing.T) {
		pool := newOutbox(t)
		write(t, pool, "D-17", opened(t, "D-17"), opened(t, "D-17"), opened(t, "D-17"))
		if _, err := pool.Exec(t.Context(), `
			UPDATE outbox SET sent_at = CASE position WHEN 1 THEN now() - interval '8 days' WHEN 2 THEN now() END,
				happened_at = now() - interval '9 days'`); err != nil {
			t.Fatal(err)
		}
		gone, err := outbox.Forget(t.Context(), pool, 7*24*time.Hour)
		if gone != 1 || err != nil {
			t.Errorf("one message left 8 days ago, one just now, and one waits; Forget(7 days) removed %d with the error %v; want 1 and none", gone, err)
		}
	})
}
