// Slow measures what everybody else waits for, when the function that is given to
// Update does something slow. Here it sleeps, in the place of a question to
// another company's service.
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

	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/disputes"
	"meridian/internal/disputes/pgstore"
	"meridian/measure/pgserver"
)

var staff = disputes.Caller{Staff: true}

func main() {
	runs := flag.Int("runs", 5, "how many runs of each line")
	outside := flag.Duration("outside", 200*time.Millisecond, "how long the other service takes")
	flag.Parse()
	if err := measure(*runs, *outside); err != nil {
		log.Fatal(err)
	}
}

func measure(runs int, outside time.Duration) (err error) {
	ctx := context.Background()
	server, err := pgserver.New()
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, server.Close()) }()
	address, err := server.Database("slow")
	if err != nil {
		return err
	}
	pool, err := open(ctx, address, "10s") // as in cmd/disputesd
	if err != nil {
		return err
	}
	defer pool.Close()
	store := pgstore.New(pool)
	for range 2 { // D-1, which is busy, and D-2, which has nothing to do with it
		if _, err := store.Add(ctx, dispute()); err != nil {
			return err
		}
	}

	fmt.Printf("the other service takes %v; 10 connections; %d runs, the median and the range\n\n", outside, runs)
	fmt.Printf("%-34s %-10s %s\n", "changes of D-1 at the same moment", "it's asked", "how long somebody waits who only reads D-2")
	for _, c := range []struct {
		changes int
		inside  bool
	}{{1, true}, {9, true}, {10, true}, {20, true}, {20, false}} {
		var waits []time.Duration
		for range runs {
			wait, err := read(ctx, store, c.changes, c.inside, outside)
			if err != nil {
				return err
			}
			waits = append(waits, wait)
		}
		slices.Sort(waits)
		where := map[bool]string{true: "inside", false: "before"}[c.inside]
		fmt.Printf("%-34d %-10s %s (%s to %s)\n", c.changes, where, ms(waits[runs/2]), ms(waits[0]), ms(waits[runs-1]))
	}

	// And a function that takes longer than Postgres is ready to wait.
	impatient, err := open(ctx, address, "1s")
	if err != nil {
		return err
	}
	defer impatient.Close()
	begin := time.Now()
	_, failed := pgstore.New(impatient).Update(ctx, staff, "D-1", func(d *disputes.Dispute) error {
		time.Sleep(1500 * time.Millisecond)
		d.Reason = "too late"
		return nil
	})
	d, err := store.Get(ctx, staff, "D-1")
	if err != nil {
		return err
	}
	fmt.Printf("\nidle_in_transaction_session_timeout = 1s, and a function that takes 1.5s\nafter %.1fs, Update returned: %v\nwas the change kept? %t\n",
		time.Since(begin).Seconds(), failed, d.Reason == "too late")
	return nil
}

// read starts the changes, gives them a moment to get in line, and then takes the
// time of one Get for another dispute.
func read(ctx context.Context, store *pgstore.Store, changes int, inside bool, outside time.Duration) (time.Duration, error) {
	var wg sync.WaitGroup
	failed := make(chan error, changes)
	for range changes {
		wg.Go(func() {
			if !inside {
				time.Sleep(outside)
			}
			_, err := store.Update(ctx, staff, "D-1", func(*disputes.Dispute) error {
				if inside {
					time.Sleep(outside)
				}
				return nil
			})
			failed <- err
		})
	}
	time.Sleep(outside / 4)
	begin := time.Now()
	_, err := store.Get(ctx, staff, "D-2")
	took := time.Since(begin)
	wg.Wait()
	close(failed)
	for f := range failed {
		err = errors.Join(err, f)
	}
	return took, err
}

func open(ctx context.Context, address, idle string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(address)
	if err != nil {
		return nil, err
	}
	cfg.MaxConns = 10
	cfg.ConnConfig.RuntimeParams["idle_in_transaction_session_timeout"] = idle
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	return pool, pgstore.Migrate(ctx, pool)
}

func dispute() disputes.Dispute {
	return disputes.Dispute{MerchantID: "M-4", PaymentID: "P-88", AmountCents: 4250, Currency: "USD", Reason: "goods_not_received",
		Status: disputes.NeedsEvidence, OpenedAt: time.Now(), EvidenceDueAt: time.Now().Add(disputes.EvidenceWindow)}
}

func ms(d time.Duration) string {
	if d < 10*time.Millisecond {
		return fmt.Sprintf("%.1f ms", float64(d)/float64(time.Millisecond))
	}
	return fmt.Sprintf("%d ms", d.Milliseconds())
}
