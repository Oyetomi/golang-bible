// Command kills lets a program close rounds whose time is over, kills it at a random
// moment, and starts it again, until nothing is left to do. Then it counts how often each
// round was closed.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math/rand/v2"
	"os"
	"os/exec"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/chase"
	"meridian/internal/inbox"
	"meridian/measure/pgserver"
)

const rounds = 3_000

const (
	sleeping  = "a goroutine that sleeps"
	closeNote = "close the round, then note it"
	noteClose = "note it, then close the round"
	together  = "both in one transaction (WakeNext)"
)

var due = time.Date(2027, time.March, 8, 9, 0, 0, 0, time.UTC)

func main() {
	ctx := context.Background()
	if len(os.Args) > 1 {
		if err := work(ctx, os.Args[1], os.Args[2]); err != nil {
			log.Fatal(err)
		}
		return
	}
	s, err := pgserver.New()
	if err != nil {
		log.Fatal(err)
	}
	defer s.Close()
	fmt.Printf("each way: %d rounds whose time is over, and a program that's killed again and again\n\n", rounds)
	fmt.Printf("%-36s %6s %12s %14s %13s\n", "", "kills", "closed once", "closed twice", "never closed")
	for i, way := range []string{sleeping, closeNote, noteClose, together} {
		if err := measure(ctx, s, i, way); err != nil {
			log.Print(err)
			return
		}
	}
}

func measure(ctx context.Context, s *pgserver.Server, i int, way string) error {
	address, err := s.Database(fmt.Sprintf("ch22_kills_%d", i))
	if err != nil {
		return err
	}
	pool, err := pgxpool.New(ctx, address)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := errors.Join(chase.Migrate(ctx, pool), inbox.Migrate(ctx, pool)); err != nil {
		return err
	}
	// closed has no rule against a round that's in there twice. We want to count those.
	if _, err := pool.Exec(ctx, `
		CREATE TABLE closed (dispute text NOT NULL);
		CREATE TABLE opened (dispute text PRIMARY KEY, noted boolean NOT NULL DEFAULT false);`); err != nil {
		return err
	}
	if way != sleeping { // there, the program opens the rounds itself
		if _, err := pool.Exec(ctx, `INSERT INTO opened SELECT 'D-' || n FROM generate_series(1, $1::int) n`, rounds); err != nil {
			return err
		}
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO chases (dispute, round, merchant, due_at, answer_by, state, since, wake_at)
		SELECT 'D-' || n, 1, 'M-4', $2::timestamptz, $2::timestamptz + interval '3 days', 'reminded', $2::timestamptz - interval '2 days', $2::timestamptz
		FROM generate_series(1, $1::int) n`, rounds, due); err != nil {
		return err
	}
	kills := 0
	for {
		cmd := exec.Command(os.Args[0], way, address)
		cmd.Stderr = os.Stderr
		out, err := cmd.StdoutPipe()
		if err != nil {
			return err
		}
		if err := cmd.Start(); err != nil {
			return err
		}
		// It says when it begins, so that we don't kill it before it does anything.
		if _, err := out.Read(make([]byte, 1)); err != nil {
			return fmt.Errorf("the program didn't begin: %w", err)
		}
		ended := make(chan error, 1)
		go func() { ended <- cmd.Wait() }()
		select {
		case err := <-ended:
			if err != nil {
				return err
			}
			return count(ctx, pool, way, kills)
		case <-time.After(rand.N(20 * time.Millisecond)):
			kills++
			_ = cmd.Process.Kill()
			<-ended
		}
	}
}

func count(ctx context.Context, pool *pgxpool.Pool, way string, kills int) error {
	var once, more, never int
	err := pool.QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE n = 1), count(*) FILTER (WHERE n > 1), count(*) FILTER (WHERE n = 0)
		FROM (SELECT o.dispute, count(c.dispute) AS n FROM opened o LEFT JOIN closed c USING (dispute) GROUP BY 1) t`).Scan(&once, &more, &never)
	if err != nil {
		return err
	}
	if once+more+never != rounds {
		return fmt.Errorf("%s: %d rounds were opened; want %d", way, once+more+never, rounds)
	}
	fmt.Printf("%-36s %6d %12d %14d %13d\n", way, kills, once, more, never)
	return nil
}

// work is the program that gets killed. It ends when there's nothing left to do.
func work(ctx context.Context, way, address string) error {
	pool, err := pgxpool.New(ctx, address)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		return err
	}
	fmt.Print("b")
	switch way {
	case sleeping:
		return sleep(ctx, pool)
	case together:
		keeper := chase.NewKeeper(pool, func(ctx context.Context, tx pgx.Tx, c chase.Chase, _ chase.Order) error {
			_, err := tx.Exec(ctx, `INSERT INTO closed (dispute) VALUES ($1)`, c.Dispute)
			return err
		})
		for {
			if found, err := keeper.WakeNext(ctx, due); err != nil || !found {
				return err
			}
		}
	}
	steps := []string{
		`INSERT INTO closed (dispute) VALUES ($1)`,
		`UPDATE opened SET noted = true WHERE dispute = $1`,
	}
	if way == noteClose {
		steps[0], steps[1] = steps[1], steps[0]
	}
	for {
		var id string
		err := pool.QueryRow(ctx, `SELECT dispute FROM opened WHERE NOT noted LIMIT 1`).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		for _, step := range steps {
			if _, err := pool.Exec(ctx, step, id); err != nil {
				return err
			}
		}
	}
}

// sleep opens the rounds that aren't open yet, and gives each one a goroutine that
// closes it when its time is over. Here that's after 5 milliseconds and not a week.
func sleep(ctx context.Context, pool *pgxpool.Pool) error {
	errs := make(chan error, rounds)
	started := 0
	for {
		var id string
		err := pool.QueryRow(ctx, `
			INSERT INTO opened SELECT 'D-' || n FROM (SELECT count(*) + 1 AS n FROM opened) t WHERE n <= $1
			RETURNING dispute`, rounds).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			break
		}
		if err != nil {
			return err
		}
		started++
		time.AfterFunc(5*time.Millisecond, func() {
			_, err := pool.Exec(ctx, `INSERT INTO closed (dispute) VALUES ($1)`, id)
			errs <- err
		})
	}
	for range started {
		if err := <-errs; err != nil {
			return err
		}
	}
	return nil
}
