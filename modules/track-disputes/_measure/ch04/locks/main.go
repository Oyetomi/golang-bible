// Locks compares the two ways to let only one change happen at a time: a row lock,
// which makes the others wait, and a version, which makes them start again.
//
// Each writer changes a dispute, and as soon as that is kept, it does it again.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/disputes"
	"meridian/internal/disputes/pgstore"
	"meridian/measure/pgserver"
	"meridian/measure/stores"
)

func main() {
	runs := flag.Int("runs", 5, "how many runs of each kind")
	each := flag.Duration("each", time.Second, "how long one run takes")
	trip := flag.Duration("trip", 500*time.Microsecond, "the trip to a database on another computer, in the second table")
	flag.Parse()
	if err := measure(*runs, *each, *trip); err != nil {
		log.Fatal(err)
	}
}

func measure(runs int, each, trip time.Duration) (err error) {
	server, err := pgserver.New()
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, server.Close()) }()
	address, err := server.Database("locks")
	if err != nil {
		return err
	}
	fmt.Printf("%d runs of %v for each line, 10 connections; the median run, and the range\n", runs, each)
	fmt.Println("again: how often the change ran again, for each 100 that were kept")
	fmt.Println("slowest: the change that took longest, in the median run")
	fmt.Println("no change was lost: the versions of the rows add up to the changes that were reported")
	fmt.Println("\nthe database is on the same computer")
	if err := table(address, 0, runs, each); err != nil {
		return err
	}
	fmt.Printf("\nevery question to the database takes at least %v longer, as over a network\n", trip)
	return table(address, trip, runs, each)
}

func table(address string, trip time.Duration, runs int, each time.Duration) error {
	ctx := context.Background()
	cfg, err := pgxpool.ParseConfig(address)
	if err != nil {
		return err
	}
	cfg.MaxConns = 10 // as in cmd/disputesd
	if trip > 0 {
		cfg.ConnConfig.DialFunc = func(ctx context.Context, network, addr string) (net.Conn, error) {
			conn, err := new(net.Dialer).DialContext(ctx, network, addr)
			return farAway{conn, trip}, err
		}
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := pgstore.Migrate(ctx, pool); err != nil {
		return err
	}

	locked, versions := pgstore.New(pool), &stores.Versions{Store: pgstore.New(pool), Pool: pool}
	fmt.Printf("%-26s %-9s %-26s %-22s %s\n", "", "", "changes per second", "again", "slowest")
	for _, c := range []struct {
		name             string
		writers, targets int
	}{{"1 writer, 1 dispute", 1, 1}, {"50 writers, 1 dispute", 50, 1}, {"50 writers, 50 disputes", 50, 50}} {
		ids := make([]string, c.targets)
		for i := range ids {
			d, err := locked.Add(ctx, disputes.Dispute{MerchantID: "M-4", PaymentID: "P-88", AmountCents: 4250, Currency: "USD", Reason: "goods_not_received",
				Status: disputes.NeedsEvidence, OpenedAt: time.Now(), EvidenceDueAt: time.Now().Add(disputes.EvidenceWindow)})
			if err != nil {
				return err
			}
			ids[i] = d.ID
		}
		// The two take turns, so that a busy minute on this computer hits both.
		results := map[string]*result{"row lock": {}, "version": {}}
		reported := 0
		for run := range runs + 1 {
			for name, store := range map[string]disputes.Store{"row lock": locked, "version": versions} {
				before := versions.Again.Load()
				took, err := write(store, c.writers, ids, each)
				if err != nil {
					return fmt.Errorf("%s, %s: %w", c.name, name, err)
				}
				reported += len(took)
				if run > 0 { // the first run fills the pool
					results[name].add(took, each, versions.Again.Load()-before)
				}
			}
		}
		// Each change raised a version by one, so the rows know how many were kept.
		for _, id := range ids {
			d, err := locked.Get(ctx, disputes.Caller{Staff: true}, id)
			if err != nil {
				return err
			}
			reported -= int(d.Version - 1)
		}
		if reported != 0 {
			return fmt.Errorf("%s: %d changes were reported as kept, and aren't", c.name, reported)
		}
		for _, name := range []string{"row lock", "version"} {
			r := results[name]
			fmt.Printf("%-26s %-9s %-26s %-22s %s\n", c.name, name, r.speed(), r.retries(), r.wait())
		}
	}
	return nil
}

type result struct {
	perSecond, again []float64
	slowest          []time.Duration
}

func (r *result) add(took []time.Duration, each time.Duration, again int64) {
	r.perSecond = append(r.perSecond, float64(len(took))/each.Seconds())
	r.again = append(r.again, 100*float64(again)/float64(len(took)))
	r.slowest = append(r.slowest, slices.Max(took))
}

func (r *result) speed() string   { return spread(r.perSecond, "%.0f") }
func (r *result) retries() string { return spread(r.again, "%.0f") }
func (r *result) wait() string {
	slices.Sort(r.slowest)
	return strconv.Itoa(int(r.slowest[len(r.slowest)/2].Milliseconds())) + " ms"
}

func spread(all []float64, format string) string {
	slices.Sort(all)
	return fmt.Sprintf(format+" ("+format+" to "+format+")", all[len(all)/2], all[0], all[len(all)-1])
}

// write lets the writers work for a while and returns how long each change took.
func write(store disputes.Store, writers int, ids []string, each time.Duration) (all []time.Duration, err error) {
	var (
		mu sync.Mutex
		wg sync.WaitGroup
	)
	end := time.Now().Add(each)
	for w := range writers {
		wg.Go(func() {
			id, reason := ids[w%len(ids)], "from writer "+strconv.Itoa(w)
			var took []time.Duration
			var failed error
			for failed == nil {
				begin := time.Now()
				if begin.After(end) {
					break
				}
				_, failed = store.Update(context.Background(), disputes.Caller{Staff: true}, id, func(d *disputes.Dispute) error {
					d.Reason = reason
					return nil
				})
				took = append(took, time.Since(begin))
			}
			mu.Lock()
			defer mu.Unlock()
			all, err = append(all, took...), errors.Join(err, failed)
		})
	}
	wg.Wait()
	return all, err
}

// farAway is a connection whose questions take longer to arrive.
type farAway struct {
	net.Conn
	trip time.Duration
}

func (c farAway) Write(b []byte) (int, error) {
	time.Sleep(c.trip)
	return c.Conn.Write(b)
}
