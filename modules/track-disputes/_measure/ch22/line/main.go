// Command line puts a chase that can't be woken in front of 500 others, and counts how
// many of them are woken, without and with a pause for the one that fails.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/chase"
	"meridian/measure/pgserver"
)

const others = 500

var due = time.Date(2027, time.March, 8, 9, 0, 0, 0, time.UTC)

func main() {
	s, err := pgserver.New()
	if err != nil {
		log.Fatal(err)
	}
	defer s.Close()
	fmt.Printf("one chase can't be woken, and %d wait behind it; the program tries 600 times\n\n", others)
	for i, pause := range []bool{false, true} {
		if err := measure(context.Background(), s, i, pause); err != nil {
			log.Print(err)
			return
		}
	}
}

func measure(ctx context.Context, s *pgserver.Server, i int, pause bool) error {
	address, err := s.Database(fmt.Sprintf("ch22_line_%d", i))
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
		SELECT 'D-' || n, 1, 'M-4', $2::timestamptz, $2::timestamptz + interval '3 days', 'reminded', $2::timestamptz - interval '2 days',
		       CASE n WHEN 1 THEN $2::timestamptz - interval '1 hour' ELSE $2::timestamptz END
		FROM generate_series(1, $1::int) n`, others+1, due); err != nil {
		return err
	}
	keeper := chase.NewKeeper(pool, func(_ context.Context, _ pgx.Tx, c chase.Chase, _ chase.Order) error {
		if c.Dispute == "D-1" {
			return errors.New("nobody can write this order")
		}
		return nil
	})
	failures := 0
	for range 600 {
		if _, err := keeper.WakeNext(ctx, due); err != nil {
			failures++
		}
		if !pause { // as if nobody had put it off
			if _, err := pool.Exec(ctx, `UPDATE chases SET wake_at = $1::timestamptz - interval '1 hour' WHERE dispute = 'D-1'`, due); err != nil {
				return err
			}
		}
	}
	var woken int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM chases WHERE state = 'closing'`).Scan(&woken); err != nil {
		return err
	}
	name := "it stays the first in the line"
	if pause {
		name = "it's put off after a failure"
	}
	fmt.Printf("%-32s %3d of the others woken, %3d failures in the log\n", name, woken, failures)
	return nil
}
