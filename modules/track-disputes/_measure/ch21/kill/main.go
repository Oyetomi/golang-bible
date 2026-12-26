// Command kill kills the program that writes the archive, again and again and at random
// moments, while events keep coming. Then it counts what's missing.
package main

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"

	"meridian/internal/archive"
	"meridian/internal/messaging"
	"meridian/measure/brokerd"
	"meridian/measure/made"
)

var ctx = context.Background()

const (
	kills = 40
	count = 60_000
)

func main() {
	brokerd.Main()
	if len(os.Args) == 5 && os.Args[1] == "archive" {
		work(os.Args[2], os.Args[3], os.Args[4])
	}
	fmt.Printf("%s events at an even pace, and kill -9 at %d random moments, for each of three writers\n\n", made.Number(count), kills)
	fmt.Printf("%-34s %7s %7s %8s %7s\n", "", "lost", "broken", "repeats", "drafts")
	for _, kind := range []string{"ours", "yes-too-early", "no-draft"} {
		round(kind)
	}
}

var names = map[string]string{
	"ours":          "our Writer",
	"yes-too-early": "says yes before it writes",
	"no-draft":      "writes under the final name",
}

func round(kind string) {
	dir, err := os.MkdirTemp("", "")
	made.Check(err)
	defer os.RemoveAll(dir)
	store, err := os.MkdirTemp("", "")
	made.Check(err)
	defer os.RemoveAll(store)
	broker := brokerd.Start(store, "default")
	defer broker.Kill()
	b, err := messaging.Connect(ctx, broker.URL, messaging.Options{})
	made.Check(err)
	defer b.Close()

	// The events come evenly while the kills go on.
	events := made.Events(count)
	var published atomic.Int64
	finished := make(chan error, 1)
	go func() {
		start := time.Now()
		for i, r := range events {
			if ahead := time.Duration(i)*(kills*450*time.Millisecond)/count - time.Since(start); ahead > 5*time.Millisecond {
				time.Sleep(ahead)
			}
			if err := b.Publish(ctx, r.Message()); err != nil {
				finished <- err
				return
			}
			published.Add(1)
		}
		finished <- nil
	}()
	self, err := os.Executable()
	made.Check(err)
	start := func() *exec.Cmd {
		c := exec.Command(self, "archive", kind, broker.URL, dir)
		c.Stderr = os.Stderr
		made.Check(c.Start())
		return c
	}
	for range kills {
		c := start()
		time.Sleep(150*time.Millisecond + rand.N(600*time.Millisecond))
		made.Check(c.Process.Signal(syscall.SIGKILL))
		_ = c.Wait()
	}
	made.Check(<-finished)
	c := start() // and one that nobody kills
	wait(broker.URL)
	made.Check(c.Process.Signal(syscall.SIGKILL))
	_ = c.Wait()

	broken, drafts, lines, seen := look(dir)
	lost := 0
	for _, r := range events {
		if !seen[r.ID] {
			lost++
		}
	}
	fmt.Printf("%-34s %7s %7d %8s %7d\n", names[kind], made.Number(lost), broken, made.Number(lines-len(seen)), drafts)
}

// work is the program that gets killed.
func work(kind, url, dir string) {
	// An event without an answer comes again after 2 seconds. A program that dies every
	// half second would use up the 15 tries of chapter 16, so here there are more.
	b, err := messaging.Connect(ctx, url, messaging.Options{AckWait: 2 * time.Second, Tries: 1000})
	made.Check(err)
	folder, err := archive.OpenFolder(dir)
	made.Check(err)
	var d archive.Disk = folder
	if kind == "no-draft" {
		d = inPlace{folder}
	}
	w := archive.NewWriter(d, 100, 20*time.Millisecond, time.Now)
	if kind != "yes-too-early" {
		made.Check(archive.Listen(ctx, b, w))
		select {}
	}
	for range 100 {
		made.Check(b.Subscribe(ctx, "archive", []string{"event.*.*"}, func(ctx context.Context, m messaging.Message) error {
			go w.Keep(ctx, m) // it's in the batch, more or less
			return nil
		}))
	}
	select {}
}

// inPlace is a Disk on which a draft has the final name from the start.
type inPlace struct{ archive.Disk }

func (d inPlace) Create(name string) (archive.File, error) {
	return d.Disk.Create(strings.TrimSuffix(name, ".draft") + ".jsonl.gz")
}

func (d inPlace) Rename(from, to string) error { return nil }

func look(dir string) (broken, drafts, lines int, seen map[string]bool) {
	seen = map[string]bool{}
	made.Check(filepath.WalkDir(dir, func(name string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		if strings.HasSuffix(name, ".draft") {
			drafts++
			return nil
		}
		ids, err := read(name)
		if err != nil {
			broken++
		}
		for _, id := range ids {
			lines++
			seen[id] = true
		}
		return nil
	}))
	return broken, drafts, lines, seen
}

func read(name string) (ids []string, err error) {
	file, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	zip, err := gzip.NewReader(file)
	if err != nil {
		return nil, err
	}
	for lines := json.NewDecoder(zip); ; {
		var r archive.Record
		if err := lines.Decode(&r); errors.Is(err, io.EOF) {
			return ids, nil
		} else if err != nil {
			return ids, err
		}
		ids = append(ids, r.ID)
	}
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
		if err == nil {
			if info := c.CachedInfo(); info.NumPending == 0 && info.NumAckPending == 0 {
				time.Sleep(500 * time.Millisecond) // for a writer that has said yes too early
				return
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
}
