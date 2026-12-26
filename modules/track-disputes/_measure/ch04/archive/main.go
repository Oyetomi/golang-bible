// Archive measures what a million closed disputes cost the ten thousand that are
// open, and what three ways of putting them aside cost.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/disputes/pgstore"
	"meridian/measure/pgserver"
)

func main() {
	closed := flag.Int("closed", 1_000_000, "closed disputes")
	open := flag.Int("open", 10_000, "open disputes")
	runs := flag.Int("runs", 5, "runs of each query, 100 queries each")
	flag.Parse()
	if err := measure(*closed, *open, *runs); err != nil {
		log.Fatal(err)
	}
}

const (
	// 100 merchants. The closed ones are older. Every row gets the version 2, as if
	// it had been changed once.
	fill = `INSERT INTO disputes (merchant_id, payment_id, amount_cents, currency, reason, status, opened_at, evidence_due_at, closed_at, version)
		SELECT 'M-' || n % 100, 'P-' || n, 4250, 'USD', 'goods_not_received', @status,
		       now() - @days * interval '1 day' + n * interval '1 second', now() + interval '7 days',
		       CASE WHEN @status = 'accepted' THEN now() - interval '100 days' END, 2
		FROM generate_series(1, @count::int) n`
	list = `SELECT * FROM disputes WHERE merchant_id = 'M-4' AND closed_at IS NULL ORDER BY opened_at LIMIT 50`
	one  = `SELECT * FROM disputes WHERE id = 'D-1000004'`
)

func measure(closed, opened, runs int) (err error) {
	ctx := context.Background()
	server, err := pgserver.New()
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, server.Close()) }()
	address, err := server.Database("archive")
	if err != nil {
		return err
	}
	pool, err := pgxpool.New(ctx, address)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := pgstore.Migrate(ctx, pool); err != nil {
		return err
	}
	for _, a := range []pgx.NamedArgs{
		{"status": "accepted", "days": 400, "count": closed},
		{"status": "needs_evidence", "days": 6, "count": opened},
	} {
		if _, err := pool.Exec(ctx, fill, a); err != nil {
			return err
		}
	}
	do := func(sql string) (time.Duration, error) {
		begin := time.Now()
		_, err := pool.Exec(ctx, sql)
		return time.Since(begin), err
	}
	size := func(name string) (text string) {
		if err := pool.QueryRow(ctx, "SELECT pg_size_pretty(pg_relation_size($1::regclass))", name).Scan(&text); err != nil {
			text = err.Error()
		}
		return text
	}
	row := func(name, index string) error {
		if _, err := do("VACUUM ANALYZE disputes"); err != nil {
			return err
		}
		var cells []string
		for _, sql := range []string{list, one} {
			t, err := ask(ctx, pool, sql, runs)
			if err != nil {
				return err
			}
			cells = append(cells, t)
		}
		fmt.Printf("%-34s %-10s %-28s %s\n", name, index, cells[0], cells[1])
		return nil
	}

	fmt.Printf("%d closed disputes, %d open ones, 100 merchants; the table is %s\n", closed, opened, size("disputes"))
	fmt.Printf("%d runs of 100 queries; the median query of the median run, and the range of the runs\n\n", runs)
	fmt.Printf("%-34s %-10s %-28s %s\n", "", "index", "the open disputes of M-4", "one dispute by its id")
	if err := row("no index for the list", "none"); err != nil {
		return err
	}
	const name = "disputes_of_merchant"
	if _, err := do("CREATE INDEX " + name + " ON disputes (merchant_id, opened_at)"); err != nil {
		return err
	}
	if err := row("an index of all rows", size(name)); err != nil {
		return err
	}
	if _, err := do("DROP INDEX " + name); err != nil {
		return err
	}
	if _, err := do("CREATE INDEX " + name + " ON disputes (merchant_id, opened_at) WHERE closed_at IS NULL"); err != nil {
		return err
	}
	if err := row("an index of the open rows", size(name)); err != nil {
		return err
	}

	// A table of its own. Each step moves a small number, so that no transaction is long.
	if _, err := do("CREATE TABLE closed_disputes (LIKE disputes INCLUDING ALL)"); err != nil {
		return err
	}
	begin, steps, longest := time.Now(), 0, time.Duration(0)
	for {
		start := time.Now()
		tag, err := pool.Exec(ctx, `
			WITH old AS (
			    DELETE FROM disputes WHERE id IN (
			        SELECT id FROM disputes WHERE closed_at < now() - interval '90 days' LIMIT 10000)
			    RETURNING *)
			INSERT INTO closed_disputes SELECT * FROM old`)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			break
		}
		steps, longest = steps+1, max(longest, time.Since(start))
	}
	moved := time.Since(begin)
	if err := row("the closed rows in another table", size(name)); err != nil {
		return err
	}
	fmt.Printf("\nmoving them took %.1f s, in %d steps; the longest step took %.1f s\n", moved.Seconds(), steps, longest.Seconds())
	fmt.Printf("the old table is still %s, and the new one is %s\n", size("disputes"), size("closed_disputes"))
	return nil
}

// ask runs a query 100 times in each run.
func ask(ctx context.Context, pool *pgxpool.Pool, sql string, runs int) (string, error) {
	var medians []float64
	for range runs {
		var times []float64
		for range 100 {
			begin := time.Now()
			rows, err := pool.Query(ctx, sql)
			if err != nil {
				return "", err
			}
			for rows.Next() {
			}
			if err := rows.Err(); err != nil {
				return "", err
			}
			times = append(times, float64(time.Since(begin))/float64(time.Millisecond))
		}
		slices.Sort(times)
		medians = append(medians, times[50])
	}
	slices.Sort(medians)
	return fmt.Sprintf("%.2f ms (%.2f to %.2f)", medians[runs/2], medians[0], medians[runs-1]), nil
}
