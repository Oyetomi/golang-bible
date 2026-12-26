package inbox_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/inbox"
	"meridian/internal/pgtest"
)

func TestOnce(t *testing.T) {
	t.Run("a message that comes twice is handled once", func(t *testing.T) {
		pool := newInbox(t)
		for _, which := range []string{"first", "second"} {
			if err := inbox.Once(t.Context(), pool, "ledger", "m-1", take(t, 4250)); err != nil {
				t.Errorf("at the %s delivery, Once returned the error %v; want none, or the message would come for ever", which, err)
			}
		}
		wantBalance(t, pool, "after two deliveries of one message that takes 4250 cents", -4250)
	})
	t.Run("another message is handled, and so is the same one for another listener", func(t *testing.T) {
		pool := newInbox(t)
		err := errors.Join(
			inbox.Once(t.Context(), pool, "ledger", "m-1", take(t, 4250)),
			inbox.Once(t.Context(), pool, "ledger", "m-2", take(t, 100)),
			inbox.Once(t.Context(), pool, "reports", "m-1", take(t, 7)))
		if err != nil {
			t.Fatalf("Once returned the error %v; want none", err)
		}
		wantBalance(t, pool, "m-1 takes 4250 cents, m-2 takes 100, and a second listener takes 7 for m-1", -4357)
	})
	t.Run("work that fails leaves nothing behind, and the next delivery does it", func(t *testing.T) {
		pool := newInbox(t)
		broken := errors.New("no such merchant")
		err := inbox.Once(t.Context(), pool, "ledger", "m-1", func(tx pgx.Tx) error {
			return errors.Join(take(t, 4250)(tx), broken)
		})
		if !errors.Is(err, broken) {
			t.Errorf("the work returned the error %q, and Once returned %v; want the same, or nobody would deliver the message again", broken, err)
		}
		wantBalance(t, pool, "after work that took 4250 cents and then failed", 0)
		if err := inbox.Once(t.Context(), pool, "ledger", "m-1", take(t, 4250)); err != nil {
			t.Errorf("at the next delivery, Once returned the error %v; want none", err)
		}
		wantBalance(t, pool, "after the next delivery, where the work succeeded", -4250)
	})
	t.Run("when the note can't be written, the work isn't done either", func(t *testing.T) {
		pool := newInbox(t)
		exec(t, pool, `CREATE FUNCTION die() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'the program dies here'; END $$`)
		exec(t, pool, `CREATE TRIGGER die BEFORE INSERT ON inbox FOR EACH ROW EXECUTE FUNCTION die()`)
		if err := inbox.Once(t.Context(), pool, "ledger", "m-1", take(t, 4250)); err == nil {
			t.Error("the note couldn't be written, and Once returned no error")
		}
		exec(t, pool, `DROP TRIGGER die ON inbox`)
		if err := inbox.Once(t.Context(), pool, "ledger", "m-1", take(t, 4250)); err != nil {
			t.Errorf("at the next delivery, Once returned the error %v; want none", err)
		}
		wantBalance(t, pool, "after one message that was delivered again because its note was missing", -4250)
	})
	t.Run("two copies that get the same message at the same moment do the work once", func(t *testing.T) {
		pool := newInbox(t)
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
		defer cancel()
		begun, second := make(chan struct{}, 2), make(chan error, 1)
		// The first copy waits in the middle of its work until the second one has begun its
		// work too, which is wrong, or stands in a queue of the database.
		work := func(tx pgx.Tx) error {
			begun <- struct{}{}
			for ctx.Err() == nil && len(begun) < 2 && !queueing(ctx, t, pool) {
				time.Sleep(5 * time.Millisecond)
			}
			return take(t, 4250)(tx)
		}
		go func() {
			for len(begun) == 0 && ctx.Err() == nil {
				time.Sleep(time.Millisecond)
			}
			second <- inbox.Once(ctx, pool, "ledger", "m-1", work)
		}()
		if err := inbox.Once(ctx, pool, "ledger", "m-1", work); err != nil {
			t.Errorf("in the first copy, Once returned the error %v; want none", err)
		}
		if err := <-second; err != nil {
			t.Errorf("in the second copy, Once returned the error %v; want none", err)
		}
		wantBalance(t, pool, "two copies got the same message, which takes 4250 cents", -4250)
	})
}

// outside.go is finished. These rules say what it promises.
func TestOutside(t *testing.T) {
	const mail = "notify"
	died := errors.New("the program died")
	t.Run("work that is done isn't done again", func(t *testing.T) {
		pool, sent := newInbox(t), 0
		for range 2 {
			if err := inbox.Outside(t.Context(), pool, mail, "m-1", func(_ context.Context, unsure bool) error {
				sent++
				if unsure {
					t.Error("at the first delivery, unsure was set; nobody had begun")
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
		}
		if sent != 1 {
			t.Errorf("one message came twice, and the work was done %d times; want 1", sent)
		}
	})
	t.Run("work that began and has no end is called again, and hears that nobody is sure", func(t *testing.T) {
		pool := newInbox(t)
		var heard []bool
		for _, end := range []error{died, died, nil, nil} {
			_ = inbox.Outside(t.Context(), pool, mail, "m-1", func(_ context.Context, unsure bool) error {
				heard = append(heard, unsure)
				return end
			})
		}
		if got, want := fmt.Sprint(heard), "[false true true]"; got != want {
			t.Errorf("the work failed twice and then succeeded, and there was a fourth delivery; unsure was %s; want %s", got, want)
		}
	})
	t.Run("old notes are forgotten, and young ones stay", func(t *testing.T) {
		pool := newInbox(t)
		exec(t, pool, `INSERT INTO inbox (listener, message_id, began_at, done_at) VALUES ('ledger', 'old', now() - interval '101 days', now()), ('ledger', 'young', now(), now())`)
		if gone, err := inbox.Forget(t.Context(), pool, 100*24*time.Hour); gone != 1 || err != nil {
			t.Errorf("one note is 101 days old and one is new; Forget(100 days) removed %d with the error %v; want 1 and none", gone, err)
		}
	})
}

// newInbox returns a database with an empty inbox, and an account with nothing on it.
func newInbox(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := pgtest.Pool(t)
	if err := inbox.Migrate(t.Context(), pool); err != nil {
		t.Fatal(err)
	}
	exec(t, pool, `CREATE TABLE account (cents bigint NOT NULL)`)
	exec(t, pool, `INSERT INTO account VALUES (0)`)
	return pool
}

func exec(t *testing.T, pool *pgxpool.Pool, sql string) {
	t.Helper()
	if _, err := pool.Exec(t.Context(), sql); err != nil {
		t.Fatal(err)
	}
}

// take returns work that takes an amount from the account. Done twice, it's wrong.
func take(t *testing.T, cents int) func(pgx.Tx) error {
	return func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `UPDATE account SET cents = cents - $1`, cents)
		return err
	}
}

func wantBalance(t *testing.T, pool *pgxpool.Pool, when string, want int) {
	t.Helper()
	var got int
	if err := pool.QueryRow(t.Context(), `SELECT cents FROM account`).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf("%s: the account has %d cents; want %d", when, got, want)
	}
}

// queueing says whether somebody waits for a lock in this database.
func queueing(ctx context.Context, t *testing.T, pool *pgxpool.Pool) (yes bool) {
	if err := pool.QueryRow(ctx, `
		SELECT EXISTS (SELECT FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock')`).Scan(&yes); err != nil && ctx.Err() == nil {
		t.Error(err)
	}
	return yes
}
