package outbox_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/messaging"
	"meridian/internal/messaging/contracts"
	"meridian/internal/outbox"
	"meridian/internal/pgtest"
)

func TestWrite(t *testing.T) {
	t.Run("a change that is kept leaves its message in the outbox, with everything that was in it", func(t *testing.T) {
		pool := newOutbox(t)
		m := opened(t, "D-17")
		m.CorrelationID, m.CausationID = "the-request", "an-earlier-message"
		if err := pgx.BeginFunc(t.Context(), pool, func(tx pgx.Tx) error {
			return errors.Join(change(t, tx), outbox.Write(t.Context(), tx, "D-17", m))
		}); err != nil {
			t.Fatalf("a transaction with a change and Write ended with the error %v; want none", err)
		}
		waiting := waitingIn(t, pool)
		if len(waiting) != 1 {
			t.Fatalf("the change is kept, and %d messages wait in the table outbox; want 1", len(waiting))
		}
		got := waiting[0]
		if got.about != "D-17" {
			t.Errorf("Write got the message with about = %q, and the row has %q", "D-17", got.about)
		}
		if got.ID != m.ID {
			t.Errorf("the message has the id %s, and the row has %s; the id must stay the same however often it's sent", m.ID, got.ID)
		}
		if got.Subject != m.Subject || got.CorrelationID != m.CorrelationID || got.CausationID != m.CausationID {
			t.Errorf("the message has the subject %q and the thread %q, %q; the row has %q and %q, %q",
				m.Subject, m.CorrelationID, m.CausationID, got.Subject, got.CorrelationID, got.CausationID)
		}
		if off := got.Time.Sub(m.Time).Abs(); off > time.Microsecond {
			t.Errorf("it happened at %v, and the row says %v", m.Time, got.Time)
		}
		if string(got.Data) != string(m.Data) {
			t.Errorf("the data is %s, and the row has %s", m.Data, got.Data)
		}
	})
	t.Run("a change that isn't kept leaves no message", func(t *testing.T) {
		pool := newOutbox(t)
		never := errors.New("somebody pulled the plug")
		_ = pgx.BeginFunc(t.Context(), pool, func(tx pgx.Tx) error {
			return errors.Join(change(t, tx), outbox.Write(t.Context(), tx, "D-17", opened(t, "D-17")), never)
		})
		if waiting := waitingIn(t, pool); len(waiting) != 0 {
			t.Errorf("the transaction was rolled back, and %d messages wait in the outbox; want 0, because it never happened", len(waiting))
		}
	})
	t.Run("whoever listens hears of a change that is kept, and of no other", func(t *testing.T) {
		pool := newOutbox(t)
		ear, err := pgx.ConnectConfig(t.Context(), pool.Config().ConnConfig)
		if err != nil {
			t.Fatal(err)
		}
		defer ear.Close(context.Background())
		if _, err := ear.Exec(t.Context(), `LISTEN outbox`); err != nil {
			t.Fatal(err)
		}
		// First one that isn't kept. The test's own ring comes after it, so it has to be
		// the first that is heard.
		_ = pgx.BeginFunc(t.Context(), pool, func(tx pgx.Tx) error {
			return errors.Join(outbox.Write(t.Context(), tx, "D-17", opened(t, "D-17")), errors.New("no"))
		})
		if _, err := pool.Exec(t.Context(), `SELECT pg_notify('outbox', 'rung by the test')`); err != nil {
			t.Fatal(err)
		}
		write(t, pool, "D-22", opened(t, "D-22"))
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		defer cancel()
		if heard, err := ear.WaitForNotification(ctx); err != nil {
			t.Fatal(err)
		} else if heard.Payload != "rung by the test" {
			t.Errorf("a transaction with Write was rolled back, and the channel outbox rang all the same")
		}
		if _, err := ear.WaitForNotification(ctx); err != nil {
			t.Errorf("a transaction with Write has committed, and nobody rang on the channel outbox in 10 s: %v", err)
		}
	})
	t.Run("when the database refuses the message, the caller hears it", func(t *testing.T) {
		pool := newOutbox(t)
		_ = pgx.BeginFunc(t.Context(), pool, func(tx pgx.Tx) error {
			err := outbox.Write(t.Context(), tx, "", opened(t, "D-17"))
			if err == nil {
				t.Error("the table doesn't take a message that is about nothing, and Write returned no error; the caller would go on as if it were written")
			}
			return err
		})
	})
}

// newOutbox returns a database with an empty outbox, and a table for changes.
func newOutbox(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := pgtest.Pool(t)
	if err := outbox.Migrate(t.Context(), pool); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(t.Context(), `CREATE TABLE changes (n int)`); err != nil {
		t.Fatal(err)
	}
	return pool
}

// change changes something, as the store of the disputes would.
func change(t *testing.T, tx pgx.Tx) error {
	t.Helper()
	_, err := tx.Exec(t.Context(), `INSERT INTO changes VALUES (1)`)
	return err
}

// opened returns the news that a dispute was opened.
func opened(t *testing.T, id string) messaging.Message {
	t.Helper()
	m, err := messaging.NewEvent(t.Context(), contracts.DisputeOpened{
		DisputeID: id, MerchantID: "M-4", PaymentID: "P-88", AmountCents: 4250, Currency: "USD", Reason: "goods_not_received",
	}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// write writes messages about one dispute, in one transaction that is kept.
func write(t *testing.T, pool *pgxpool.Pool, about string, messages ...messaging.Message) {
	t.Helper()
	if err := pgx.BeginFunc(t.Context(), pool, func(tx pgx.Tx) error {
		for _, m := range messages {
			if err := outbox.Write(t.Context(), tx, about, m); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatalf("writing about %s: %v", about, err)
	}
}

type row struct {
	about string
	messaging.Message
}

// waitingIn reads the messages that haven't left, in the order of writing.
func waitingIn(t *testing.T, pool *pgxpool.Pool) []row {
	t.Helper()
	rows, err := pool.Query(t.Context(), `
		SELECT about, id, subject, happened_at, correlation_id, causation_id, data
		FROM outbox WHERE sent_at IS NULL ORDER BY position`)
	if err != nil {
		t.Fatal(err)
	}
	all, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (w row, err error) {
		err = r.Scan(&w.about, &w.ID, &w.Subject, &w.Time, &w.CorrelationID, &w.CausationID, &w.Data)
		return w, err
	})
	if err != nil {
		t.Fatal(err)
	}
	return slices.Clip(all)
}
