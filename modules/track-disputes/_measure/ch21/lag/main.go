// Command lag measures how long after its publishing an event is safely in the archive,
// and how long the archive needs to stop. The batches are those of the program: up to 100
// events, which wait no longer than a second for each other.
package main

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"meridian/internal/archive"
	"meridian/internal/messaging"
	"meridian/measure/brokerd"
	"meridian/measure/made"
)

var ctx = context.Background()

func main() {
	brokerd.Main()
	events := made.Events(100_000)
	fmt.Println("from Publish to the file, in milliseconds")
	fmt.Println()
	fmt.Printf("%-22s %8s %8s %8s %8s   %s\n", "", "events", "median", "99 of 100", "slowest", "files")
	for _, c := range []struct {
		what   string
		pause  time.Duration // between two events
		events int
	}{
		{"one each second", time.Second, 15},
		{"20 a second", time.Second / 20, 300},
		{"500 a second", time.Second / 500, 7500},
	} {
		took, files, stop := run(c.pause, events[:c.events])
		slices.Sort(took)
		ms := func(share float64) int64 { return took[int(share*float64(len(took)-1))].Milliseconds() }
		fmt.Printf("%-22s %8s %8d %8d %8d   %s   (stopping took %s)\n", c.what, made.Number(len(took)), ms(0.5), ms(0.99), ms(1), made.Number(files), made.Short(stop))
	}
}

// run publishes events at an even pace to a broker that has the archive as its listener. It
// stops the archive in the middle of the stream, directly after the last event.
func run(pause time.Duration, events []archive.Record) (took []time.Duration, files int, stop time.Duration) {
	dir, err := os.MkdirTemp("", "")
	made.Check(err)
	defer os.RemoveAll(dir)
	disk, err := archive.OpenFolder(dir + "/archive")
	made.Check(err)
	defer disk.Close()
	made.Check(os.Mkdir(dir+"/broker", 0o700))
	nats := brokerd.Start(dir+"/broker", "default")
	defer nats.Kill()
	keeps, err := messaging.Connect(ctx, nats.URL, messaging.Options{})
	made.Check(err)
	says, err := messaging.Connect(ctx, nats.URL, messaging.Options{})
	made.Check(err)
	defer says.Close()

	var mu sync.Mutex
	sent := map[string]time.Time{}
	w := archive.NewWriter(disk, 100, time.Second, time.Now)
	for range 100 { // what archive.Listen does, with a clock around it
		made.Check(keeps.Subscribe(ctx, "archive", []string{"event.*.*"}, func(ctx context.Context, m messaging.Message) error {
			err := w.Keep(ctx, m)
			mu.Lock()
			defer mu.Unlock()
			took = append(took, time.Since(sent[m.ID]))
			return err
		}))
	}
	next := time.NewTicker(pause)
	defer next.Stop()
	for _, r := range events {
		<-next.C
		mu.Lock()
		sent[r.ID] = time.Now()
		mu.Unlock()
		made.Check(says.Publish(ctx, r.Message()))
	}
	begin := time.Now()
	keeps.Close()
	stop = time.Since(begin)
	days, err := os.ReadDir(dir + "/archive")
	made.Check(err)
	for _, d := range days {
		entries, err := os.ReadDir(dir + "/archive/" + d.Name())
		made.Check(err)
		for _, e := range entries {
			if strings.HasSuffix(e.Name(), ".jsonl.gz") {
				files++
			}
		}
	}
	return took, files, stop
}
