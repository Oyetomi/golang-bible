// Rule breaks the rule for early credits, or tries to. For each of 10,000 disputes about
// 42.50, one person gives 20.00 and another one gives 30.00, at the same moment. Each
// credit fits alone, and only one of the two may be given.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/disputes"
	"meridian/internal/disputes/pgstore"
	"meridian/measure/pgserver"
)

// A credit is what one person gives.
type credit struct {
	number string
	cents  int64
}

// A way to give a credit returns disputes.ErrTooMuch when it doesn't fit.
type way struct {
	name string
	give func(ctx context.Context, pool *pgxpool.Pool, id string, c credit) error
}

var ways = []way{
	{"rows of their own, checked first", giveAlone},
	{"the same, serializable", giveSerializable},
	{"a total in the dispute's row", giveToTotal},
	{"inside the dispute (our store)", giveInside},
}

var again atomic.Int64 // how often Postgres ended a serializable transaction

// giveAlone treats credits as things of their own. It looks, it compares, and it
// writes, all in one transaction.
func giveAlone(ctx context.Context, pool *pgxpool.Pool, id string, c credit) error {
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error { return checkAndInsert(ctx, tx, id, c) })
}

func checkAndInsert(ctx context.Context, tx pgx.Tx, id string, c credit) error {
	var disputed, given int64
	err := tx.QueryRow(ctx, `
		SELECT amount_cents, (SELECT coalesce(sum(amount_cents), 0)::bigint FROM early_credits WHERE dispute_id = disputes.id)
		FROM disputes WHERE id = $1 AND closed_at IS NULL`, id).Scan(&disputed, &given)
	if err != nil {
		return err
	}
	if given+c.cents > disputed {
		return disputes.ErrTooMuch
	}
	return insert(ctx, tx, id, c)
}

func insert(ctx context.Context, tx pgx.Tx, id string, c credit) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO early_credits (dispute_id, id, amount_cents, currency, given_at)
		VALUES ($1, $2, $3, 'USD', now())`, id, c.number, c.cents)
	return err
}

// giveSerializable asks Postgres to notice. When it does, it ends one of the two
// transactions, and we have to start again.
func giveSerializable(ctx context.Context, pool *pgxpool.Pool, id string, c credit) error {
	for {
		err := pgx.BeginTxFunc(ctx, pool, pgx.TxOptions{IsoLevel: pgx.Serializable}, func(tx pgx.Tx) error {
			return checkAndInsert(ctx, tx, id, c)
		})
		if pg, ok := errors.AsType[*pgconn.PgError](err); !ok || pg.Code != "40001" {
			return err
		}
		again.Add(1)
	}
}

// giveToTotal keeps the sum of the credits in the row of the dispute, where a CHECK can
// compare it with the amount.
func giveToTotal(ctx context.Context, pool *pgxpool.Pool, id string, c credit) error {
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE disputes SET credited_cents = credited_cents + $1 WHERE id = $2 AND closed_at IS NULL`, c.cents, id)
		if err != nil {
			return err
		}
		return insert(ctx, tx, id, c)
	})
	if pg, ok := errors.AsType[*pgconn.PgError](err); ok && pg.ConstraintName == "disputes_credits_fit" {
		return disputes.ErrTooMuch
	}
	return err
}

const totalColumn = `ALTER TABLE disputes
	ADD COLUMN credited_cents bigint NOT NULL DEFAULT 0,
	ADD CONSTRAINT disputes_credits_fit CHECK (credited_cents <= amount_cents)`

// giveInside is what our program does.
func giveInside(ctx context.Context, pool *pgxpool.Pool, id string, c credit) error {
	_, err := pgstore.New(pool).Update(ctx, disputes.Caller{Staff: true}, disputes.ID(id), func(d *disputes.Dispute) error {
		early, err := disputes.NewEarlyCredit(disputes.CreditDetails{ID: disputes.CreditID(c.number), AmountMinor: c.cents, Currency: "USD"}, time.Now())
		if err != nil {
			return err
		}
		return d.GiveEarlyCredit(early)
	})
	return err
}

func main() {
	runs := flag.Int("runs", 5, "how many runs of each kind")
	count := flag.Int("disputes", 10_000, "how many disputes in each run")
	flag.Parse()
	if err := measure(context.Background(), *runs, *count); err != nil {
		log.Fatal(err)
	}
}

func measure(ctx context.Context, runs, count int) (err error) {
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
	if _, err := pool.Exec(ctx, totalColumn); err != nil { // only giveToTotal uses it
		return err
	}

	fmt.Printf("%d disputes about 42.50 in each run. For each of them, one person gives 20.00\n", count)
	fmt.Println("and another one gives 30.00 at the same moment. Five disputes at a time.")
	fmt.Printf("%d runs of each kind; the median run, and the range\n\n", runs)
	results := make([]result, len(ways))
	for range runs { // the ways take turns, so that a busy minute hits all of them
		for i, w := range ways {
			if err := results[i].run(ctx, pool, w, count); err != nil {
				return fmt.Errorf("%s: %w", w.name, err)
			}
		}
	}
	fmt.Printf("%-33s %-23s %-34s %s\n", "", "disputes with too much", "money given too much", "disputes per second")
	for i, w := range ways {
		r := results[i]
		fmt.Printf("%-33s %-23s %-34s %s\n", w.name, spread(r.broken, "%.0f"), spread(r.tooMuch, "%.2f"), spread(r.perSecond, "%.0f"))
	}
	fmt.Printf("\nserializable: Postgres ended %.0f transactions for each 10,000 disputes, and they ran again\n",
		float64(again.Load())/float64(runs*count)*10_000)
	return nil
}

type result struct{ broken, tooMuch, perSecond []float64 }

func (r *result) run(ctx context.Context, pool *pgxpool.Pool, w way, count int) error {
	rows, _ := pool.Query(ctx, `
		INSERT INTO disputes (merchant_id, payment_id, amount_cents, currency, reason, status, opened_at, evidence_due_at)
		SELECT 'M-4', 'P-' || n, 4250, 'USD', 'goods_not_received', 'needs_evidence', now(), now() + interval '7 days'
		FROM generate_series(1, $1) AS n RETURNING id`, count)
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	if _, err := pool.Exec(ctx, `ANALYZE disputes, early_credits`); err != nil {
		return err
	}

	var refused atomic.Int64
	var mu sync.Mutex
	var failed error
	next := make(chan string)
	var pairs sync.WaitGroup
	begin := time.Now()
	for range 5 {
		pairs.Go(func() {
			for id := range next {
				start := make(chan struct{})
				var two sync.WaitGroup
				for _, c := range []credit{{"F-301", 2000}, {"F-302", 3000}} {
					two.Go(func() {
						<-start
						switch err := w.give(ctx, pool, id, c); {
						case errors.Is(err, disputes.ErrTooMuch):
							refused.Add(1)
						case err != nil:
							mu.Lock()
							failed = errors.Join(failed, err)
							mu.Unlock()
						}
					})
				}
				close(start)
				two.Wait()
			}
		})
	}
	for _, id := range ids {
		next <- id
	}
	close(next)
	pairs.Wait()
	took := time.Since(begin)
	if failed != nil {
		return failed
	}

	var broken, cents int64
	err = pool.QueryRow(ctx, `
		SELECT count(*), coalesce(sum(given - amount_cents), 0)::bigint
		FROM (SELECT d.id, d.amount_cents, sum(c.amount_cents) AS given
			FROM disputes d JOIN early_credits c ON c.dispute_id = d.id
			WHERE d.id = ANY($1) GROUP BY d.id) AS sums
		WHERE given > amount_cents`, ids).Scan(&broken, &cents)
	if err != nil {
		return err
	}
	// One of two has to be refused. Where nobody was, both got their credit.
	if refused.Load()+broken != int64(count) {
		return fmt.Errorf("%d refusals and %d broken disputes don't make %d", refused.Load(), broken, count)
	}
	r.broken = append(r.broken, float64(broken))
	r.tooMuch = append(r.tooMuch, float64(cents)/100)
	r.perSecond = append(r.perSecond, float64(count)/took.Seconds())
	return nil
}

func spread(all []float64, format string) string {
	slices.Sort(all)
	return fmt.Sprintf(format+" ("+format+" to "+format+")", all[len(all)/2], all[0], all[len(all)-1])
}
