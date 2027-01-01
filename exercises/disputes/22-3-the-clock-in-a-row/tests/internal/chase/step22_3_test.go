package chase_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/chase"
	"meridian/internal/inbox"
	"meridian/internal/pgtest"
)

// Monday, 8 March 2027, 9:00. That's when Acme's time for D-17 is over.
var due = time.Date(2027, time.March, 8, 9, 0, 0, 0, time.UTC)

func TestWakeNext(t *testing.T) {
	t.Run("a chase whose time has come gets its order, and isn't woken again", func(t *testing.T) {
		pool := newChases(t)
		keep(t, pool, "D-17", chase.Reminded, due)
		keeper := chase.NewKeeper(pool, write)
		wakes(t, keeper, due.Add(-time.Second), false, "one second before the end of D-17")
		wakes(t, keeper, due, true, "at the end of D-17")
		wakes(t, keeper, due, false, "directly after that")
		wantOrders(t, pool, "at the end of D-17", "D-17 expire")
		wantState(t, pool, "D-17", chase.Closing)
	})
	t.Run("whoever has waited longest is first", func(t *testing.T) {
		pool := newChases(t)
		for i, id := range []string{"D-3", "D-1", "D-2"} {
			keep(t, pool, id, chase.Reminded, due.Add(-time.Duration(i)*time.Hour))
		}
		keeper := chase.NewKeeper(pool, write)
		for range 3 {
			wakes(t, keeper, due, true, "with three chases that are due")
		}
		wantOrders(t, pool, "D-2 was due at 7:00, D-1 at 8:00 and D-3 at 9:00", "D-2 expire", "D-1 expire", "D-3 expire")
	})
	t.Run("when the order can't be given, the chase stays as it was", func(t *testing.T) {
		pool := newChases(t)
		keep(t, pool, "D-17", chase.Reminded, due)
		full := errors.New("the outbox is full")
		_, err := chase.NewKeeper(pool, func(ctx context.Context, tx pgx.Tx, c chase.Chase, o chase.Order) error {
			return errors.Join(write(ctx, tx, c, o), full)
		}).WakeNext(t.Context(), due)
		if !errors.Is(err, full) || !strings.Contains(fmt.Sprint(err), "D-17") {
			t.Errorf("giving the order for D-17 failed with %q, and WakeNext returned the error %v; want one that has both in it", full, err)
		}
		wantOrders(t, pool, "after an order that failed halfway")
		wantState(t, pool, "D-17", chase.Reminded)
	})
	t.Run("one that can't be woken doesn't hold up the others", func(t *testing.T) {
		pool := newChases(t)
		keep(t, pool, "D-1", chase.Reminded, due.Add(-time.Hour)) // the first in the line
		keep(t, pool, "D-2", chase.Reminded, due)
		keep(t, pool, "D-3", chase.Reminded, due)
		keeper := chase.NewKeeper(pool, except("D-1"))
		for range 3 {
			_, _ = keeper.WakeNext(t.Context(), due)
		}
		wantOrders(t, pool, "D-1 is the first in the line and can't be woken, and WakeNext was called three times", "D-2 expire", "D-3 expire")
	})
	t.Run("one that can't be woken is tried again, after longer and longer pauses", func(t *testing.T) {
		pool := newChases(t)
		keep(t, pool, "D-1", chase.Reminded, due)
		keeper := chase.NewKeeper(pool, except("D-1"))
		var pauses []time.Duration
		for now, last := due, due; len(pauses) < 8; {
			if _, err := keeper.WakeNext(t.Context(), now); err == nil {
				t.Fatalf("D-1 can't be woken, and WakeNext returned no error")
			}
			next := wakeAt(t, pool, "D-1")
			pauses, now, last = append(pauses, next.Sub(last)), next, next
		}
		if pauses[0] < time.Second || pauses[0] > 5*time.Minute {
			t.Errorf("after the first failure, D-1 waits for %v; want a short pause, such as a minute", pauses[0])
		}
		for i, p := range pauses {
			if i > 0 && p < pauses[i-1] || p > 24*time.Hour {
				t.Errorf("D-1 waits for %v between its tries; want pauses that get longer, and none above a day", pauses)
				break
			}
		}
		if pauses[4] <= pauses[0] {
			t.Errorf("after five failures D-1 waits as long as after one: %v", pauses)
		}
		for range 5 { // whoever repairs it doesn't want to wait for long
			if found, err := chase.NewKeeper(pool, write).WakeNext(t.Context(), wakeAt(t, pool, "D-1")); found && err == nil {
				break
			}
		}
		wantOrders(t, pool, "after the cause was repaired", "D-1 expire")
	})
	t.Run("two copies of the program never wake the same chase, and don't wait for each other", func(t *testing.T) {
		pool := newChases(t)
		keep(t, pool, "D-1", chase.Reminded, due)
		keep(t, pool, "D-2", chase.Reminded, due)
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		// The first copy stands in the middle of its work until the second one is ready.
		begun, ready := make(chan struct{}), make(chan struct{})
		slow := chase.NewKeeper(pool, func(_ context.Context, tx pgx.Tx, c chase.Chase, o chase.Order) error {
			close(begun)
			select {
			case <-ready:
			case <-ctx.Done():
			}
			return write(ctx, tx, c, o)
		})
		first := make(chan error, 1)
		go func() { _, err := slow.WakeNext(ctx, due); first <- err }()
		select {
		case <-begun:
		case err := <-first:
			t.Fatalf("the first copy gave no order, and returned the error %v", err)
		}
		quick := chase.NewKeeper(pool, write)
		impatient, stop := context.WithTimeout(ctx, 20*time.Second)
		defer stop()
		for range 2 { // the second time there's nothing left for it
			if _, err := quick.WakeNext(impatient, due); err != nil {
				t.Errorf("while the first copy was working, the second one got the error %v; want none, and another chase", err)
			}
		}
		close(ready)
		if err := <-first; err != nil {
			t.Errorf("the first copy got the error %v; want none", err)
		}
		wantOnce(t, pool, "D-1 expire", "D-2 expire")
	})
}

// newChases returns a database with the tables, and one for the orders. In the finished
// program the orders go into the outbox.
func newChases(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := pgtest.Pool(t)
	if err := errors.Join(chase.Migrate(t.Context(), pool), inbox.Migrate(t.Context(), pool)); err != nil {
		t.Fatal(err)
	}
	exec(t, pool, `CREATE TABLE orders (position bigint GENERATED ALWAYS AS IDENTITY, said text NOT NULL)`)
	return pool
}

// keep writes a chase into the table the way the program does.
func keep(t *testing.T, pool *pgxpool.Pool, dispute string, state chase.State, due time.Time) {
	t.Helper()
	exec(t, pool, `
		INSERT INTO chases (dispute, round, merchant, due_at, answer_by, state, since, wake_at)
		VALUES ($1, 1, 'M-4', $2::timestamptz, $2::timestamptz + interval '3 days', $3, $2::timestamptz - interval '2 days', $2::timestamptz)`, dispute, due, state)
}

// write is a Give that notes the order in the transaction it gets.
func write(ctx context.Context, tx pgx.Tx, c chase.Chase, o chase.Order) error {
	_, err := tx.Exec(ctx, `INSERT INTO orders (said) VALUES ($1)`, c.Dispute+" "+string(o))
	return err
}

// except is a Give that can't do anything for one dispute.
func except(broken string) chase.Give {
	return func(ctx context.Context, tx pgx.Tx, c chase.Chase, o chase.Order) error {
		if c.Dispute == broken {
			return errors.New("nobody can write this order")
		}
		return write(ctx, tx, c, o)
	}
}

func wakes(t *testing.T, k *chase.Keeper, now time.Time, want bool, when string) {
	t.Helper()
	if found, err := k.WakeNext(t.Context(), now); found != want || err != nil {
		t.Errorf("%s: WakeNext reported %v with the error %v; want %v and none", when, found, err, want)
	}
}

func ordersIn(t *testing.T, pool *pgxpool.Pool) []string {
	t.Helper()
	rows, _ := pool.Query(t.Context(), `SELECT said FROM orders ORDER BY position`)
	got, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func wantOrders(t *testing.T, pool *pgxpool.Pool, when string, want ...string) {
	t.Helper()
	if got := ordersIn(t, pool); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("%s: the orders are %q; want %q", when, got, want)
	}
}

// wantOnce is wantOrders without an opinion about who was first.
func wantOnce(t *testing.T, pool *pgxpool.Pool, want ...string) {
	t.Helper()
	count := map[string]int{}
	for _, said := range ordersIn(t, pool) {
		count[said]++
	}
	for _, said := range want {
		if count[said] != 1 {
			t.Errorf("the order %q was given %d times; want once", said, count[said])
		}
	}
}

func wantState(t *testing.T, pool *pgxpool.Pool, dispute string, want chase.State) {
	t.Helper()
	var got chase.State
	if err := pool.QueryRow(t.Context(), `SELECT state FROM chases WHERE dispute = $1 AND round = 1`, dispute).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf("%s has the state %q; want %q", dispute, got, want)
	}
}

func wakeAt(t *testing.T, pool *pgxpool.Pool, dispute string) (at time.Time) {
	t.Helper()
	if err := pool.QueryRow(t.Context(), `SELECT wake_at FROM chases WHERE dispute = $1`, dispute).Scan(&at); err != nil {
		t.Fatal(err)
	}
	return at
}

func exec(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(t.Context(), sql, args...); err != nil {
		t.Fatal(err)
	}
}
