package archive

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"meridian/internal/messaging"
)

// A Writer keeps events. Many can arrive at the same time, and they share a file.
type Writer struct {
	disk  Disk
	size  int           // a batch is full with this many events
	pause time.Duration // and doesn't wait longer than this for more
	now   func() time.Time

	// OnKept is called for each event after its file is synced to disk, with kept_at
	// minus the event's own time. Leave nil when nobody measures archive delay.
	OnKept func(delay time.Duration)

	mu   sync.Mutex // guards open
	open *batch     // takes events, or nil
}

// A batch is a handful of events that go to the disk together.
type batch struct {
	records []Record
	written chan struct{}    // closed when it's settled what became of the batch
	failed  map[string]error // by folder
}

// NewWriter returns a Writer. A pause of zero is a second.
func NewWriter(d Disk, size int, pause time.Duration, now func() time.Time) *Writer {
	return &Writer{disk: d, size: max(size, 1), pause: cmp.Or(pause, time.Second), now: now}
}

// Keep is a messaging.Handler. It returns nil when the event is in a file that would
// survive a power cut, and not before, because the broker forgets the event then.
func (w *Writer) Keep(ctx context.Context, m messaging.Message) error {
	if !json.Valid(m.Data) {
		return messaging.Malformed(errors.New("the content isn't JSON, so it can't be a line in the archive"))
	}
	r := recordOf(m, w.now())
	b := w.add(r)
	select {
	case <-b.written:
		return b.failed[folderOf(r.Time)]
	case <-ctx.Done():
		return ctx.Err() // it may still be written, and then come again. Readers can deal with that
	}
}

// add puts r into the open batch, and closes the batch when that made it full.
func (w *Writer) add(r Record) *batch {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.open == nil {
		b := &batch{written: make(chan struct{})}
		w.open = b
		time.AfterFunc(w.pause, func() { w.close(b) })
	}
	b := w.open
	b.records = append(b.records, r)
	if len(b.records) >= w.size {
		w.open = nil // the next event begins a new batch, while this one is written
		go w.write(b)
	}
	return b
}

// close ends a batch that has waited long enough, unless it's full and gone already.
func (w *Writer) close(b *batch) {
	w.mu.Lock()
	mine := w.open == b
	if mine {
		w.open = nil
	}
	w.mu.Unlock()
	if mine {
		w.write(b)
	}
}

// write puts a batch on the disk, one file for each day in it, and tells everybody who
// waits.
func (w *Writer) write(b *batch) {
	b.failed = map[string]error{}
	for folder, records := range byFolder(b.records) {
		if err := saveRecords(w.disk, folder, records); err != nil {
			b.failed[folder] = fmt.Errorf("the archive can't write: %w", err)
			continue
		}
		if w.OnKept != nil {
			for _, r := range records {
				delay := r.KeptAt.Sub(r.Time)
				if delay < 0 {
					delay = 0
				}
				w.OnKept(delay)
			}
		}
	}
	close(b.written)
}

func byFolder(records []Record) map[string][]Record {
	days := map[string][]Record{}
	for _, r := range records {
		days[folderOf(r.Time)] = append(days[folderOf(r.Time)], r)
	}
	return days
}

// saveRecords writes one file, with the oldest event first.
func saveRecords(d Disk, folder string, records []Record) error {
	inOrder(records)
	content, err := pack(records)
	if err != nil {
		return err
	}
	return save(d, folder, newName(), content)
}

// everyEvent matches the subject of each event: "event", then its part, then its name.
const everyEvent = "event.*.*"

// Listen lets w hear every event. One subscription hands over one event at a time and
// waits for the answer. So there are as many as fit in a batch, all under one name, and
// the broker shares the events among them.
func Listen(ctx context.Context, from messaging.Subscriber, w *Writer) error {
	for range w.size {
		if err := from.Subscribe(ctx, "archive", []string{everyEvent}, w.Keep); err != nil {
			return err
		}
	}
	return nil
}
