package board_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"meridian/internal/await"
	"meridian/internal/board"
	"meridian/internal/messaging"
	"meridian/internal/messaging/natstest"
)

// at returns a done that says these numbers.
func at(numbers map[int]uint64) func(context.Context, int) (uint64, error) {
	return func(_ context.Context, edition int) (uint64, error) {
		n, ok := numbers[edition]
		if !ok {
			return 0, fmt.Errorf("nobody follows the news for edition %d", edition)
		}
		return n, nil
	}
}

func shown(t *testing.T, b *board.Board, want int, why string) {
	t.Helper()
	if got, err := b.Shown(t.Context()); err != nil || got != want {
		t.Errorf("%s, and edition %d is shown, err=%v; want %d", why, got, err, want)
	}
}

func TestSwitch(t *testing.T) {
	t.Run("the first edition", func(t *testing.T) {
		b, _ := newBoard(t)
		if err := b.Switch(t.Context(), 1, at(map[int]uint64{1: 0})); err != nil {
			t.Fatalf("there's no edition yet, and Switch returns %v; want none", err)
		}
		shown(t, b, 1, "the first one is there")
	})
	t.Run("not before it's as far", func(t *testing.T) {
		b, pool := newBoard(t)
		show(t, pool, 1)
		if err := b.Switch(t.Context(), 2, at(map[int]uint64{1: 900, 2: 899})); !errors.Is(err, board.ErrNotReady) {
			t.Errorf("edition 1 is at 900 and edition 2 at 899, and Switch returns %v; want ErrNotReady", err)
		}
		shown(t, b, 1, "edition 2 wasn't ready")
		if err := b.Switch(t.Context(), 2, at(map[int]uint64{1: 900, 2: 900})); err != nil {
			t.Errorf("both are at 900, and Switch returns %v; want none", err)
		}
		shown(t, b, 2, "edition 2 was ready")
		if err := b.Switch(t.Context(), 2, at(nil)); err != nil {
			t.Errorf("edition 2 is shown already, and Switch returns %v; want none", err)
		}
	})
	t.Run("and back", func(t *testing.T) {
		b, pool := newBoard(t)
		show(t, pool, 2)
		if err := b.Switch(t.Context(), 1, at(map[int]uint64{1: 950, 2: 950})); err != nil {
			t.Errorf("edition 1 still follows the news, and Switch back returns %v; want none", err)
		}
		shown(t, b, 1, "we went back")
	})
	t.Run("nobody knows how far it is", func(t *testing.T) {
		b, pool := newBoard(t)
		show(t, pool, 1)
		if err := b.Switch(t.Context(), 2, at(map[int]uint64{1: 900})); err == nil {
			t.Error("nobody could say how far edition 2 is, and Switch returns no error")
		}
		if err := b.Switch(t.Context(), 2, at(map[int]uint64{2: 900})); err == nil {
			t.Error("nobody could say how far edition 1 is, and Switch returns no error")
		}
		shown(t, b, 1, "nobody could say how far they are")
	})
	t.Run("the news doesn't stop while it asks", func(t *testing.T) {
		b, pool := newBoard(t)
		show(t, pool, 1)
		// With each question, both have come ten numbers further. Edition 2 is five behind.
		var questions uint64
		moving := func(_ context.Context, edition int) (uint64, error) {
			questions++
			return map[int]uint64{1: 105, 2: 100}[edition] + 10*questions, nil
		}
		if err := b.Switch(t.Context(), 2, moving); !errors.Is(err, board.ErrNotReady) {
			t.Errorf("edition 2 is always five behind, and Switch returns %v; want ErrNotReady. Which one do you ask first?", err)
		}
		shown(t, b, 1, "edition 2 is always five behind")
	})
}

// A tick is an event that only counts.
type tick struct{ N int64 }

func (tick) EventName() string { return "test.tick" }
func (tick) About() string     { return "D-17" }

// A whole change of editions, with a real broker, while news comes in and somebody reads.
func TestNobodyGoesBackInTime(t *testing.T) {
	b, pool := newBoard(t)
	broker, err := messaging.Connect(t.Context(), natstest.Start(t).URL, messaging.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer broker.Close()
	const total = 400
	follow := func(edition int, slow time.Duration) {
		t.Helper()
		err := broker.Subscribe(t.Context(), board.Listener(edition), []string{messaging.EventSubject(tick{})}, messaging.HandleEvent(func(ctx context.Context, e tick) error {
			time.Sleep(slow)
			return b.StatusChanged(ctx, edition, board.Status{Dispute: "D-17", Name: "tick", At: monday, Version: e.N})
		}))
		if err != nil {
			t.Fatal(err)
		}
	}
	tell := func(from, to int64) {
		for n := from; n <= to; n++ {
			m, err := messaging.NewEvent(t.Context(), tick{n}, monday)
			if err == nil {
				err = broker.Publish(t.Context(), m)
			}
			if err != nil {
				t.Error(err)
				return
			}
		}
	}
	tell(1, total/2)
	follow(1, 0)
	await.NoError(t, 30*time.Second, func() error {
		var v int64
		err := pool.QueryRow(t.Context(), `SELECT coalesce(max(version), 0) FROM board WHERE edition = 1`).Scan(&v)
		if err == nil && v < total/2 {
			err = fmt.Errorf("edition 1 has read %d of the first %d events", v, total/2)
		}
		return err
	})
	show(t, pool, 1)

	// Somebody looks at the board all the time, and notes whenever a version gets lower.
	var stop atomic.Bool
	var worst string
	var reader sync.WaitGroup
	reader.Go(func() {
		last := int64(0)
		for !stop.Load() {
			var edition int
			var v int64
			if err := pool.QueryRow(context.Background(), `
				SELECT edition, coalesce((SELECT version FROM board WHERE edition = s.edition), 0) FROM board_shown s`).Scan(&edition, &v); err != nil {
				return
			}
			if v < last && worst == "" {
				worst = fmt.Sprintf("edition %d shows version %d, and before that there was version %d", edition, v, last)
			}
			last = max(last, v)
		}
	})
	var writer sync.WaitGroup
	writer.Go(func() { tell(total/2+1, total) })
	follow(2, time.Millisecond) // it begins at the first event, and needs some time
	done := func(ctx context.Context, edition int) (uint64, error) {
		return broker.Done(ctx, board.Listener(edition))
	}
	await.NoError(t, 30*time.Second, func() error { return b.Switch(t.Context(), 2, done) })
	writer.Wait()
	time.Sleep(20 * time.Millisecond) // the reader looks some more
	stop.Store(true)
	reader.Wait()
	if worst != "" {
		t.Error("somebody who looked at the board all the time went back in time: ", worst)
	}
}
