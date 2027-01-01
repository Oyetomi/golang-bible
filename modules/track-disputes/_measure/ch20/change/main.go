// Change makes a new edition of the board from all the news in the broker, while somebody
// reads the board the whole time. How many answers are wrong? There are three ways to do it.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/board"
	"meridian/internal/messaging"
	"meridian/measure/brokerd"
	"meridian/measure/feed"
	"meridian/measure/pgserver"
)

const (
	disputes = 3000
	runs     = 3
	screen   = 200 // how many rows one answer has
)

var check = brokerd.Check

type result struct {
	took           time.Duration
	answers, wrong int
	fewest, alarms int           // the shortest answer, and the most rows that wrongly call for a person
	wrongFor       time.Duration // from the first wrong answer to the last
	perSecs        float64
}

func main() {
	brokerd.Main()
	ctx := context.Background()
	server, err := pgserver.New()
	check(err)
	defer server.Close()
	dir, err := os.MkdirTemp("", "ch20-")
	check(err)
	defer os.RemoveAll(dir)
	d := brokerd.Start(filepath.Join(dir, "broker"), "")
	defer d.Kill()
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	broker, err := messaging.Connect(ctx, d.URL, messaging.Options{Log: quiet})
	check(err)
	defer broker.Close()
	news, err := feed.Month(ctx, disputes)
	check(err)
	for _, m := range news {
		check(broker.Publish(ctx, m))
	}

	ways := []string{"empty it and fill it again", "switch first, then fill", "fill beside it, then switch"}
	results := make([][]result, len(ways))
	for run := range runs {
		for i := range ways {
			results[i] = append(results[i], try(ctx, server, d.URL, quiet, i, fmt.Sprintf("r%dw%d", run, i)))
		}
	}
	fmt.Printf("%d disputes with %d events. Nothing new happens, so the right answer never changes.\nEach line is the middle one of %d runs.\n\n", disputes, len(news), runs)
	fmt.Printf("%-30s %8s %8s %8s %11s %14s %13s\n", "", "took", "answers", "wrong", "wrong for", "fewest rows", "false alarms")
	for i, way := range ways {
		slices.SortFunc(results[i], func(a, b result) int { return a.wrong*1000/a.answers - b.wrong*1000/b.answers })
		r := results[i][runs/2]
		fmt.Printf("%-30s %6.1f s %8d %7.0f%% %9.1f s %10d/%d %13d\n", way, r.took.Seconds(), r.answers, 100*float64(r.wrong)/float64(r.answers), r.wrongFor.Seconds(), r.fewest, screen, r.alarms)
	}
	var rates []float64
	for _, all := range results {
		for _, r := range all {
			rates = append(rates, r.perSecs)
		}
	}
	slices.Sort(rates)
	fmt.Printf("\nevents per second: %.0f to %.0f, and %.0f in the middle\n", rates[0], rates[len(rates)-1], rates[len(rates)/2])
	fmt.Print("wrong: other rows than before, or other values in them. False alarms: the most rows in one answer that\ncall for a person, although every one of these disputes is over.\n")
}

func try(ctx context.Context, server *pgserver.Server, url string, quiet *slog.Logger, way int, name string) (r result) {
	database, err := server.Database(name)
	check(err)
	pool, err := pgxpool.New(ctx, database)
	check(err)
	defer pool.Close()
	check(board.Migrate(ctx, pool))
	b := board.New(pool)
	exec := func(sql string) {
		_, err := pool.Exec(ctx, sql)
		check(err)
	}
	// listen fills an edition from the first event on, and returns what to ask about it.
	listen := func(listener string, edition int) (func(context.Context) (uint64, error), func()) {
		// A router closes its connection when it stops, so each one gets its own.
		broker, err := messaging.Connect(ctx, url, messaging.Options{Log: quiet})
		check(err)
		router := messaging.NewRouter(broker, quiet)
		router.Listen(name+"-"+listener, feed.Routes(b, edition)...)
		check(router.Start(ctx))
		return func(ctx context.Context) (uint64, error) { return broker.Done(ctx, name+"-"+listener) }, func() { check(router.Stop(ctx)) }
	}
	until := func(done func(context.Context) (uint64, error)) {
		for {
			n, err := done(ctx)
			check(err)
			if n >= disputes*feed.PerDispute {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
	}

	// This is the board as it was before.
	oldDone, oldStop := listen("old", 1)
	defer oldStop()
	until(oldDone)
	exec(`INSERT INTO board_shown (edition) VALUES (1)`)
	now := feed.Start.AddDate(0, 0, 60)
	right, err := b.List(ctx, now, screen)
	check(err)
	if len(right) != screen {
		check(fmt.Errorf("the board has %d rows at the start", len(right)))
	}

	stop, read := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(read)
		r.fewest = screen
		var first, last time.Time
		for {
			select {
			case <-stop:
				if !first.IsZero() {
					r.wrongFor = last.Sub(first)
				}
				return
			default:
			}
			rows, err := b.List(ctx, now, screen)
			check(err)
			r.answers++
			alarms := 0
			for _, row := range rows {
				if row.Needs != "" {
					alarms++
				}
			}
			r.fewest, r.alarms = min(r.fewest, len(rows)), max(r.alarms, alarms)
			if !slices.EqualFunc(rows, right, same) {
				r.wrong++
				if last = time.Now(); first.IsZero() {
					first = last
				}
			}
			time.Sleep(time.Millisecond)
		}
	}()

	time.Sleep(200 * time.Millisecond)
	began := time.Now()
	edition := 2
	switch way {
	case 0:
		edition = 1
		exec(`DELETE FROM board`)
	case 1:
		exec(`UPDATE board_shown SET edition = 2`)
	}
	newDone, newStop := listen("new", edition)
	defer newStop()
	if way == 2 {
		done := func(ctx context.Context, edition int) (uint64, error) {
			if edition == 2 {
				return newDone(ctx)
			}
			return oldDone(ctx)
		}
		for {
			err := b.Switch(ctx, 2, done)
			if err == nil {
				break
			}
			if !errors.Is(err, board.ErrNotReady) {
				check(err)
			}
			time.Sleep(50 * time.Millisecond)
		}
	} else {
		until(newDone)
	}
	r.took = time.Since(began)
	r.perSecs = disputes * feed.PerDispute / r.took.Seconds()
	time.Sleep(200 * time.Millisecond)
	close(stop)
	<-read
	return r
}

func same(a, b board.Row) bool {
	return a.Dispute == b.Dispute && a.Status == b.Status && a.Version == b.Version && a.Round == b.Round &&
		a.HeldCents == b.HeldCents && a.EarlyCents == b.EarlyCents && a.PassedOnRound == b.PassedOnRound && a.DueAt.Equal(b.DueAt)
}
