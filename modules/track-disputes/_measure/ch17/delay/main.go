// Delay measures the time from the moment when a program asks for the commit of a
// change to the moment when a listener has the news in its hands.
//
// The changes come one by one, with random pauses of up to 200 ms, and don't wait for the
// news of the one before. Four ways: the program publishes by itself after the commit, and an outbox whose
// forwarder looks every second, looks every 100 ms, or hears the doorbell.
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
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/messaging"
	"meridian/internal/messaging/contracts"
	"meridian/internal/outbox"
	"meridian/measure/brokerd"
	"meridian/measure/pgserver"
)

const (
	runs    = 5
	changes = 50 // in one run
)

var check = brokerd.Check

func main() {
	brokerd.Main()
	ctx := context.Background()
	server, err := pgserver.New()
	check(err)
	defer server.Close()
	database, err := server.Database("delay")
	check(err)
	pool, err := pgxpool.New(ctx, database)
	check(err)
	defer pool.Close()
	check(outbox.Migrate(ctx, pool))
	dir, err := os.MkdirTemp("", "ch17-")
	check(err)
	defer os.RemoveAll(dir)
	d := brokerd.Start(filepath.Join(dir, "broker"), "")
	defer d.Kill()
	broker, err := messaging.Connect(ctx, d.URL, messaging.Options{})
	check(err)
	defer broker.Close()
	type arrival struct {
		id string
		at time.Time
	}
	arrived := make(chan arrival, changes)
	check(broker.Subscribe(ctx, "reports", []string{messaging.EventSubject(contracts.EvidenceSent{})}, func(_ context.Context, m messaging.Message) error {
		arrived <- arrival{m.ID, time.Now()}
		return nil
	}))
	f := outbox.NewForwarder(pool, broker, outbox.Options{Log: slog.New(slog.NewTextHandler(io.Discard, nil))})

	ways := []struct {
		says string
		run  func(context.Context) // the forwarder, when there is one
	}{
		{"no outbox: publish after the commit", nil},
		{"outbox, look every second", func(ctx context.Context) { ask(ctx, f, time.Second) }},
		{"outbox, look every 100 ms", func(ctx context.Context) { ask(ctx, f, 100*time.Millisecond) }},
		{"outbox, with the doorbell", f.Run},
	}
	medians, slowest := make([][]time.Duration, len(ways)), make([][]time.Duration, len(ways))
	for range runs {
		for i, way := range ways {
			ctx, stop := context.WithCancel(ctx)
			ended := make(chan struct{})
			go func() {
				defer close(ended)
				if way.run != nil {
					way.run(ctx)
				}
			}()
			time.Sleep(200 * time.Millisecond) // the forwarder starts
			asked := make(map[string]time.Time)
			for n := range changes {
				time.Sleep(rand.N(200 * time.Millisecond))
				m, err := messaging.NewEvent(ctx, contracts.EvidenceSent{DisputeID: "D-17", MerchantID: "M-4"}, time.Now())
				check(err)
				tx, err := pool.Begin(ctx)
				check(err)
				if way.run != nil {
					check(outbox.Write(ctx, tx, fmt.Sprintf("D-%d", n), m))
				}
				asked[m.ID] = time.Now()
				check(tx.Commit(ctx))
				if way.run == nil {
					check(broker.Publish(ctx, m))
				}
			}
			var times []time.Duration
			for range changes {
				a := <-arrived
				times = append(times, a.at.Sub(asked[a.id]))
			}
			stop()
			<-ended
			slices.Sort(times)
			medians[i], slowest[i] = append(medians[i], times[changes/2]), append(slowest[i], times[changes-1])
		}
	}
	fmt.Printf("%d runs, %d changes in each\n\n", runs, changes)
	fmt.Printf("%-38s %-30s %s\n", "", "median (range of the runs)", "slowest (range of the runs)")
	for i, way := range ways {
		fmt.Printf("%-38s %-30s %s\n", way.says, middle(medians[i]), middle(slowest[i]))
	}
}

// ask looks for messages again and again, and listens to no bell.
func ask(ctx context.Context, f *outbox.Forwarder, every time.Duration) {
	look := time.NewTicker(every)
	defer look.Stop()
	for ctx.Err() == nil {
		left, err := f.Forward(ctx)
		check(err)
		if left > 0 {
			continue
		}
		select {
		case <-look.C:
		case <-ctx.Done():
		}
	}
}

func middle(times []time.Duration) string {
	slices.Sort(times)
	ms := func(d time.Duration) string { return fmt.Sprintf("%.1f", float64(d)/float64(time.Millisecond)) }
	return fmt.Sprintf("%s ms (%s to %s)", ms(times[len(times)/2]), ms(times[0]), ms(times[len(times)-1]))
}
