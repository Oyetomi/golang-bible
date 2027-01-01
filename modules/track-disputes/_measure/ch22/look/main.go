// Command look measures what it costs to look for chases that are due, when nearly none
// are, among a few and among very many.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/chase"
	"meridian/measure/pgserver"
)

var now = time.Date(2027, time.March, 8, 9, 0, 0, 0, time.UTC)

func main() {
	s, err := pgserver.New()
	if err != nil {
		log.Fatal(err)
	}
	defer s.Close()
	if len(os.Args) > 1 && os.Args[1] == "version" {
		if err := version(context.Background(), s); err != nil {
			log.Print(err)
		}
		return
	}
	fmt.Print("one look, when nothing is due: the median of 2,000, and the range that holds 98 of 100\n\n")
	fmt.Printf("%12s %14s %22s %16s\n", "open rounds", "median", "range", "size of index")
	for i, n := range []int{1_000, 100_000, 1_000_000} {
		if err := measure(context.Background(), s, i, n); err != nil {
			log.Print(err)
			return
		}
	}
}

func version(ctx context.Context, s *pgserver.Server) error {
	address, err := s.Database("ch22_version")
	if err != nil {
		return err
	}
	pool, err := pgxpool.New(ctx, address)
	if err != nil {
		return err
	}
	defer pool.Close()
	var v string
	if err := pool.QueryRow(ctx, `SHOW server_version`).Scan(&v); err != nil {
		return err
	}
	fmt.Println(v)
	return nil
}

func measure(ctx context.Context, s *pgserver.Server, i, n int) error {
	address, err := s.Database(fmt.Sprintf("ch22_look_%d", i))
	if err != nil {
		return err
	}
	pool, err := pgxpool.New(ctx, address)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := chase.Migrate(ctx, pool); err != nil {
		return err
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO chases (dispute, round, merchant, due_at, answer_by, state, since, wake_at)
		SELECT 'D-' || n, 1, 'M-4', at, at + interval '3 days', 'reminded', at - interval '2 days', at
		FROM (SELECT n, $2::timestamptz + n * interval '600 seconds' * 1000 / $1::int AS at FROM generate_series(1, $1::int) n) t`, n, now); err != nil {
		return err
	}
	if _, err := pool.Exec(ctx, `VACUUM ANALYZE chases`); err != nil {
		return err
	}
	keeper := chase.NewKeeper(pool, func(context.Context, pgx.Tx, chase.Chase, chase.Order) error { return nil })
	took := make([]time.Duration, 2_100)
	for j := range took {
		start := time.Now()
		if found, err := keeper.WakeNext(ctx, now); err != nil || found {
			return fmt.Errorf("a look found something (%v), or failed: %w", found, err)
		}
		took[j] = time.Since(start)
	}
	took = took[100:] // the first ones warm up
	slices.Sort(took)
	var size string
	if err := pool.QueryRow(ctx, `SELECT pg_size_pretty(pg_relation_size('chases_next'))`).Scan(&size); err != nil {
		return err
	}
	low, mid, high := took[len(took)/100], took[len(took)/2], took[len(took)*99/100]
	fmt.Printf("%12d %14v %10v to %8v %16s\n", n, mid.Round(time.Microsecond), low.Round(time.Microsecond), high.Round(time.Microsecond), size)
	return nil
}
