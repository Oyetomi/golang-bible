// Size measures what 100,000 disputes take on disk in both designs, and what the
// worklist costs in each of them.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/sourced"
	"meridian/measure/made"
)

func main() {
	n := flag.Int("disputes", 100_000, "how many disputes")
	runs := flag.Int("runs", 7, "how often each list is asked for")
	flag.Parse()
	if err := measure(context.Background(), *n, *runs); err != nil {
		log.Fatal(err)
	}
}

func measure(ctx context.Context, n, runs int) error {
	pool, remove, err := made.Database(ctx)
	if err != nil {
		return err
	}
	defer remove()
	start := time.Now()
	events, err := made.Fill(ctx, pool, n)
	if err != nil {
		return err
	}
	fmt.Printf("%d disputes, %d events, %.2f for each dispute (written in %.0f s, one Append for each event)\n",
		n, events, float64(events)/float64(n), time.Since(start).Seconds())
	rows, err := pool.Query(ctx, `
		SELECT version, count(*) FROM (SELECT max(version) AS version FROM dispute_events GROUP BY dispute_id) AS d
		GROUP BY version ORDER BY version`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var version, count int
		if err := rows.Scan(&version, &count); err != nil {
			return err
		}
		fmt.Printf("  lists of %d: %6d\n", version, count)
	}
	if err := rows.Err(); err != nil {
		return err
	}

	fmt.Printf("\non disk, in MB of 1,000,000 bytes\n%-34s %8s %8s %8s   %s\n", "", "table", "indexes", "together", "bytes for one dispute")
	var row, list int64
	for _, t := range []struct {
		label, name string
		sum         *int64
	}{
		{"one row for each dispute", "dispute_rows", &row},
		{"the events", "dispute_events", &list},
		{"the worklist, made from events", "disputes_waiting", nil},
	} {
		var table, indexes int64
		if err := pool.QueryRow(ctx, `SELECT pg_table_size($1::text::regclass), pg_indexes_size($1::text::regclass)`, t.name).Scan(&table, &indexes); err != nil {
			return err
		}
		if t.sum != nil {
			*t.sum = table + indexes
		}
		fmt.Printf("%-34s %8.1f %8.1f %8.1f   %d\n", t.label, mb(table), mb(indexes), mb(table+indexes), (table+indexes)/int64(n))
	}
	fmt.Printf("the events take %.1f times as much as the rows\n", float64(list)/float64(row))

	fmt.Printf("\nthe ten disputes that run out next, %d runs: the median, then the fastest and the slowest\n", runs)
	store := sourced.New(pool, func() time.Time { return made.Today })
	var fromRows, fromList, fromEvents []sourced.ID
	for _, way := range []struct {
		label string
		runs  int
		ask   func() error
	}{
		{"from the rows", runs, func() (err error) {
			fromRows, err = ids(ctx, pool, `SELECT id FROM dispute_rows WHERE status = 'needs_evidence' ORDER BY evidence_due_at, id LIMIT 10`)
			return err
		}},
		{"from the worklist", runs, func() error {
			all, err := store.Waiting(ctx, 10)
			fromList = nil
			for _, w := range all {
				fromList = append(fromList, w.ID)
			}
			return err
		}},
		{"from the events, in SQL", runs, func() (err error) {
			fromEvents, err = ids(ctx, pool, waitingSQL)
			return err
		}},
	} {
		took, err := made.Take(way.runs, way.ask)
		if err != nil {
			return err
		}
		fmt.Printf("%-34s %v\n", way.label, took)
	}
	if fmt.Sprint(fromRows) != fmt.Sprint(fromList) || fmt.Sprint(fromRows) != fmt.Sprint(fromEvents) {
		return errors.New("the three lists aren't the same")
	}
	fmt.Println("all three answers are the same")

	const rebuilds = 5
	took, err := made.Take(rebuilds, func() error { return store.RebuildWaiting(ctx) })
	if err != nil {
		return err
	}
	fmt.Printf("\nRebuildWaiting, %d runs, during which nobody can add an event:\n%-34s %v\n", rebuilds, "", took)
	return nil
}

// waitingSQL finds the waiting disputes without a table for them. It has to look at
// the last event of every dispute that there has ever been.
const waitingSQL = `
SELECT dispute_id FROM (
	SELECT DISTINCT ON (dispute_id) dispute_id, name, data FROM dispute_events
	WHERE name <> 'early_credit_given'
	ORDER BY dispute_id, version DESC
) AS last
WHERE name IN ('dispute_opened', 'second_round_opened')
ORDER BY (data->>'evidence_due_at')::timestamptz, dispute_id LIMIT 10`

func ids(ctx context.Context, pool *pgxpool.Pool, sql string) ([]sourced.ID, error) {
	rows, err := pool.Query(ctx, sql)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var all []sourced.ID
	for rows.Next() {
		var id sourced.ID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		all = append(all, id)
	}
	return all, rows.Err()
}

func mb(bytes int64) float64 { return float64(bytes) / 1e6 }
