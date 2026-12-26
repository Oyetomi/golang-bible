package outbox_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/await"
	"meridian/internal/messaging"
	"meridian/internal/outbox"
)

func TestForward(t *testing.T) {
	t.Run("each message leaves once, in the order in which they were written", func(t *testing.T) {
		pool, to := newOutbox(t), &broker{}
		first, second, other := opened(t, "D-17"), opened(t, "D-17"), opened(t, "D-22")
		write(t, pool, "D-17", first, second)
		write(t, pool, "D-22", other)
		f := newForwarder(pool, to)
		forwardAll(t, f)
		to.want(t, "after the messages were forwarded", "D-17", first, second)
		to.want(t, "after the messages were forwarded", "D-22", other)
		forwardAll(t, f)
		to.want(t, "after one more round", "D-17", first, second)
	})
	t.Run("a copy of the program that starts later doesn't send again what has left", func(t *testing.T) {
		pool, to := newOutbox(t), &broker{}
		first := opened(t, "D-17")
		write(t, pool, "D-17", first)
		forwardAll(t, newForwarder(pool, to))
		forwardAll(t, newForwarder(pool, to)) // a new one, which only knows what the table says
		to.want(t, "after a second copy has looked", "D-17", first)
	})
	t.Run("a message leaves also when its change took longer to commit than the next one", func(t *testing.T) {
		pool, to := newOutbox(t), &broker{}
		slow, quick := opened(t, "D-17"), opened(t, "D-22")
		f := newForwarder(pool, to)
		tx, err := pool.Begin(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(context.Background())
		if err := outbox.Write(t.Context(), tx, "D-17", slow); err != nil {
			t.Fatal(err)
		}
		write(t, pool, "D-22", quick) // has the higher position, and commits first
		forwardAll(t, f)
		to.want(t, "while the change of D-17 isn't committed", "D-17")
		to.want(t, "while the change of D-17 isn't committed", "D-22", quick)
		if err := tx.Commit(t.Context()); err != nil {
			t.Fatal(err)
		}
		forwardAll(t, f)
		to.want(t, "after the change of D-17 has committed too", "D-17", slow)
	})
	t.Run("a message without a receipt stays, and is tried again", func(t *testing.T) {
		pool, to := newOutbox(t), &broker{}
		first := opened(t, "D-17")
		write(t, pool, "D-17", first)
		f := newForwarder(pool, to)
		to.refuse("D-17")
		round(t, f)
		if waiting := waitingIn(t, pool); len(waiting) != 1 {
			t.Fatalf("the broker refused the message, and %d messages are still marked as waiting; want 1", len(waiting))
		}
		var refused int
		var why string
		if err := pool.QueryRow(t.Context(), `SELECT refused, coalesce(last_error, '') FROM outbox`).Scan(&refused, &why); err != nil {
			t.Fatal(err)
		}
		if refused != 1 || !strings.Contains(why, errRefused.Error()) {
			t.Errorf("after one refusal the row has refused = %d and last_error = %q; want 1 and the broker's error", refused, why)
		}
		to.accept("D-17")
		await.NoError(t, 10*time.Second, func() error { // it has a short pause to wait for
			round(t, f)
			return to.check("D-17", first)
		})
	})
	t.Run("one message that is refused doesn't stop the others", func(t *testing.T) {
		pool, to := newOutbox(t), &broker{}
		write(t, pool, "D-17", opened(t, "D-17"))
		other := opened(t, "D-22")
		write(t, pool, "D-22", other)
		to.refuse("D-17")
		round(t, newForwarder(pool, to))
		to.want(t, "after a round in which D-17 was refused", "D-22", other)
	})
	t.Run("when the program dies before there is a receipt, the message still leaves", func(t *testing.T) {
		pool, to := newOutbox(t), &broker{}
		first := opened(t, "D-17")
		write(t, pool, "D-17", first)
		// The forwarder is at work in a transaction, and its connection ends there.
		dying := publisher(func(ctx context.Context, m messaging.Message) error {
			_, err := pool.Exec(ctx, `SELECT pg_terminate_backend(pid) FROM pg_stat_activity
				WHERE datname = current_database() AND pid <> pg_backend_pid() AND state = 'idle in transaction'`)
			return errors.Join(errRefused, err)
		})
		_, _ = newForwarder(pool, dying).Forward(t.Context()) // whatever it says, nobody is there to hear it
		await.NoError(t, 10*time.Second, func() error {
			round(t, newForwarder(pool, to))
			return to.check("D-17", first)
		})
	})
}

var errRefused = errors.New("the broker says no")

type publisher func(ctx context.Context, m messaging.Message) error

func (p publisher) Publish(ctx context.Context, m messaging.Message) error { return p(ctx, m) }

// broker takes messages, and remembers what came about each dispute.
type broker struct {
	mu      sync.Mutex
	came    map[string][]string // the ids of the messages, by dispute
	refuses map[string]bool
}

func (b *broker) Publish(_ context.Context, m messaging.Message) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	about := disputeIn(m)
	if b.refuses[about] {
		return errRefused
	}
	if b.came == nil {
		b.came = make(map[string][]string)
	}
	b.came[about] = append(b.came[about], m.ID)
	return nil
}

func (b *broker) refuse(about string) { b.set(about, true) }
func (b *broker) accept(about string) { b.set(about, false) }

func (b *broker) set(about string, refuse bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.refuses == nil {
		b.refuses = make(map[string]bool)
	}
	b.refuses[about] = refuse
}

// check says what is wrong when other messages about a dispute came than these.
func (b *broker) check(about string, want ...messaging.Message) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	var ids []string
	for _, m := range want {
		ids = append(ids, m.ID)
	}
	if came := b.came[about]; !slices.Equal(came, ids) {
		return fmt.Errorf("about %s the broker got %s; want %s", about, inWords(came, ids), inWords(ids, ids))
	}
	return nil
}

func (b *broker) want(t *testing.T, when, about string, want ...messaging.Message) {
	t.Helper()
	if err := b.check(about, want...); err != nil {
		t.Errorf("%s: %v", when, err)
	}
}

// inWords calls the messages first, second and so on: that's easier to read than ids.
func inWords(ids, order []string) string {
	if len(ids) == 0 {
		return "nothing"
	}
	names := []string{"the first", "the second", "the third"}
	var words []string
	for _, id := range ids {
		if i := slices.Index(order, id); i >= 0 && i < len(names) {
			words = append(words, names[i])
		} else {
			words = append(words, "an unexpected one")
		}
	}
	return strings.Join(words, ", then ")
}

func newForwarder(pool *pgxpool.Pool, to messaging.Publisher) *outbox.Forwarder {
	return outbox.NewForwarder(pool, to, outbox.Options{RetryAfter: time.Millisecond, Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
}

// round lets f do one round, and returns how many messages have left.
func round(t *testing.T, f *outbox.Forwarder) int {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	left, err := f.Forward(ctx)
	if err != nil {
		t.Fatalf("Forward returned the error %v; want none", err)
	}
	return left
}

// forwardAll lets f do rounds until nothing leaves any more.
func forwardAll(t *testing.T, f *outbox.Forwarder) {
	t.Helper()
	for range 100 {
		if round(t, f) == 0 {
			return
		}
	}
	t.Fatal("after 100 rounds Forward still returns that messages have left, and only a few were written")
}

// disputeIn returns the dispute that m is about.
func disputeIn(m messaging.Message) string {
	var data struct {
		DisputeID string `json:"dispute_id"`
	}
	if err := json.Unmarshal(m.Data, &data); err != nil {
		return "a message that nobody can read: " + err.Error()
	}
	return data.DisputeID
}
