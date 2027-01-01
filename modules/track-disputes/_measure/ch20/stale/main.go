// Stale measures how old the board is: the time from the commit of a change to the moment
// when the board has it. The news goes the program's own way, through the outbox, the
// broker and the router.
package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/board"
	"meridian/internal/messaging"
	"meridian/internal/messaging/contracts"
	"meridian/internal/outbox"
	"meridian/measure/brokerd"
	"meridian/measure/pgserver"
)

const (
	single = 1500 // changes one by one, with a pause of up to 20 ms after each
	burst  = 1000 // changes as fast as eight writers can make them
)

var check = brokerd.Check

func main() {
	brokerd.Main()
	ctx := context.Background()
	server, err := pgserver.New()
	check(err)
	defer server.Close()
	database, err := server.Database("stale")
	check(err)
	pool, err := pgxpool.New(ctx, database)
	check(err)
	defer pool.Close()
	check(outbox.Migrate(ctx, pool))
	check(board.Migrate(ctx, pool))
	dir, err := os.MkdirTemp("", "ch20-")
	check(err)
	defer os.RemoveAll(dir)
	d := brokerd.Start(filepath.Join(dir, "broker"), "")
	defer d.Kill()
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	broker, err := messaging.Connect(ctx, d.URL, messaging.Options{Log: quiet})
	check(err)
	defer broker.Close()

	var mu sync.Mutex
	written := map[string]time.Time{} // when the board had the change
	b := board.New(pool)
	router := messaging.NewRouter(broker, quiet)
	router.Listen(board.Listener(1), messaging.On(func(ctx context.Context, e contracts.EvidenceSent) error {
		err := b.StatusChanged(ctx, 1, board.Status{Dispute: e.DisputeID, Name: "evidence_sent", At: messaging.MessageTime(ctx), Version: e.Version})
		mu.Lock()
		written[e.DisputeID] = time.Now()
		mu.Unlock()
		return err
	}))
	check(router.Start(ctx))
	defer router.Stop(ctx)
	ctx, stop := context.WithCancel(ctx)
	forwarded := make(chan struct{})
	go func() {
		defer close(forwarded)
		outbox.NewForwarder(pool, broker, outbox.Options{Log: quiet}).Run(ctx)
	}()
	defer func() { stop(); <-forwarded }()
	time.Sleep(300 * time.Millisecond)

	committed := map[string]time.Time{}
	change := func(id string) {
		m, err := messaging.NewEvent(ctx, contracts.EvidenceSent{DisputeID: id, MerchantID: "M-4", Round: 1, Version: 2}, time.Now())
		check(err)
		check(pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error { return outbox.Write(ctx, tx, id, m) }))
		now := time.Now()
		mu.Lock()
		committed[id] = now
		mu.Unlock()
	}
	ages := func(prefix string, n int) []time.Duration {
		for late := time.Now().Add(time.Minute); ; time.Sleep(20 * time.Millisecond) {
			mu.Lock()
			var all []time.Duration
			for i := range n {
				id := fmt.Sprint(prefix, i)
				if at, ok := written[id]; ok {
					all = append(all, max(0, at.Sub(committed[id])))
				}
			}
			mu.Unlock()
			if len(all) == n {
				slices.Sort(all)
				return all
			}
			if time.Now().After(late) {
				check(fmt.Errorf("only %d of %d changes are on the board", len(all), n))
			}
		}
	}

	for i := range single {
		change(fmt.Sprint("one-", i))
		time.Sleep(rand.N(20 * time.Millisecond))
	}
	one := ages("one-", single)
	began := time.Now()
	var writers sync.WaitGroup
	for w := range 8 {
		writers.Go(func() {
			for i := w; i < burst; i += 8 {
				change(fmt.Sprint("many-", i))
			}
		})
	}
	writers.Wait()
	wrote := time.Since(began)
	many := ages("many-", burst)

	fmt.Printf("%-34s %9s %9s %9s\n", "from the commit to the board", "median", "99%", "slowest")
	line := func(says string, a []time.Duration) {
		fmt.Printf("%-34s %9s %9s %9s\n", says, ms(a[len(a)/2]), ms(a[len(a)*99/100]), ms(a[len(a)-1]))
	}
	line(fmt.Sprintf("%d changes, one by one", single), one)
	line(fmt.Sprintf("%d changes within %.1f s", burst, wrote.Seconds()), many)
	fmt.Printf("\nIf somebody looks at the board after a change of their own (one by one):\n")
	for _, wait := range []time.Duration{0, 5 * time.Millisecond, 10 * time.Millisecond, 20 * time.Millisecond, 50 * time.Millisecond, 100 * time.Millisecond} {
		old := 0
		for _, a := range one {
			if a > wait {
				old++
			}
		}
		fmt.Printf("  %4d ms later, %4d of %d don't see it\n", wait.Milliseconds(), old, single)
	}
}

func ms(d time.Duration) string { return fmt.Sprintf("%.1f ms", float64(d)/float64(time.Millisecond)) }
