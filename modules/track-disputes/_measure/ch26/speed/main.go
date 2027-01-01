// Command speed measures how many statements a second can be issued, with a sequence and
// with a locked row, by one program and by eight. Then it does some other work in the
// same transaction, before it takes the number and after.
package main

import (
	"context"
	"fmt"
	"log"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/statements"
	"meridian/measure/pgserver"
)

const (
	runs   = 5
	length = 2 * time.Second
	work   = 5 * time.Millisecond // such as asking for an address
)

func main() {
	ctx := context.Background()
	s, err := pgserver.New()
	if err != nil {
		log.Fatal(err)
	}
	defer s.Close()
	address, err := s.Database("ch26_speed")
	if err != nil {
		log.Fatal(err)
	}
	conf, err := pgxpool.ParseConfig(address)
	if err != nil {
		log.Fatal(err)
	}
	conf.MaxConns = 8
	pool, err := pgxpool.NewWithConfig(ctx, conf)
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()
	if err := statements.Migrate(ctx, pool); err != nil {
		log.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		CREATE SEQUENCE numbers;
		CREATE TABLE documents (number text PRIMARY KEY, lines jsonb NOT NULL)`); err != nil {
		log.Fatal(err)
	}
	sequence := func(ctx context.Context, tx pgx.Tx) (string, error) {
		var n int64
		err := tx.QueryRow(ctx, `SELECT nextval('numbers')`).Scan(&n)
		return fmt.Sprintf("SQ-%06d", n), err
	}
	row := func(ctx context.Context, tx pgx.Tx) (string, error) { return statements.Next(ctx, tx, "MS-2027") }

	asks := func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `SELECT pg_sleep($1)`, work.Seconds())
		return err
	}
	workThenNumber := func(ctx context.Context, tx pgx.Tx) (string, error) {
		if err := asks(ctx, tx); err != nil {
			return "", err
		}
		return row(ctx, tx)
	}
	numberThenWork := func(ctx context.Context, tx pgx.Tx) (string, error) {
		number, err := row(ctx, tx)
		if err != nil {
			return "", err
		}
		return number, asks(ctx, tx)
	}

	fmt.Printf("documents issued in a second, median and range of %d runs of %s\n\n", runs, length)
	fmt.Printf("%-26s %8s %20s\n", "number from", "programs", "documents a second")
	compare := func(programs int, names [2]string, next [2]nextFunc) {
		// The two ways take turns, so that a busy moment on this computer hits both.
		var results [2][]float64
		for range runs {
			for i := range next {
				results[i] = append(results[i], measure(ctx, pool, programs, next[i]))
			}
		}
		for i, r := range results {
			slices.Sort(r)
			fmt.Printf("%-26s %8d %8.0f (%.0f to %.0f)\n", names[i], programs, r[len(r)/2], r[0], r[len(r)-1])
		}
	}
	ways := [2]string{"a sequence", "a row that gets locked"}
	compare(1, ways, [2]nextFunc{sequence, row})
	compare(8, ways, [2]nextFunc{sequence, row})
	fmt.Printf("\nwith %s of other work in the transaction, and a locked row\n\n", work)
	compare(8, [2]string{"work, then the number", "the number, then work"}, [2]nextFunc{workThenNumber, numberThenWork})
}

type nextFunc func(context.Context, pgx.Tx) (string, error)

func measure(ctx context.Context, pool *pgxpool.Pool, programs int, next nextFunc) float64 {
	var issued atomic.Int64
	var wg sync.WaitGroup
	start := time.Now()
	for range programs {
		wg.Go(func() {
			for time.Since(start) < length {
				err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
					number, err := next(ctx, tx)
					if err != nil {
						return err
					}
					_, err = tx.Exec(ctx, `INSERT INTO documents VALUES ($1, '[{"text": "Dispute D-17", "net": 1500, "rate": 1900}]')`, number)
					return err
				})
				if err != nil {
					log.Fatal(err)
				}
				issued.Add(1)
			}
		})
	}
	wg.Wait()
	return float64(issued.Load()) / time.Since(start).Seconds()
}
