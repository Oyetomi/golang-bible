// Pools measures what somebody who reads one dispute notices of a slow report, when
// both take their connections from one pool and when each part has its own. Then it
// asks PostgreSQL to keep the limit as well.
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

	"meridian/measure/pgserver"
)

func main() {
	if err := run(context.Background()); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context) (err error) {
	server, err := pgserver.New()
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, server.Close()) }()
	shared, err := server.Pool(ctx, 0) // 10 connections
	if err != nil {
		return err
	}
	defer shared.Close()

	fmt.Println("reading one dispute, every 10 ms for 5 s, while 20 reports of 0.3 s each are always wanted")
	fmt.Printf("%-34s %10s %10s %10s\n", "", "half", "99 of 100", "slowest")
	show := func(name string, reader, reports *pgxpool.Pool) error {
		took, err := read(ctx, reader, reports)
		if err != nil {
			return err
		}
		fmt.Printf("%-34s %10s %10s %10s\n", name, ms(took[len(took)/2]), ms(took[len(took)*99/100]), ms(took[len(took)-1]))
		return nil
	}
	if err := show("no reports", shared, nil); err != nil {
		return err
	}
	if err := show("one pool of 10 for both", shared, shared); err != nil {
		return err
	}
	seven, err := smaller(ctx, shared, 7, "")
	if err != nil {
		return err
	}
	defer seven.Close()
	three, err := smaller(ctx, shared, 3, "")
	if err != nil {
		return err
	}
	defer three.Close()
	if err := show("7 for disputes, 3 for reports", seven, three); err != nil {
		return err
	}
	return limit(ctx, shared)
}

// smaller returns a pool to the same database, with its own size and perhaps its own user.
func smaller(ctx context.Context, like *pgxpool.Pool, size int32, user string) (*pgxpool.Pool, error) {
	cfg := like.Config()
	cfg.MaxConns = size
	if user != "" {
		cfg.ConnConfig.User = user
	}
	return pgxpool.NewWithConfig(ctx, cfg)
}

// read asks for a dispute again and again, and returns the times in order.
func read(ctx context.Context, reader, reports *pgxpool.Pool) ([]time.Duration, error) {
	busy, stop := context.WithCancel(ctx)
	var all sync.WaitGroup
	if reports != nil {
		for range 20 {
			all.Go(func() {
				for busy.Err() == nil {
					reports.Exec(busy, `SELECT pg_sleep(0.3)`) // it ends with an error when we stop
				}
			})
		}
		time.Sleep(200 * time.Millisecond)
	}
	var mu sync.Mutex
	var took []time.Duration
	var failed error
	var asking sync.WaitGroup
	for i := range 550 {
		asking.Go(func() {
			start := time.Now()
			var n int
			err := reader.QueryRow(ctx, `SELECT count(*) FROM disputes WHERE id = 'D-2'`).Scan(&n)
			d := time.Since(start)
			mu.Lock()
			defer mu.Unlock()
			failed = errors.Join(failed, err)
			if i >= 50 { // the first ones also open the connections
				took = append(took, d)
			}
		})
		time.Sleep(10 * time.Millisecond)
	}
	asking.Wait()
	stop()
	all.Wait()
	slices.Sort(took)
	return took, failed
}

// limit gives the reports a user of their own, and opens one connection too many.
func limit(ctx context.Context, admin *pgxpool.Pool) error {
	const sql = `CREATE ROLE reports LOGIN CONNECTION LIMIT 3`
	if _, err := admin.Exec(ctx, sql); err != nil {
		return err
	}
	fmt.Printf("\n%s\n", sql)
	cfg := admin.Config().ConnConfig
	cfg.User = "reports"
	for i := 1; i <= 4; i++ {
		conn, err := pgx.ConnectConfig(ctx, cfg)
		if err != nil {
			pg, ok := errors.AsType[*pgconn.PgError](err)
			if !ok {
				return err
			}
			fmt.Printf("connection %d: %s: %s (SQLSTATE %s)\n", i, pg.Severity, pg.Message, pg.Code)
			continue
		}
		defer conn.Close(ctx)
		fmt.Printf("connection %d: ok\n", i)
	}
	var n int
	if err := admin.QueryRow(ctx, `SELECT count(*) FROM disputes`).Scan(&n); err != nil {
		return err
	}
	fmt.Println("the disputes meanwhile: still answered")
	return nil
}

func ms(d time.Duration) string { return fmt.Sprintf("%.1f ms", float64(d.Microseconds())/1000) }
