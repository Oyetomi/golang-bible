package outbox_test

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/await"
	"meridian/internal/outbox"
)

func TestAgain(t *testing.T) {
	again := func(t *testing.T, pool *pgxpool.Pool, since time.Time, want int64) {
		t.Helper()
		n, err := outbox.Again(t.Context(), pool, since)
		if err != nil {
			t.Fatalf("Again returned the error %v; want none", err)
		}
		if n != want {
			t.Errorf("Again returned %d; want %d, the number of messages that leave once more", n, want)
		}
	}
	// moment is the database's time: it writes down when a message left.
	moment := func(t *testing.T, pool *pgxpool.Pool) (now time.Time) {
		t.Helper()
		if err := pool.QueryRow(t.Context(), `SELECT clock_timestamp()`).Scan(&now); err != nil {
			t.Fatal(err)
		}
		return now
	}

	t.Run("a message that left since then leaves once more, with the same id", func(t *testing.T) {
		pool, old, empty := newOutbox(t), &broker{}, &broker{}
		since, first := moment(t, pool), opened(t, "D-17")
		write(t, pool, "D-17", first)
		forwardAll(t, newForwarder(pool, old))
		again(t, pool, since, 1)
		forwardAll(t, newForwarder(pool, empty))
		empty.want(t, "after Again", "D-17", first)
	})
	t.Run("one that left before then stays where it is", func(t *testing.T) {
		pool, old, empty := newOutbox(t), &broker{}, &broker{}
		first, second := opened(t, "D-17"), opened(t, "D-17")
		write(t, pool, "D-17", first)
		forwardAll(t, newForwarder(pool, old))
		since := moment(t, pool)
		write(t, pool, "D-17", second)
		forwardAll(t, newForwarder(pool, old))
		again(t, pool, since, 1)
		forwardAll(t, newForwarder(pool, empty))
		if err := empty.check("D-17", second); err != nil {
			t.Errorf("only the second left since then, and %v", err)
		}
	})
	t.Run("they leave in the old order, before one that still waits", func(t *testing.T) {
		pool, old, empty := newOutbox(t), &broker{}, &broker{}
		since := moment(t, pool)
		first, second, third := opened(t, "D-17"), opened(t, "D-17"), opened(t, "D-17")
		write(t, pool, "D-17", first, second)
		forwardAll(t, newForwarder(pool, old))
		write(t, pool, "D-17", third) // the broker's disk is gone by now
		again(t, pool, since, 2)
		forwardAll(t, newForwarder(pool, empty))
		empty.want(t, "after Again", "D-17", first, second, third)
	})
	t.Run("a forwarder that sleeps wakes up", func(t *testing.T) {
		pool, to := newOutbox(t), &broker{}
		since, first := moment(t, pool), opened(t, "D-17")
		write(t, pool, "D-17", first)
		ctx, stop := context.WithCancel(t.Context())
		ended := make(chan struct{})
		go func() {
			defer close(ended)
			outbox.NewForwarder(pool, to, outbox.Options{Every: time.Hour, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}).Run(ctx)
		}()
		defer func() { stop(); <-ended }()
		await.NoError(t, 10*time.Second, func() error { return to.check("D-17", first) })
		again(t, pool, since, 1)
		await.NoError(t, 10*time.Second, func() error { return to.check("D-17", first, first) })
	})
}
