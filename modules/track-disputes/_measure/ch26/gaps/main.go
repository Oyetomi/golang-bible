// Command gaps issues 10,000 numbers in transactions of which some fail, in three ways,
// and counts the numbers that are missing or given away twice.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/statements"
	"meridian/measure/pgserver"
)

const (
	tries   = 10_000
	workers = 8
	every   = 50 // one transaction in 50 fails after it has its number
)

var errFails = errors.New("the merchant has no legal name")

type way struct {
	name string
	next func(ctx context.Context, tx pgx.Tx) (int64, error)
}

func main() {
	ctx := context.Background()
	s, err := pgserver.New()
	if err != nil {
		log.Fatal(err)
	}
	defer s.Close()
	address, err := s.Database("ch26_gaps")
	if err != nil {
		log.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, address)
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()
	if err := statements.Migrate(ctx, pool); err != nil {
		log.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `CREATE SEQUENCE numbers; CREATE TABLE taken (way text, n bigint, unique (way, n))`); err != nil {
		log.Fatal(err)
	}
	ways := []way{
		{"nextval on a sequence", func(ctx context.Context, tx pgx.Tx) (n int64, err error) {
			return n, tx.QueryRow(ctx, `SELECT nextval('numbers')`).Scan(&n)
		}},
		{"SELECT max(n) + 1", func(ctx context.Context, tx pgx.Tx) (n int64, err error) {
			return n, tx.QueryRow(ctx, `SELECT coalesce(max(n), 0) + 1 FROM taken WHERE way = 'SELECT max(n) + 1'`).Scan(&n)
		}},
		{"a row that gets locked", func(ctx context.Context, tx pgx.Tx) (n int64, err error) {
			number, err := statements.Next(ctx, tx, "MS-2027")
			if err != nil {
				return 0, err
			}
			_, err = fmt.Sscanf(number, "MS-2027-%d", &n)
			return n, err
		}},
	}
	fmt.Printf("%d transactions, %d at a time, and one in %d fails after it has its number\n\n", tries, workers, every)
	fmt.Printf("%-24s %9s %9s %9s %9s\n", "way", "issued", "highest", "missing", "collided")
	for _, w := range ways {
		kept, collided := run(ctx, pool, w)
		slices.Sort(kept)
		highest := kept[len(kept)-1]
		fmt.Printf("%-24s %9d %9d %9d %9d\n", w.name, len(kept), highest, highest-int64(len(kept)), collided)
	}
}

// run returns the numbers that were kept, and how many transactions were refused because
// somebody else had the same number.
func run(ctx context.Context, pool *pgxpool.Pool, w way) (kept []int64, collided int) {
	var mu sync.Mutex
	var wg sync.WaitGroup
	for worker := range workers {
		wg.Go(func() {
			for i := range tries / workers {
				var n int64
				err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) (err error) {
					if n, err = w.next(ctx, tx); err != nil {
						return err
					}
					time.Sleep(100 * time.Microsecond) // the rest of the work
					if _, err := tx.Exec(ctx, `INSERT INTO taken VALUES ($1, $2)`, w.name, n); err != nil {
						return err
					}
					if (i*workers+worker)%every == 0 {
						return errFails
					}
					return nil
				})
				var pg *pgconn.PgError
				mu.Lock()
				switch {
				case err == nil:
					kept = append(kept, n)
				case errors.As(err, &pg) && pg.Code == "23505":
					collided++
				case !errors.Is(err, errFails):
					log.Fatal(err)
				}
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	return kept, collided
}
