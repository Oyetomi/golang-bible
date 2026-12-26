package ledger_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/ledger"
	"meridian/internal/money"
	"meridian/internal/pgtest"
)

var d17 = ledger.Round{Dispute: "D-17", Number: 1, Merchant: "M-4"}

func usd(t *testing.T, cents int64) money.Money {
	t.Helper()
	m, err := money.New(cents, "USD")
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// newBooks returns a database with empty books, and a table for changes.
func newBooks(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := pgtest.Pool(t)
	if err := ledger.Migrate(t.Context(), pool); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(t.Context(), `CREATE TABLE changes (n int)`); err != nil {
		t.Fatal(err)
	}
	return pool
}

// An entry is one call to the ledger, inside of somebody's transaction.
type entry func(ctx context.Context, tx pgx.Tx) error

func holds(r ledger.Round, amount money.Money) entry {
	return func(ctx context.Context, tx pgx.Tx) error { return ledger.Hold(ctx, tx, r, amount) }
}
func credits(r ledger.Round, number string, amount money.Money) entry {
	return func(ctx context.Context, tx pgx.Tx) error { return ledger.EarlyCredit(ctx, tx, r, number, amount) }
}
func wins(r ledger.Round) entry {
	return func(ctx context.Context, tx pgx.Tx) error { return ledger.Release(ctx, tx, r) }
}
func loses(r ledger.Round) entry {
	return func(ctx context.Context, tx pgx.Tx) error { return ledger.Lose(ctx, tx, r, "lost") }
}
func wePay(r ledger.Round) entry {
	return func(ctx context.Context, tx pgx.Tx) error { return ledger.MeridianPays(ctx, tx, r) }
}

// kept books entries, each in a transaction of its own that also changes something else.
// All of them have to be kept.
func kept(t *testing.T, pool *pgxpool.Pool, entries ...entry) {
	t.Helper()
	for i, e := range entries {
		if err := pgx.BeginFunc(t.Context(), pool, func(tx pgx.Tx) error {
			if _, err := tx.Exec(t.Context(), `INSERT INTO changes VALUES (1)`); err != nil {
				return err
			}
			return e(t.Context(), tx)
		}); err != nil {
			t.Fatalf("entry %d of %d ended with the error %v; want none", i+1, len(entries), err)
		}
	}
}

// refused books an entry and wants an error, and then nothing of it may be left.
func refused(t *testing.T, pool *pgxpool.Pool, e entry, want error) {
	t.Helper()
	before := standing(t, pool)
	if err := pgx.BeginFunc(t.Context(), pool, func(tx pgx.Tx) error { return e(t.Context(), tx) }); !errors.Is(err, want) {
		t.Errorf("got the error: %v\nwant: %v", err, want)
	}
	if after := standing(t, pool); after != before {
		t.Errorf("it was refused, and the books changed from\n%s\nto\n%s", before, after)
	}
}

// standing returns every account that isn't zero.
func standing(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	balances, err := ledger.Balances(t.Context(), pool)
	if err != nil {
		t.Fatal(err)
	}
	var list []string
	for _, b := range balances {
		if b.Amount.Minor() != 0 {
			list = append(list, b.Account+" "+b.Amount.String())
		}
	}
	return strings.Join(list, ", ")
}

func wantStanding(t *testing.T, what string, pool *pgxpool.Pool, want ...string) {
	t.Helper()
	slices.Sort(want)
	if got := standing(t, pool); got != strings.Join(want, ", ") {
		t.Errorf("%s, the books say\n  %s\nwant\n  %s", what, got, strings.Join(want, ", "))
	}
}

func count(t *testing.T, pool *pgxpool.Pool, table string) (n int) {
	t.Helper()
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM `+pgx.Identifier{table}.Sanitize()).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestOnce(t *testing.T) {
	second := ledger.Round{Dispute: "D-17", Number: 2, Merchant: "M-4"}

	t.Run("a hold takes the amount from the merchant and keeps it", func(t *testing.T) {
		pool := newBooks(t)
		kept(t, pool, holds(d17, usd(t, 4250)))
		wantStanding(t, "after a hold of 42.50 for M-4", pool, "merchant/M-4 42.50 USD", "held/M-4 -42.50 USD")
	})
	t.Run("the same hold again books nothing, and the caller's own change is still kept", func(t *testing.T) {
		pool := newBooks(t)
		kept(t, pool, holds(d17, usd(t, 4250)), holds(d17, usd(t, 4250)), holds(d17, usd(t, 4250)))
		wantStanding(t, "after the same hold three times", pool, "merchant/M-4 42.50 USD", "held/M-4 -42.50 USD")
		if n := count(t, pool, "changes"); n != 3 {
			t.Errorf("three transactions said it, and %d of their own changes are kept; want 3", n)
		}
	})
	t.Run("the same hold with another amount is a mistake, and not a repeat", func(t *testing.T) {
		pool := newBooks(t)
		kept(t, pool, holds(d17, usd(t, 4250)))
		refused(t, pool, holds(d17, usd(t, 4300)), ledger.ErrDiffers)
	})
	t.Run("a second round holds the amount again", func(t *testing.T) {
		pool := newBooks(t)
		kept(t, pool, holds(d17, usd(t, 4250)), wins(d17), holds(second, usd(t, 4250)))
		wantStanding(t, "after a hold, a win and a second round", pool, "merchant/M-4 42.50 USD", "held/M-4 -42.50 USD")
		kept(t, pool, wins(d17)) // old news
		wantStanding(t, "when the win of round 1 is said again in round 2", pool, "merchant/M-4 42.50 USD", "held/M-4 -42.50 USD")
	})
	t.Run("when the caller's transaction isn't kept, neither is the entry", func(t *testing.T) {
		pool := newBooks(t)
		never := errors.New("somebody pulled the plug")
		_ = pgx.BeginFunc(t.Context(), pool, func(tx pgx.Tx) error {
			return errors.Join(ledger.Hold(t.Context(), tx, d17, usd(t, 4250)), never)
		})
		if n := count(t, pool, "ledger_entries"); n != 0 {
			t.Errorf("the transaction was rolled back, and there are %d entries; want 0", n)
		}
	})
	t.Run("two at the same moment book it once", func(t *testing.T) {
		pool := newBooks(t)
		answers := make([]error, 8)
		var crowd sync.WaitGroup
		for i := range answers {
			crowd.Go(func() {
				answers[i] = pgx.BeginFunc(t.Context(), pool, func(tx pgx.Tx) error {
					return ledger.Hold(t.Context(), tx, d17, usd(t, 4250))
				})
			})
		}
		crowd.Wait()
		if err := errors.Join(answers...); err != nil {
			t.Errorf("eight people said the same at once, and some got an error: %v", err)
		}
		wantStanding(t, "after that", pool, "merchant/M-4 42.50 USD", "held/M-4 -42.50 USD")
	})
	t.Run("credits have numbers, and each number counts once", func(t *testing.T) {
		pool := newBooks(t)
		kept(t, pool, holds(d17, usd(t, 4250)), credits(d17, "F-301", usd(t, 2000)), credits(d17, "F-302", usd(t, 1000)), credits(d17, "F-301", usd(t, 2000)))
		wantStanding(t, "after F-301, F-302 and F-301 again", pool, "merchant/M-4 12.50 USD", "held/M-4 -42.50 USD", "early/M-4 30.00 USD")
		kept(t, pool, wins(d17), wins(d17))
		wantStanding(t, "after the win, said twice", pool)
	})
	t.Run("a loss takes early credits back, and when it was our fault, Meridian pays", func(t *testing.T) {
		pool := newBooks(t)
		refused(t, pool, wePay(d17), ledger.ErrNoLoss)
		kept(t, pool, holds(d17, usd(t, 4250)), credits(d17, "F-301", usd(t, 2000)), loses(d17), loses(d17))
		wantStanding(t, "after the loss, said twice", pool, "merchant/M-4 42.50 USD", "network -42.50 USD")
		kept(t, pool, wePay(d17), wePay(d17))
		wantStanding(t, "after Meridian has paid, said twice", pool, "meridian 42.50 USD", "network -42.50 USD")
	})
	t.Run("a round without a hold can't end", func(t *testing.T) {
		pool := newBooks(t)
		refused(t, pool, wins(d17), ledger.ErrNothingHeld)
		kept(t, pool, holds(d17, usd(t, 4250)), loses(d17))
		refused(t, pool, wins(d17), ledger.ErrNothingHeld)
	})
	t.Run("after the end, an old credit is a repeat, and a new one is refused", func(t *testing.T) {
		pool := newBooks(t)
		kept(t, pool, holds(d17, usd(t, 4250)), credits(d17, "F-301", usd(t, 2000)), wins(d17), credits(d17, "F-301", usd(t, 2000)))
		refused(t, pool, credits(d17, "F-302", usd(t, 1000)), ledger.ErrNothingHeld)
	})
	t.Run("a win and a loss at the same moment: one of them ends the round", func(t *testing.T) {
		pool := newBooks(t)
		kept(t, pool, holds(d17, usd(t, 4250)))
		late := make(chan error, 1)
		if err := pgx.BeginFunc(t.Context(), pool, func(tx pgx.Tx) error {
			if err := ledger.Release(t.Context(), tx, d17); err != nil {
				return err
			}
			go func() {
				late <- pgx.BeginFunc(t.Context(), pool, func(tx pgx.Tx) error { return ledger.Lose(t.Context(), tx, d17, "lost") })
			}()
			time.Sleep(200 * time.Millisecond) // the loss reads the books now, while the win isn't kept yet
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		if err := <-late; !errors.Is(err, ledger.ErrNothingHeld) {
			t.Errorf("the round was won, and the loss ended with: %v; want ErrNothingHeld", err)
		}
		wantStanding(t, "after the win", pool)
	})
	t.Run("nobody can hold less than something", func(t *testing.T) {
		pool := newBooks(t)
		for _, cents := range []int64{0, -4250} {
			if err := pgx.BeginFunc(t.Context(), pool, func(tx pgx.Tx) error {
				return ledger.Hold(t.Context(), tx, d17, usd(t, cents))
			}); err == nil {
				t.Errorf("a hold of %d cents was booked; want an error", cents)
			}
		}
	})
}

func TestTheTables(t *testing.T) {
	t.Run("the database refuses an entry that doesn't add up", func(t *testing.T) {
		pool := newBooks(t)
		_, err := pool.Exec(t.Context(), `WITH entry AS (
				INSERT INTO ledger_entries (dispute, round, reason, merchant, currency) VALUES ('D-17', 1, 'by hand', 'M-4', 'USD') RETURNING id
			) INSERT INTO ledger_lines SELECT id, 'merchant/M-4', -4250 FROM entry`)
		if err == nil || !strings.Contains(err.Error(), "not to zero") {
			t.Errorf("somebody with psql gave M-4 42.50 out of nowhere, and the database said: %v; want an error about the sum", err)
		}
	})
	t.Run("nobody changes an entry, or takes one away", func(t *testing.T) {
		pool := newBooks(t)
		kept(t, pool, holds(d17, usd(t, 4250)))
		for _, sql := range []string{
			`UPDATE ledger_lines SET minor = minor * 2`, `DELETE FROM ledger_lines`, `UPDATE ledger_entries SET merchant = 'M-9'`, `TRUNCATE ledger_entries, ledger_lines`,
		} {
			if _, err := pool.Exec(t.Context(), sql); err == nil || !strings.Contains(err.Error(), "only grow") {
				t.Errorf("%s: the database said: %v; want an error, because the books only grow", sql, err)
			}
		}
	})
	t.Run("Migrate can run again", func(t *testing.T) {
		pool := newBooks(t)
		kept(t, pool, holds(d17, usd(t, 4250)))
		if err := ledger.Migrate(t.Context(), pool); err != nil {
			t.Errorf("the second Migrate returned the error %v; want none", err)
		}
	})
}
