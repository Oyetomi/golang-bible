// Price measures what it costs to book the hold, and where. Each writer opens disputes
// for one merchant, one after the other, in three ways: without books, with the hold in
// the transaction of the dispute, and with the hold in a second transaction after it.
//
// run.sh puts cmd/disputesd/books.go beside this file, so the hook is the real one.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"slices"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/disputes"
	"meridian/internal/disputes/pgstore"
	"meridian/internal/ledger"
	"meridian/measure/pgserver"
)

var ways = []struct {
	name string
	open func(pool *pgxpool.Pool) func(context.Context, disputes.Dispute) error
}{
	{"no books", func(pool *pgxpool.Pool) func(context.Context, disputes.Dispute) error {
		store := pgstore.New(pool)
		return func(ctx context.Context, d disputes.Dispute) error {
			_, err := store.Add(ctx, d)
			return err
		}
	}},
	{"in one transaction", func(pool *pgxpool.Pool) func(context.Context, disputes.Dispute) error {
		store := pgstore.New(pool, book)
		return func(ctx context.Context, d disputes.Dispute) error {
			_, err := store.Add(ctx, d)
			return err
		}
	}},
	{"in a second one", func(pool *pgxpool.Pool) func(context.Context, disputes.Dispute) error {
		store := pgstore.New(pool)
		return func(ctx context.Context, d disputes.Dispute) error {
			kept, err := store.Add(ctx, d)
			if err != nil {
				return err
			}
			return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error { return book(ctx, tx, disputes.Dispute{}, kept) })
		}
	}},
}

func main() {
	runs := flag.Int("runs", 5, "how many runs of each kind")
	each := flag.Duration("each", 2*time.Second, "how long one run takes")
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
	fmt.Printf("Writers open disputes for one merchant. %d runs of %v for each line, 10 connections.\n", runs, each)
	fmt.Println("A run of each way follows a run of the one before, so that all of them see the same machine.")
	fmt.Println("The median run, and the range. Typical: half of the disputes were kept faster, in the median run.")
	d, err := disputes.Open(disputes.Details{MerchantID: "M-4", PaymentID: "P-88", AmountMinor: 4250, Currency: "USD", Reason: "goods_not_received"}, time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC))
	if err != nil {
		return err
	}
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
		if err := ledger.Migrate(ctx, pool); err != nil {
			return err
		}
		fmt.Printf("%-20s %8s %11s %16s %11s\n", "", "writers", "disputes/s", "range", "typical")
		for _, writers := range []int{1, 10} {
			results := make([][]result, len(ways))
			for run := range runs + 1 {
				for i, w := range ways {
					r, err := one(ctx, w.open(pool), d, writers, each)
					if err != nil {
						return err
					}
					if run > 0 { // the first round only warms up
						results[i] = append(results[i], r)
					}
				}
			}
			for i, w := range ways {
				rs := results[i]
				slices.SortFunc(rs, func(a, b result) int { return int(a.rate) - int(b.rate) })
				m := rs[len(rs)/2]
				fmt.Printf("%-20s %8d %11.0f %7.0f to %5.0f %8.2f ms\n", w.name, writers, m.rate, rs[0].rate, rs[len(rs)-1].rate, float64(m.typical.Microseconds())/1000)
			}
		}
		pool.Close()
	}
	return nil
}

type result struct {
	rate    float64
	typical time.Duration
}

func one(ctx context.Context, open func(context.Context, disputes.Dispute) error, d disputes.Dispute, writers int, each time.Duration) (result, error) {
	took, broken := make([][]time.Duration, writers), make([]error, writers)
	var wg sync.WaitGroup
	begin := time.Now()
	for i := range writers {
		wg.Go(func() {
			for time.Since(begin) < each {
				t := time.Now()
				if err := open(ctx, d); err != nil {
					broken[i] = err
					return
				}
				took[i] = append(took[i], time.Since(t))
			}
		})
	}
	wg.Wait()
	all := slices.Concat(took...)
	if err := errors.Join(broken...); err != nil || len(all) == 0 {
		return result{}, errors.Join(err, errors.New("no dispute was opened"))
	}
	slices.Sort(all)
	return result{float64(len(all)) / time.Since(begin).Seconds(), all[len(all)/2]}, nil
}
