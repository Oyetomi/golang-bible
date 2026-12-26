// Cost measures what the message costs the change that it tells about: one change of a
// dispute alone, with a row in the outbox, and with the row and the doorbell. Once with
// one writer, and once with 50 at the same moment, each with a dispute of its own.
//
// It does so on two servers: one with PostgreSQL's normal settings, where macOS doesn't
// wait for the drive, and one that waits until the drive has written the commit, as a
// server on Linux does.
package main

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/messaging"
	"meridian/internal/messaging/contracts"
	"meridian/internal/outbox"
	"meridian/measure/brokerd"
	"meridian/measure/pgserver"
)

const runs = 5

var check = brokerd.Check

func main() {
	fmt.Printf("medians of %d runs, with the range of the runs\n", runs)
	measure("commits don't wait for the drive")
	measure("commits wait for the drive", "wal_sync_method=fsync_writethrough")
}

func measure(says string, settings ...string) {
	ctx := context.Background()
	server, err := pgserver.New(settings...)
	check(err)
	defer server.Close()
	database, err := server.Database("cost")
	check(err)
	config, err := pgxpool.ParseConfig(database)
	check(err)
	config.MaxConns = 50
	pool, err := pgxpool.NewWithConfig(ctx, config)
	check(err)
	defer pool.Close()
	check(outbox.Migrate(ctx, pool))
	exec := func(sql string) {
		_, err := pool.Exec(ctx, sql)
		check(err)
	}
	exec(`CREATE TABLE dispute (id int PRIMARY KEY, status text NOT NULL, filler text NOT NULL)`)
	exec(`INSERT INTO dispute SELECT n, 'needs_evidence', repeat('x', 200) FROM generate_series(1, 50) AS n`)

	ways := []struct {
		says string
		also func(tx pgx.Tx, about string, m messaging.Message) error
	}{
		{"the change alone", func(pgx.Tx, string, messaging.Message) error { return nil }},
		{"with a row in the outbox", func(tx pgx.Tx, about string, m messaging.Message) error { return row(ctx, tx, about, m) }},
		{"with the row and the doorbell", func(tx pgx.Tx, about string, m messaging.Message) error { return outbox.Write(ctx, tx, about, m) }},
	}
	for _, writers := range []int{1, 50} {
		each, rate := make([][]float64, len(ways)), make([][]float64, len(ways))
		for range runs {
			for i, way := range ways {
				exec(`TRUNCATE outbox`)
				var mu sync.Mutex
				var all []time.Duration
				var wg sync.WaitGroup
				begin := time.Now()
				for n := range writers {
					wg.Go(func() {
						var times []time.Duration
						for time.Since(begin) < time.Second {
							t := time.Now()
							check(change(ctx, pool, n+1, way.also))
							times = append(times, time.Since(t))
						}
						mu.Lock()
						defer mu.Unlock()
						all = append(all, times...)
					})
				}
				wg.Wait()
				took := time.Since(begin).Seconds()
				slices.Sort(all)
				each[i] = append(each[i], float64(all[len(all)/2].Microseconds())/1000)
				rate[i] = append(rate[i], float64(len(all))/took)
			}
		}
		fmt.Printf("\n%s, %d at a time\n", says, writers)
		for i, way := range ways {
			fmt.Printf("  %-30s %-28s %s changes a second\n", way.says, middle("%.2f", each[i])+" ms", middle("%.0f", rate[i]))
		}
	}
}

// change is what the store does: it locks a dispute, reads it and writes it back.
func change(ctx context.Context, pool *pgxpool.Pool, id int, also func(pgx.Tx, string, messaging.Message) error) error {
	about := fmt.Sprintf("D-%d", id)
	m, err := messaging.NewEvent(ctx, contracts.EvidenceSent{DisputeID: about, MerchantID: "M-4"}, time.Now())
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		var status string
		if err := tx.QueryRow(ctx, `SELECT status FROM dispute WHERE id = $1 FOR UPDATE`, id).Scan(&status); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE dispute SET status = $2 WHERE id = $1`, id, status); err != nil {
			return err
		}
		return also(tx, about, m)
	})
}

// row is outbox.Write without the doorbell.
func row(ctx context.Context, tx pgx.Tx, about string, m messaging.Message) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO outbox (about, id, subject, happened_at, correlation_id, causation_id, data)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		about, m.ID, m.Subject, m.Time, m.CorrelationID, m.CausationID, m.Data)
	return err
}

func middle(format string, values []float64) string {
	slices.Sort(values)
	return fmt.Sprintf(format+" ("+format+" to "+format+")", values[len(values)/2], values[0], values[len(values)-1])
}
