// Cost measures what "saved" costs: how long one call of Add takes, from memory to
// a commit that waits until the drive itself has the data.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"runtime"
	"slices"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/disputes"
	"meridian/internal/disputes/memstore"
	"meridian/internal/disputes/pgstore"
	"meridian/measure/pgserver"
)

func main() {
	runs := flag.Int("runs", 5, "how many runs of each kind")
	each := flag.Duration("each", time.Second, "how long one run takes")
	flag.Parse()
	if err := measure(*runs, *each); err != nil {
		log.Fatal(err)
	}
}

func measure(runs int, each time.Duration) error {
	fmt.Printf("%d runs of %v for each line, and a tenth of that in memory; the median run, and the range\n\n", runs, each)
	fmt.Printf("%-34s %7s  %-28s %s\n", "", "clients", "one Add", "disputes per second")
	for _, clients := range []int{1, 8} {
		// A new store for each run, and short runs, because it would fill the memory.
		if err := show("in memory", clients, runs, each/10, func() disputes.Store { return memstore.New() }); err != nil {
			return err
		}
	}
	kinds := []struct {
		name     string
		settings []string
	}{
		{"commit doesn't wait", []string{"synchronous_commit=off"}},
		{"commit waits (the default)", nil},
	}
	if runtime.GOOS == "darwin" {
		// Only a Mac has this one. Elsewhere the default already asks the drive.
		kinds = append(kinds, struct {
			name     string
			settings []string
		}{"commit waits for the drive too", []string{"wal_sync_method=fsync_writethrough"}})
	}
	for _, kind := range kinds {
		if err := postgres(kind.name, kind.settings, runs, each); err != nil {
			return fmt.Errorf("%s: %w", kind.name, err)
		}
	}
	return nil
}

func postgres(name string, settings []string, runs int, each time.Duration) (err error) {
	ctx := context.Background()
	server, err := pgserver.New(settings...)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, server.Close()) }()
	address, err := server.Database("cost")
	if err != nil {
		return err
	}
	for _, clients := range []int{1, 8} {
		if err := server.Exec("cost", "SELECT pg_stat_reset_shared('wal')"); err != nil {
			return err
		}
		pool, err := pgxpool.New(ctx, address)
		if err != nil {
			return err
		}
		if err := pgstore.Migrate(ctx, pool); err != nil {
			return err
		}
		err = show(name, clients, runs, each, func() disputes.Store { return pgstore.New(pool) })
		pool.Close() // a connection that ends hands in its statistics
		if err != nil {
			return err
		}
		conn, err := server.Connect("cost")
		if err != nil {
			return err
		}
		var commits, syncs int64
		err = conn.QueryRow(ctx, "SELECT (SELECT count(*) FROM disputes), (SELECT wal_sync FROM pg_stat_wal)").Scan(&commits, &syncs)
		if err := errors.Join(err, conn.Close(ctx)); err != nil {
			return err
		}
		if len(settings) > 0 && syncs > 0 && settings[0] != "synchronous_commit=off" {
			fmt.Printf("%-34s %7s  %.1f disputes for each time that the log was flushed\n", "", "", float64(commits)/float64(syncs))
		}
		if err := server.Exec("cost", "TRUNCATE disputes"); err != nil {
			return err
		}
	}
	return nil
}

func show(name string, clients, runs int, each time.Duration, open func() disputes.Store) error {
	var medians, perSecond []float64
	for run := range runs + 1 {
		times, err := add(open(), clients, each)
		if err != nil {
			return err
		}
		if run == 0 {
			continue // the first run fills the pool
		}
		slices.Sort(times)
		medians = append(medians, float64(times[len(times)/2])/float64(time.Microsecond))
		perSecond = append(perSecond, float64(len(times))/each.Seconds())
	}
	slices.Sort(medians)
	slices.Sort(perSecond)
	m, last := runs/2, runs-1
	fmt.Printf("%-34s %7d  %-28s %.0f (%.0f to %.0f)\n", name, clients,
		fmt.Sprintf("%.1f µs (%.1f to %.1f)", medians[m], medians[0], medians[last]),
		perSecond[m], perSecond[0], perSecond[last])
	return nil
}

// add opens disputes for a while and returns how long each call took.
func add(store disputes.Store, clients int, each time.Duration) (all []time.Duration, err error) {
	d := disputes.Dispute{MerchantID: "M-4", PaymentID: "P-88", AmountCents: 4250, Currency: "USD", Reason: "goods_not_received",
		Status: disputes.NeedsEvidence, OpenedAt: time.Now(), EvidenceDueAt: time.Now().Add(disputes.EvidenceWindow)}
	var (
		mu sync.Mutex
		wg sync.WaitGroup
	)
	end := time.Now().Add(each)
	for range clients {
		wg.Go(func() {
			var times []time.Duration
			var failed error
			for failed == nil {
				begin := time.Now()
				if begin.After(end) {
					break
				}
				_, failed = store.Add(context.Background(), d)
				times = append(times, time.Since(begin))
			}
			mu.Lock()
			defer mu.Unlock()
			all, err = append(all, times...), errors.Join(err, failed)
		})
	}
	wg.Wait()
	return all, err
}
