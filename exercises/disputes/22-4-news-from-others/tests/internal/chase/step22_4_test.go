package chase_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"meridian/internal/chase"
)

func TestTell(t *testing.T) {
	opened := due.AddDate(0, 0, -7)
	d17 := func(number int) chase.Chase {
		return chase.Start(chase.Round{Dispute: "D-17", Number: number}, "M-4", due, due.AddDate(0, 0, 3), opened)
	}
	first := chase.Round{Dispute: "D-17", Number: 1}

	t.Run("news changes the state and gives the order", func(t *testing.T) {
		pool := newChases(t)
		keeper := chase.NewKeeper(pool, write)
		no(t, "Open", keeper.Open(t.Context(), "m-1", d17(1)))
		wantState(t, pool, "D-17", chase.Waiting)
		no(t, "Tell", keeper.Tell(t.Context(), "m-2", first, chase.Answered, opened.Add(time.Hour)))
		wantState(t, pool, "D-17", chase.Passing)
		wantOrders(t, pool, "Acme has answered", "D-17 pass on")
		wakes(t, keeper, due, false, "at the end of a round with evidence")
	})
	t.Run("a message that comes twice is handled once, whatever happened in between", func(t *testing.T) {
		pool := newChases(t)
		keeper := chase.NewKeeper(pool, write)
		no(t, "Open", keeper.Open(t.Context(), "m-1", d17(1)))
		wakes(t, keeper, due.Add(-48*time.Hour), true, "48 hours before the end")
		no(t, "Open, with the message that came before,", keeper.Open(t.Context(), "m-1", d17(1)))
		no(t, "Open, with another message about the same round,", keeper.Open(t.Context(), "m-1b", d17(1)))
		wantState(t, pool, "D-17", chase.Reminded)
		wakes(t, keeper, due.Add(-47*time.Hour), false, "an hour after the reminder")
		wantOrders(t, pool, "the news of the opening came three times", "D-17 remind")
	})
	t.Run("news that overtakes the opening isn't lost", func(t *testing.T) {
		pool := newChases(t)
		keeper := chase.NewKeeper(pool, write)
		if err := keeper.Tell(t.Context(), "m-2", first, chase.Answered, opened.Add(time.Hour)); !errors.Is(err, chase.ErrUnknown) {
			t.Errorf("the evidence for D-17 came before the news that D-17 is open, and Tell returned the error %v; want ErrUnknown, so that the message comes again", err)
		}
		no(t, "Open", keeper.Open(t.Context(), "m-1", d17(1)))
		no(t, "Tell, at the next delivery,", keeper.Tell(t.Context(), "m-2", first, chase.Answered, opened.Add(time.Hour)))
		wantOrders(t, pool, "after the next delivery", "D-17 pass on")
	})
	t.Run("when the order can't be given, the message counts as not handled", func(t *testing.T) {
		pool := newChases(t)
		no(t, "Open", chase.NewKeeper(pool, write).Open(t.Context(), "m-1", d17(1)))
		if err := chase.NewKeeper(pool, except("D-17")).Tell(t.Context(), "m-2", first, chase.Answered, opened.Add(time.Hour)); err == nil {
			t.Error("the order couldn't be given, and Tell returned no error; nobody will deliver the message again")
		}
		wantState(t, pool, "D-17", chase.Waiting)
		no(t, "Tell, at the next delivery,", chase.NewKeeper(pool, write).Tell(t.Context(), "m-2", first, chase.Answered, opened.Add(time.Hour)))
		wantOrders(t, pool, "after the next delivery", "D-17 pass on")
	})
	t.Run("late news about the first round leaves the second one alone", func(t *testing.T) {
		pool := newChases(t)
		keeper := chase.NewKeeper(pool, write)
		no(t, "Open", keeper.Open(t.Context(), "m-1", d17(1)))
		no(t, "Open", keeper.Open(t.Context(), "m-2", d17(2)))
		no(t, "Tell", keeper.Tell(t.Context(), "m-3", first, chase.Ended, opened.Add(time.Hour)))
		var second chase.State
		if err := pool.QueryRow(t.Context(), `SELECT state FROM chases WHERE dispute = 'D-17' AND round = 2`).Scan(&second); err != nil || second != chase.Waiting {
			t.Errorf("the first round has ended, and the second one has the state %q (error: %v); want waiting", second, err)
		}
	})
	t.Run("two pieces of news at the same moment: the second one sees what the first one has changed", func(t *testing.T) {
		pool := newChases(t)
		keeper := chase.NewKeeper(pool, write)
		no(t, "Open", keeper.Open(t.Context(), "m-1", d17(1)))
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		// Another copy of the program has just heard that the round is over. It has changed
		// the row, and hasn't committed yet.
		other, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer other.Rollback(context.WithoutCancel(ctx))
		if _, err := other.Exec(ctx, `UPDATE chases SET state = 'done', wake_at = NULL WHERE dispute = 'D-17'`); err != nil {
			t.Fatal(err)
		}
		told := make(chan error, 1)
		go func() { told <- keeper.Tell(ctx, "m-2", first, chase.Answered, opened.Add(time.Hour)) }()
		for queue := false; !queue && len(told) == 0 && ctx.Err() == nil; time.Sleep(5 * time.Millisecond) {
			if err := pool.QueryRow(ctx, `SELECT EXISTS (SELECT FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock')`).Scan(&queue); err != nil {
				t.Fatal(err)
			}
		}
		no(t, "the other copy's commit", other.Commit(ctx))
		no(t, "Tell", <-told)
		wantState(t, pool, "D-17", chase.Done)
		wantOrders(t, pool, "the round was over a moment before we heard of the evidence")
	})
}

func no(t *testing.T, call string, err error) {
	t.Helper()
	if err != nil {
		t.Errorf("%s returned the error %v; want none", call, err)
	}
}
