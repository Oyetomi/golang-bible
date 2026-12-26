// Command writer measures how many events the archive takes each second, by the size of
// a batch. Every file is really on the disk before anybody hears a yes.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"

	"meridian/internal/archive"
	"meridian/internal/messaging"
	"meridian/measure/brokerd"
	"meridian/measure/made"
)

var ctx = context.Background()

func main() {
	brokerd.Main()
	events := made.Events(100_000)
	from := slices.IndexFunc(events, func(r archive.Record) bool { return r.Time.Month() == time.February })
	events = events[from:]

	fmt.Println("events a second (5 runs: the median, and the slowest and the fastest)")
	fmt.Println()
	fmt.Println("the Writer alone, with as many calls of Keep at the same time as fit in a batch")
	for _, size := range []int{1, 10, 100, 1000} {
		report(size, min(size*100, 50_000), events, alone)
	}
	fmt.Println("\nfrom the broker, with as many subscriptions as fit in a batch")
	for _, size := range []int{1, 10, 100, 1000} {
		report(size, min(size*100, 50_000), events, listening)
	}
}

func report(size, n int, events []archive.Record, run func(size int, events []archive.Record) (took time.Duration, files int)) {
	var rates []float64
	var files int
	for range 5 {
		took, wrote := run(size, events[:n])
		rates = append(rates, float64(n)/took.Seconds())
		files = wrote
	}
	slices.Sort(rates)
	fmt.Printf("  %5s in a batch  %9s   %8s to %8s   (%s events, %s files in the last run)\n", made.Number(size),
		made.Number(int(rates[2])), made.Number(int(rates[0])), made.Number(int(rates[4])), made.Number(n), made.Number(files))
}

// folder makes an empty archive.
func folder() (d *archive.Folder, files func() int, remove func()) {
	dir, err := os.MkdirTemp("", "")
	made.Check(err)
	d, err = archive.OpenFolder(dir)
	made.Check(err)
	files = func() int {
		days, err := os.ReadDir(dir)
		made.Check(err)
		n := 0
		for _, day := range days {
			entries, err := os.ReadDir(dir + "/" + day.Name())
			made.Check(err)
			n += len(entries)
		}
		return n
	}
	return d, files, func() { d.Close(); made.Check(os.RemoveAll(dir)) }
}

func alone(size int, events []archive.Record) (time.Duration, int) {
	d, files, remove := folder()
	defer remove()
	w := archive.NewWriter(d, size, 100*time.Millisecond, time.Now)
	todo := make(chan messaging.Message, len(events))
	for _, r := range events {
		todo <- r.Message()
	}
	close(todo)
	errs := make([]error, size)
	start := time.Now()
	var wg sync.WaitGroup
	for i := range size {
		wg.Go(func() {
			for m := range todo {
				errs[i] = errors.Join(errs[i], w.Keep(ctx, m))
			}
		})
	}
	wg.Wait()
	took := time.Since(start)
	made.Check(errors.Join(errs...))
	return took, files()
}

func listening(size int, events []archive.Record) (time.Duration, int) {
	d, files, remove := folder()
	defer remove()
	store, err := os.MkdirTemp("", "")
	made.Check(err)
	defer os.RemoveAll(store)
	nats := brokerd.Start(store, "default")
	defer nats.Kill()
	b, err := messaging.Connect(ctx, nats.URL, messaging.Options{})
	made.Check(err)
	publish(b, events)
	start := time.Now()
	made.Check(archive.Listen(ctx, b, archive.NewWriter(d, size, 100*time.Millisecond, time.Now)))
	wait(nats.URL)
	took := time.Since(start)
	b.Close()
	return took, files()
}

func publish(b *messaging.Broker, events []archive.Record) {
	errs := make([]error, 64)
	var wg sync.WaitGroup
	for i := range errs {
		wg.Go(func() {
			for j := i; j < len(events) && errs[i] == nil; j += len(errs) {
				errs[i] = b.Publish(ctx, events[j].Message())
			}
		})
	}
	wg.Wait()
	made.Check(errors.Join(errs...))
}

// wait returns when the archive has said yes to everything.
func wait(url string) {
	nc, err := nats.Connect(url)
	made.Check(err)
	defer nc.Close()
	js, err := jetstream.New(nc)
	made.Check(err)
	for {
		c, err := js.Consumer(ctx, "EVENTS", "archive")
		made.Check(err)
		if info := c.CachedInfo(); info.NumPending == 0 && info.NumAckPending == 0 {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
}
