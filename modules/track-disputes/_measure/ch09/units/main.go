// Units compares two boundaries. In the first, each dispute is a unit. In the second,
// a merchant with all its disputes is one unit, so whoever changes any of them has to
// have the merchant.
//
// All writers work for one merchant, and each one on a dispute of its own. As soon as a
// change is kept, the writer makes the next one. A change does the same work in both:
// it reads the dispute and its credits, and writes the row of the dispute.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/measure/pgserver"
)

const (
	table = `
		CREATE TABLE merchants (id text PRIMARY KEY, version bigint NOT NULL DEFAULT 1) WITH (fillfactor = 50);
		INSERT INTO merchants (id) VALUES ('M-4')`

	lockMerchant = `SELECT version FROM merchants WHERE id = 'M-4' FOR UPDATE`
	lockDispute  = `SELECT * FROM disputes WHERE id = $1 FOR UPDATE`
	readCredits  = `SELECT * FROM early_credits WHERE dispute_id = $1 ORDER BY place`
	readDispute  = `SELECT * FROM disputes WHERE id = $1`
	writeDispute = `UPDATE disputes SET reason = $2, version = version + 1 WHERE id = $1`

	readWithVersion = `
		SELECT d.version, d.*, c.* FROM disputes d LEFT JOIN early_credits c ON c.dispute_id = d.id
		WHERE d.id = $1 ORDER BY c.place`
	readWithMerchant = `
		SELECT m.version, d.*, c.* FROM merchants m JOIN disputes d ON d.merchant_id = m.id LEFT JOIN early_credits c ON c.dispute_id = d.id
		WHERE d.id = $1 ORDER BY c.place`
	writeIfSame = `
		UPDATE disputes SET reason = $2, version = version + 1 WHERE id = $1 AND version = $3`
	writeIfMerchantSame = `
		WITH unit AS (UPDATE merchants SET version = version + 1 WHERE id = 'M-4' AND version = $3 RETURNING id)
		UPDATE disputes SET reason = $2, version = disputes.version + 1 FROM unit
		WHERE disputes.id = $1 AND disputes.merchant_id = unit.id`
)

// A way changes one dispute once.
type way struct {
	unit, how string
	change    func(ctx context.Context, pool *pgxpool.Pool, id, reason string) error
}

var ways = []way{
	{"dispute", "lock", withLock(lockDispute, readCredits)},
	{"merchant", "lock", withLock(lockMerchant, readDispute, readCredits)},
	{"dispute", "version", withVersion(readWithVersion, writeIfSame)},
	{"merchant", "version", withVersion(readWithMerchant, writeIfMerchantSame)},
}

// withLock reads in one transaction, and the first query takes the lock.
func withLock(reads ...string) func(context.Context, *pgxpool.Pool, string, string) error {
	return func(ctx context.Context, pool *pgxpool.Pool, id, reason string) error {
		return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			for _, sql := range reads {
				args := []any{id}
				if sql == lockMerchant {
					args = nil
				}
				if _, err := tx.Exec(ctx, sql, args...); err != nil {
					return err
				}
			}
			_, err := tx.Exec(ctx, writeDispute, id, reason)
			return err
		})
	}
}

var again atomic.Int64 // how often a version was out of date

// withVersion locks nothing while it decides. When it writes, it says which version it
// has read. If there is a newer one by now, it starts again.
func withVersion(read, write string) func(context.Context, *pgxpool.Pool, string, string) error {
	return func(ctx context.Context, pool *pgxpool.Pool, id, reason string) error {
		for {
			rows, err := pool.Query(ctx, read, id)
			if err != nil {
				return err
			}
			version, err := pgx.CollectOneRow(rows, func(row pgx.CollectableRow) (int64, error) {
				values, err := row.Values()
				if err != nil {
					return 0, err
				}
				return values[0].(int64), nil
			})
			if err != nil {
				return err
			}
			tag, err := pool.Exec(ctx, write, id, reason, version)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 1 {
				return nil
			}
			again.Add(1)
		}
	}
}

func main() {
	runs := flag.Int("runs", 5, "how many runs of each kind")
	each := flag.Duration("each", time.Second, "how long one run takes")
	trip := flag.Duration("trip", 500*time.Microsecond, "the trip to a database on another computer, in the second table")
	flag.Parse()
	if err := measure(context.Background(), *runs, *each, *trip); err != nil {
		log.Fatal(err)
	}
}

func measure(ctx context.Context, runs int, each, trip time.Duration) (err error) {
	server, err := pgserver.New()
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, server.Close()) }()
	fmt.Printf("One merchant, and each writer changes a dispute of its own. %d runs of %v for each line,\n", runs, each)
	fmt.Println("10 connections; the median run, and the range.")
	fmt.Println("typical: half of the changes were faster than this, in the median run")
	fmt.Println("slowest: one of 100 changes took longer than this, in the median run")
	fmt.Println("again:   how often a change started again, for each 100 that were kept")
	for i, t := range []time.Duration{0, trip} {
		if i == 0 {
			fmt.Println("\nThe database is on the same computer.")
		} else {
			fmt.Printf("\nEvery question to the database takes at least %v longer, as over a network.\n", t)
		}
		pool, err := server.Pool(ctx, t)
		if err != nil {
			return err
		}
		if i == 0 {
			if _, err := pool.Exec(ctx, table); err != nil {
				return err
			}
		}
		if err := compare(ctx, pool, runs, each); err != nil {
			return err
		}
		pool.Close()
	}
	return nil
}

func compare(ctx context.Context, pool *pgxpool.Pool, runs int, each time.Duration) error {
	fmt.Printf("%-11s %-10s %-8s %-25s %-9s %-9s %s\n", "", "unit", "by", "changes per second", "typical", "slowest", "again")
	for _, writers := range []int{1, 8, 50} {
		rows, _ := pool.Query(ctx, `
			INSERT INTO disputes (merchant_id, payment_id, amount_cents, currency, reason, status, opened_at, evidence_due_at)
			SELECT 'M-4', 'P-' || n, 4250, 'USD', 'goods_not_received', 'needs_evidence', now(), now() + interval '7 days'
			FROM generate_series(1, $1) AS n RETURNING id`, writers)
		ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		if _, err := pool.Exec(ctx, `
			INSERT INTO early_credits (dispute_id, id, amount_cents, currency, given_at)
			SELECT id, 'F-301', 2000, 'USD', now() FROM unnest($1::text[]) AS id`, ids); err != nil {
			return err
		}
		if _, err := pool.Exec(ctx, `VACUUM ANALYZE`); err != nil {
			return err
		}
		results, reported := make([]result, len(ways)), 0
		for run := range runs + 1 {
			for i, w := range ways { // they take turns, so that a busy minute hits all four
				before := again.Load()
				took, err := write(ctx, pool, w, ids, each)
				if err != nil {
					return fmt.Errorf("%s, %s: %w", w.unit, w.how, err)
				}
				reported += len(took)
				if run > 0 { // the first run fills the pool
					results[i].add(took, each, again.Load()-before)
				}
			}
		}
		// Each change raised the version of a dispute, so the rows know how many were kept.
		var kept int
		if err := pool.QueryRow(ctx, `SELECT sum(version - 1)::int FROM disputes WHERE id = ANY($1)`, ids).Scan(&kept); err != nil {
			return err
		}
		if kept != reported {
			return fmt.Errorf("%d changes were reported, and %d were kept", reported, kept)
		}
		name := strconv.Itoa(writers) + " writers"
		if writers == 1 {
			name = "1 writer"
		}
		for i, w := range ways {
			r := results[i]
			fmt.Printf("%-11s %-10s %-8s %-25s %-9s %-9s %s\n", name, w.unit, w.how, spread(r.perSecond), ms(r.typical), ms(r.slowest), spread(r.again))
		}
	}
	return nil
}

type result struct{ perSecond, again, typical, slowest []float64 }

func (r *result) add(took []time.Duration, each time.Duration, again int64) {
	slices.Sort(took)
	r.perSecond = append(r.perSecond, float64(len(took))/each.Seconds())
	r.again = append(r.again, 100*float64(again)/float64(len(took)))
	r.typical = append(r.typical, float64(took[len(took)/2].Microseconds())/1000)
	r.slowest = append(r.slowest, float64(took[len(took)*99/100].Microseconds())/1000)
}

func spread(all []float64) string {
	slices.Sort(all)
	return fmt.Sprintf("%.0f (%.0f to %.0f)", all[len(all)/2], all[0], all[len(all)-1])
}

func ms(all []float64) string {
	slices.Sort(all)
	return fmt.Sprintf("%.1f ms", all[len(all)/2])
}

// write lets one writer work on each dispute for a while. It returns how long each
// change took, from the first question to the answer that it's kept.
func write(ctx context.Context, pool *pgxpool.Pool, w way, ids []string, each time.Duration) (all []time.Duration, err error) {
	var mu sync.Mutex
	var writers sync.WaitGroup
	end := time.Now().Add(each)
	for i, id := range ids {
		writers.Go(func() {
			reason := "from writer " + strconv.Itoa(i)
			var took []time.Duration
			var failed error
			for failed == nil {
				begin := time.Now()
				if begin.After(end) {
					break
				}
				failed = w.change(ctx, pool, id, reason)
				took = append(took, time.Since(begin))
			}
			mu.Lock()
			defer mu.Unlock()
			all, err = append(all, took...), errors.Join(err, failed)
		})
	}
	writers.Wait()
	return all, err
}
