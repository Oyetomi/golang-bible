// Books sends 10,000 disputes through their lives on random ways, and says much of it
// twice. Then it compares the ledger with the disputes.
//
// run.sh puts cmd/disputesd/books.go beside this file, so the hook is the real one.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"math/rand/v2"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/disputes"
	"meridian/internal/disputes/pgstore"
	"meridian/internal/ledger"
	"meridian/measure/pgserver"
)

const (
	workers   = 8
	merchants = 50
)

var (
	start = time.Date(2027, time.April, 5, 9, 0, 0, 0, time.UTC)
	staff = disputes.Caller{Staff: true}
)

// A told is something that the hook was told once, so it can be told again.
type told struct{ before, after disputes.Dispute }

type world struct {
	pool  *pgxpool.Pool
	store *pgstore.Store

	mu     sync.Mutex
	counts map[string]int
}

func (w *world) count(what string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.counts[what]++
}

func main() {
	n := flag.Int("n", 10_000, "how many disputes")
	seed := flag.Uint64("seed", 12, "for the random ways")
	flag.Parse()
	if err := run(context.Background(), *n, *seed); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context, n int, seed uint64) (err error) {
	server, err := pgserver.New()
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, server.Close()) }()
	pool, err := server.Pool(ctx, 0)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := ledger.Migrate(ctx, pool); err != nil {
		return err
	}
	w := &world{pool: pool, store: pgstore.New(pool, book), counts: map[string]int{}}
	var wg sync.WaitGroup
	broken := make([]error, workers)
	for i := range workers {
		wg.Go(func() {
			dice := rand.New(rand.NewPCG(seed, uint64(i)))
			for range n / workers {
				if err := w.live(ctx, dice); err != nil {
					broken[i] = err
					return
				}
			}
		})
	}
	wg.Wait()
	if err := errors.Join(broken...); err != nil {
		return err
	}
	return w.report(ctx)
}

// live leads one dispute through a random part of its life.
func (w *world) live(ctx context.Context, dice *rand.Rand) error {
	reasons := []string{"goods_not_received", "not_as_described", "duplicate"} // the last one has no second round
	amount := 100 + dice.Int64N(50_000)
	d, err := disputes.Open(disputes.Details{
		MerchantID: disputes.MerchantID(fmt.Sprintf("M-%d", 1+dice.IntN(merchants))), PaymentID: "P-88",
		AmountMinor: amount, Currency: "USD", Reason: reasons[dice.IntN(len(reasons))],
	}, start)
	if err != nil {
		return err
	}
	var past []told
	d, err = w.store.Add(ctx, d)
	if err != nil {
		return err
	}
	past = append(past, told{disputes.Dispute{}, d})
	w.count("opened")
	left := amount
	change := func(what string, f func(*disputes.Dispute) error) error {
		before := d
		after, err := w.store.Update(ctx, staff, d.ID(), f)
		if err != nil {
			return fmt.Errorf("%s of %s: %w", what, before.ID(), err)
		}
		d, past = after, append(past, told{before, after})
		w.count(what)
		// Half of the time, something from the past is told again, up to three times.
		for range dice.IntN(4) * dice.IntN(2) {
			old := past[dice.IntN(len(past))]
			if err := pgx.BeginFunc(ctx, w.pool, func(tx pgx.Tx) error { return book(ctx, tx, old.before, old.after) }); err != nil {
				return fmt.Errorf("telling the ledger again about %s: %w", old.after.ID(), err)
			}
			w.count("told again")
		}
		return nil
	}
	now := start
	for round := 1; ; round++ {
		for i := range dice.IntN(3) {
			if left < 2 {
				break
			}
			cents := 1 + dice.Int64N(left/2)
			left -= cents
			if err := change("early credits", func(d *disputes.Dispute) error {
				c, err := disputes.NewEarlyCredit(disputes.CreditDetails{ID: disputes.CreditID(fmt.Sprintf("F-%d-%d", round, i)), AmountMinor: cents, Currency: "USD"}, now)
				return errors.Join(err, d.GiveEarlyCredit(c))
			}); err != nil {
				return err
			}
		}
		if dice.IntN(5) == 0 {
			return nil // it stays open, and waits for the merchant
		}
		if dice.IntN(5) == 0 {
			return change("accepted", func(d *disputes.Dispute) error { return d.Accept(now) })
		}
		if err := change("evidence sent", func(d *disputes.Dispute) error { return d.SendEvidence("a courier record", now) }); err != nil {
			return err
		}
		now = now.Add(time.Hour)
		if dice.IntN(5) == 0 {
			return nil // it stays open, and waits for the network
		}
		if dice.IntN(2) == 0 {
			if err := change("lost", func(d *disputes.Dispute) error { return d.Lose(now) }); err != nil {
				return err
			}
			if dice.IntN(10) > 0 {
				return nil
			}
			w.count("our fault")
			for range 1 + dice.IntN(2) {
				if err := pgx.BeginFunc(ctx, w.pool, func(tx pgx.Tx) error {
					return ledger.MeridianPays(ctx, tx, ledger.Round{Dispute: string(d.ID()), Number: d.Round(), Merchant: string(d.MerchantID())})
				}); err != nil {
					return err
				}
			}
			return nil
		}
		if err := change("won", func(d *disputes.Dispute) error { return d.Win(now) }); err != nil {
			return err
		}
		if round == 2 || d.Reason() == "duplicate" || dice.IntN(2) == 0 {
			return nil
		}
		now = now.Add(time.Hour)
		if err := change("second rounds", func(d *disputes.Dispute) error { return d.OpenSecondRound(now, now) }); err != nil {
			return err
		}
	}
}

// report asks the questions that finance would ask.
func (w *world) report(ctx context.Context) error {
	for _, what := range []string{"opened", "early credits", "evidence sent", "accepted", "won", "lost", "second rounds", "our fault", "told again"} {
		fmt.Printf("%-16s %6d\n", what, w.counts[what])
	}
	var entries, lines, opened int
	var sum, heldMinor, openMinor int64
	if err := w.pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM ledger_entries), count(*), sum(minor)::bigint FROM ledger_lines`).Scan(&entries, &lines, &sum); err != nil {
		return err
	}
	fmt.Printf("\n%d entries with %d lines. All lines together: %d cents\n\n", entries, lines, sum)

	// The two sides of the comparison come from the two parts, and meet only here.
	want := map[string]int64{}
	rows, err := w.pool.Query(ctx, `SELECT merchant_id, count(*), sum(amount_cents)::bigint FROM disputes WHERE status IN ('needs_evidence', 'evidence_sent') GROUP BY 1`)
	if err != nil {
		return err
	}
	var merchant string
	var n int
	var minor int64
	if _, err := pgx.ForEachRow(rows, []any{&merchant, &n, &minor}, func() error {
		want["held/"+merchant] = -minor
		opened, openMinor = opened+n, openMinor+minor
		return nil
	}); err != nil {
		return err
	}
	balances, err := ledger.Balances(ctx, w.pool)
	if err != nil {
		return err
	}
	wrong, others := 0, map[string]int64{}
	for _, b := range balances {
		kind := b.Account
		for i, r := range kind {
			if r == '/' {
				kind = kind[:i]
				break
			}
		}
		others[kind] += b.Amount.Minor()
		if kind == "held" {
			heldMinor += b.Amount.Minor()
			if b.Amount.Minor() != want[b.Account] {
				wrong++
				fmt.Printf("%s is %v, and the open disputes say %d cents\n", b.Account, b.Amount, want[b.Account])
			}
			delete(want, b.Account)
		}
	}
	for account := range want {
		wrong++
		fmt.Printf("%s isn't in the books\n", account)
	}
	fmt.Printf("%d disputes are still open, about %s. The ledger holds %s.\n", opened, dollars(openMinor), dollars(-heldMinor))
	fmt.Printf("%d merchants, and for %d of them the two differ\n\n", merchants, wrong)
	for _, kind := range []string{"merchant", "held", "early", "network", "meridian"} {
		fmt.Printf("%-10s %14s\n", kind, dollars(others[kind]))
	}
	return nil
}

func dollars(cents int64) string {
	sign := ""
	if cents < 0 {
		sign, cents = "-", -cents
	}
	return fmt.Sprintf("%s$%d.%02d", sign, cents/100, cents%100)
}
