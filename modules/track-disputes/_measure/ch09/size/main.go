// Size shows what it costs to load a unit, for units of different sizes: a merchant with
// all its disputes, and one dispute with its early credits.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"runtime"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/disputes"
	"meridian/internal/disputes/pgstore"
	"meridian/measure/pgserver"
)

func main() {
	runs := flag.Int("runs", 5, "how many runs of each size")
	flag.Parse()
	if err := measure(context.Background(), *runs); err != nil {
		log.Fatal(err)
	}
}

func measure(ctx context.Context, runs int) (err error) {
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
	if _, err := pool.Exec(ctx, `CREATE INDEX ON disputes (merchant_id)`); err != nil {
		return err
	}
	// Besides the merchants that we look at, there are 100,000 disputes of others.
	if _, err := fill(ctx, pool, "M-0", 100_000); err != nil {
		return err
	}

	fmt.Printf("The database is on the same computer. %d runs for each line; the median, and the range\n\n", runs)
	fmt.Printf("%-42s %-30s %s\n", "the unit", "time to load it, in ms", "memory for that")
	for _, n := range []int{1, 10, 100, 1000, 10_000} {
		merchant := fmt.Sprintf("M-with-%d", n)
		ids, err := fill(ctx, pool, merchant, n)
		if err != nil {
			return err
		}
		if n == 1 {
			err = line("one dispute, with one early credit", runs, func() error {
				_, err := pgstore.New(pool).Get(ctx, disputes.Caller{Staff: true}, disputes.ID(ids[0]))
				return err
			})
			if err != nil {
				return err
			}
			continue
		}
		if err := line(fmt.Sprintf("a merchant with %d disputes", n), runs, func() error {
			got, err := loadMerchant(ctx, pool, merchant)
			if err == nil && len(got) != n {
				err = fmt.Errorf("%d disputes; want %d", len(got), n)
			}
			return err
		}); err != nil {
			return err
		}
	}
	fmt.Println()
	for _, n := range []int{10, 100, 1000, 4000} {
		ids, err := fill(ctx, pool, "M-9", 1)
		if err != nil {
			return err
		}
		if _, err := pool.Exec(ctx, `
			INSERT INTO early_credits (dispute_id, id, amount_cents, currency, given_at)
			SELECT $1, 'G-' || n, 1, 'USD', now() FROM generate_series(2, $2) AS n`, ids[0], n); err != nil {
			return err
		}
		if err := line(fmt.Sprintf("one dispute with %d early credits", n), runs, func() error {
			d, err := pgstore.New(pool).Get(ctx, disputes.Caller{Staff: true}, disputes.ID(ids[0]))
			if err == nil && len(d.EarlyCredits()) != n {
				err = fmt.Errorf("%d credits; want %d", len(d.EarlyCredits()), n)
			}
			return err
		}); err != nil {
			return err
		}
	}
	return nil
}

// fill opens disputes about 42.50, each with one early credit of one cent.
func fill(ctx context.Context, pool *pgxpool.Pool, merchant string, n int) ([]string, error) {
	rows, _ := pool.Query(ctx, `
		INSERT INTO disputes (merchant_id, payment_id, amount_cents, currency, reason, status, opened_at, evidence_due_at)
		SELECT $1, 'P-' || n, 4250, 'USD', 'goods_not_received', 'needs_evidence', now(), now() + interval '7 days'
		FROM generate_series(1, $2) AS n RETURNING id`, merchant, n)
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO early_credits (dispute_id, id, amount_cents, currency, given_at)
		SELECT id, 'F-301', 1, 'USD', now() FROM unnest($1::text[]) AS id`, ids); err != nil {
		return nil, err
	}
	_, err = pool.Exec(ctx, `VACUUM ANALYZE disputes, early_credits`)
	return ids, err
}

// loadMerchant loads all disputes of a merchant with their credits, as a store would
// have to if the merchant were the unit.
func loadMerchant(ctx context.Context, pool *pgxpool.Pool, merchant string) ([]disputes.Dispute, error) {
	rows, err := pool.Query(ctx, `
		SELECT d.id, d.merchant_id, d.payment_id, d.amount_cents, d.currency, d.reason, d.status, d.opened_at, d.evidence_due_at, d.version,
			c.id, c.amount_cents, c.currency, c.given_at
		FROM disputes d JOIN early_credits c ON c.dispute_id = d.id WHERE d.merchant_id = $1`, merchant)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (disputes.Dispute, error) {
		var s disputes.Stored
		var c disputes.StoredCredit
		if err := row.Scan(&s.ID, &s.MerchantID, &s.PaymentID, &s.AmountMinor, &s.Currency, &s.Reason, &s.Status, &s.OpenedAt, &s.EvidenceDueAt, &s.Version,
			&c.ID, &c.AmountMinor, &c.Currency, &c.GivenAt); err != nil {
			return disputes.Dispute{}, err
		}
		s.EarlyCredits = []disputes.StoredCredit{c}
		return disputes.Restore(s)
	})
}

// line measures one size. A run loads the unit often enough to take a tenth of a second.
func line(name string, runs int, load func() error) error {
	var times, memory []float64
	for run := range runs + 1 {
		loads := 0
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		begin := time.Now()
		for time.Since(begin) < 100*time.Millisecond {
			if err := load(); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			loads++
		}
		took := time.Since(begin)
		runtime.ReadMemStats(&after)
		if run > 0 { // the first run fills Postgres's memory
			times = append(times, took.Seconds()*1000/float64(loads))
			memory = append(memory, float64(after.TotalAlloc-before.TotalAlloc)/float64(loads)/1024)
		}
	}
	slices.Sort(times)
	slices.Sort(memory)
	fmt.Printf("%-42s %-30s %.0f KiB\n", name, fmt.Sprintf("%.2f (%.2f to %.2f)", times[len(times)/2], times[0], times[len(times)-1]), memory[len(memory)/2])
	return nil
}
