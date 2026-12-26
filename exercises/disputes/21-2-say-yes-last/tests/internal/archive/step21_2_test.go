package archive

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"

	"meridian/internal/await"
	"meridian/internal/messaging"
	"meridian/internal/messaging/contracts"
	"meridian/internal/messaging/natstest"
)

var noon = time.Date(2027, time.March, 24, 12, 0, 0, 0, time.UTC)

// event makes the news that a dispute was opened at a moment.
func event(t *testing.T, id string, at time.Time) messaging.Message {
	t.Helper()
	m, err := messaging.NewEvent(t.Context(), contracts.DisputeOpened{DisputeID: id, Reason: "goods_not_received"}, at)
	if err != nil {
		t.Fatal(err)
	}
	m.ID = id // easier to read in a message than a random one
	return m
}

// kept returns the ids of the events in the files that a reader would open, by folder.
func kept(t *testing.T, d *testDisk) map[string][]string {
	t.Helper()
	ids := map[string][]string{}
	for name, content := range d.shown() {
		folder, _, _ := strings.Cut(name, "/")
		if err := unpack(bytes.NewReader(content), func(r Record) { ids[folder] = append(ids[folder], r.ID) }); err != nil {
			t.Fatalf("%s\n%s can't be read: %v", d.story(), name, err)
		}
	}
	return ids
}

func has(ids map[string][]string, id string) bool {
	return slices.Contains(slices.Concat(slices.Collect(maps.Values(ids))...), id)
}

// An answer is what Keep said about one event.
type answer struct {
	id    string
	err   error
	after time.Duration
	safe  bool // the event was on the disk at that moment
}

// keepAll calls Keep for all events at the same moment, and waits for the answers.
func keepAll(t *testing.T, d *testDisk, w *Writer, events ...messaging.Message) []answer {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 24*time.Hour) // on the test's clock
	defer cancel()
	answers := make(chan answer, len(events))
	start := time.Now()
	for _, m := range events {
		go func() {
			err := w.Keep(ctx, m)
			safe := true
			for _, left := range d.afterPowerCut() {
				safe = safe && has(kept(t, left), m.ID)
			}
			answers <- answer{m.ID, err, time.Since(start), safe}
		}()
	}
	all := make([]answer, 0, len(events))
	for range events {
		select {
		case a := <-answers:
			all = append(all, a)
		case <-time.After(48 * time.Hour):
			t.Fatalf("Keep was called for %d events, and after two days it has answered for %d", len(events), len(all))
		}
	}
	return all
}

func TestKeep(t *testing.T) {
	const size, pause = 100, time.Second
	settle := func() { time.Sleep(10 * pause) } // on the test's clock, so it takes no time

	t.Run("Keep says yes only when a power cut couldn't take the event any more", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			d := newTestDisk()
			w := NewWriter(d, size, pause, time.Now)
			for _, a := range keepAll(t, d, w, event(t, "D-1", noon), event(t, "D-2", noon)) {
				if a.err != nil || !a.safe {
					t.Errorf("Keep returned %v for %s. Was it safe on the disk at that moment? %v", a.err, a.id, a.safe)
				}
			}
		})
	})
	t.Run("100 events that come together share one file", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			d := newTestDisk()
			w := NewWriter(d, size, pause, time.Now)
			var events []messaging.Message
			for i := range size {
				events = append(events, event(t, fmt.Sprintf("D-%d", i), noon))
			}
			keepAll(t, d, w, events...)
			settle()
			if files := len(d.shown()); files != 1 {
				t.Errorf("%d events came at the same moment, and there are %d files; want 1", size, files)
			}
			if got := len(kept(t, d)[march24]); got != size {
				t.Errorf("%d events came, and the files have %d", size, got)
			}
		})
	})
	t.Run("a full batch doesn't wait for the pause to end", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			d := newTestDisk()
			w := NewWriter(d, 3, time.Hour, time.Now)
			for _, a := range keepAll(t, d, w, event(t, "D-1", noon), event(t, "D-2", noon), event(t, "D-3", noon)) {
				if a.after > 0 {
					t.Errorf("a batch is full with 3 events, and 3 were there. Keep answered for %s after %v; want at once", a.id, a.after)
				}
			}
		})
	})
	t.Run("an event that stays alone is written after the pause", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			d := newTestDisk()
			w := NewWriter(d, size, pause, time.Now)
			ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
			defer cancel()
			start := time.Now()
			err := w.Keep(ctx, event(t, "D-1", noon))
			if took := time.Since(start); err != nil || took > pause {
				t.Errorf("no second event came. Keep answered after %v with the error %v; want nil after %v", took, err, pause)
			}
		})
	})
	t.Run("the next batch begins when the last one is closed", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			d := newTestDisk()
			w := NewWriter(d, 2, pause, time.Now)
			for round := range 3 {
				a, b := fmt.Sprintf("D-%d", 2*round), fmt.Sprintf("D-%d", 2*round+1)
				keepAll(t, d, w, event(t, a, noon), event(t, b, noon))
			}
			settle()
			if ids := kept(t, d)[march24]; len(ids) != 6 || len(d.shown()) != 3 {
				t.Errorf("3 times 2 events came, with room for 2 in a batch. There are %d files with %d events; want 3 with 6", len(d.shown()), len(ids))
			}
		})
	})
	t.Run("an event goes to the day on which it happened, however late it comes", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			d := newTestDisk()
			w := NewWriter(d, size, pause, func() time.Time { return noon })
			lagos := time.FixedZone("Lagos", 3600)
			keepAll(t, d, w, event(t, "today", noon), event(t, "yesterday", noon.AddDate(0, 0, -1)),
				event(t, "also yesterday", time.Date(2027, time.March, 24, 0, 30, 0, 0, lagos))) // 23:30 in UTC
			settle()
			ids := kept(t, d)
			if !slices.Equal(ids[march24], []string{"today"}) || len(ids["day=2027-03-23"]) != 2 {
				t.Errorf("the folders have %v; want 1 event on the 24th and 2 on the 23rd", ids)
			}
		})
	})
	t.Run("when the disk is full everybody in the batch hears it, and the next batch is a new chance", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			d := newTestDisk()
			d.fill(true)
			w := NewWriter(d, 2, pause, time.Now)
			for _, a := range keepAll(t, d, w, event(t, "D-1", noon), event(t, "D-2", noon)) {
				if !errors.Is(a.err, errFull) {
					t.Errorf("the disk was full, and Keep returned %v for %s", a.err, a.id)
				}
			}
			settle()
			d.fill(false)
			for _, a := range keepAll(t, d, w, event(t, "D-1", noon), event(t, "D-2", noon)) {
				if a.err != nil || !a.safe {
					t.Errorf("the disk has room again. Keep returned %v for %s. Safe? %v", a.err, a.id, a.safe)
				}
			}
		})
	})
	t.Run("the power goes at any moment: every event that got a yes is there", func(t *testing.T) {
		for cut, out := 1, true; out; cut++ {
			synctest.Test(t, func(t *testing.T) {
				d := newTestDisk()
				d.cut = cut
				w := NewWriter(d, 3, pause, time.Now)
				answers := keepAll(t, d, w, event(t, "D-1", noon), event(t, "D-2", noon.AddDate(0, 0, -1)), event(t, "D-3", noon))
				synctest.Wait()
				for _, left := range d.afterPowerCut() {
					ids := kept(t, left)
					for _, a := range answers {
						if a.err == nil && !has(ids, a.id) {
							t.Fatalf("%s\nKeep returned nil for %s, and after the restart the archive has %v", d.story(), a.id, ids)
						}
					}
				}
				out = d.out
			})
			if t.Failed() {
				return
			}
		}
	})
	t.Run("content that isn't JSON is malformed", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			d := newTestDisk()
			m := event(t, "D-1", noon)
			m.Data = []byte(`{"dispute_id":`)
			if err := NewWriter(d, 1, pause, time.Now).Keep(t.Context(), m); messaging.ClassOf(err) != messaging.ClassMalformed {
				t.Errorf("the content breaks off, and Keep returned %v; want a malformed error, so that a person looks at it", err)
			}
		})
	})
}

func TestListen(t *testing.T) {
	srv := natstest.Start(t)
	b, err := messaging.Connect(t.Context(), srv.URL, messaging.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	disk, err := OpenFolder(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer disk.Close()
	const count = 40
	for i := range count {
		m := event(t, fmt.Sprintf("D-%d", i), noon)
		if i%2 == 1 { // an archive wants every kind of event
			sent, err := messaging.NewEvent(t.Context(), contracts.EvidenceSent{DisputeID: "D-17"}, noon)
			if err != nil {
				t.Fatal(err)
			}
			m = sent
		}
		if err := b.Publish(t.Context(), m); err != nil {
			t.Fatal(err)
		}
	}
	if err := Listen(t.Context(), b, NewWriter(disk, 20, 50*time.Millisecond, time.Now)); err != nil {
		t.Fatalf("Listen returned %v", err)
	}

	nc, err := nats.Connect(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer nc.Close()
	js, err := jetstream.New(nc)
	if err != nil {
		t.Fatal(err)
	}
	t.Run("the broker has a yes for every event, and the archive has every event", func(t *testing.T) {
		await.NoError(t, 20*time.Second, func() error {
			c, err := js.Consumer(t.Context(), "EVENTS", "archive")
			if err != nil {
				return err
			}
			if info := c.CachedInfo(); info.NumPending > 0 || info.NumAckPending > 0 {
				return fmt.Errorf("the archive has %d events in hand, and %d are waiting", info.NumAckPending, info.NumPending)
			}
			return nil
		})
		ids := map[string]bool{}
		names, err := fs.Glob(disk.Files(), march24+"/*"+ending)
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range names {
			f, err := disk.Files().Open(name)
			if err != nil {
				t.Fatal(err)
			}
			if err := unpack(f, func(r Record) { ids[r.ID] = true }); err != nil {
				t.Errorf("%s: %v", name, err)
			}
			f.Close()
		}
		if len(ids) != count {
			t.Errorf("%d events were published, and the archive has %d", count, len(ids))
		}
		t.Logf("%d files", len(names))
	})
}
