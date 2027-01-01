package main

import (
	"flag"
	"fmt"
	"sync"
	"testing"
	"time"

	"meridian/internal/exam"
	"meridian/internal/outbox"
)

var examNoRepair = flag.Bool("norepair", false, "when the broker has lost its disk, don't send anything again")

// TestLostDisk takes away what the broker keeps, in the middle of the work. Killing it
// isn't enough for that: its files are still there when it comes back.
func TestLostDisk(t *testing.T) {
	if testing.Short() {
		t.Skip("this takes a quarter of a minute")
	}
	x := newExamination(t, time.Second, *examSeed, false) // the days get short soon: nothing here has to recover
	began := time.Now()
	var lives sync.WaitGroup
	lives.Go(func() {
		for i := range 40 {
			lives.Go(func() { x.life(i) })
			time.Sleep(150 * time.Millisecond)
		}
	})
	// The mail server takes no letters for a while. So they wait at the broker, and that's
	// when it loses its disk.
	time.Sleep(4 * time.Second)
	x.mail.close(true)
	time.Sleep(3 * time.Second)
	x.victims[1].loseDisk()
	x.mail.close(false)
	time.Sleep(2 * time.Second)
	x.tell(t, "Two seconds after the broker lost its disk")

	// While the broker has no streams, nothing leaves the outbox. So whatever we mark now
	// stands in front of what waits, and all of it leaves in the old order.
	if !*examNoRepair {
		n, err := outbox.Again(t.Context(), x.pool, began)
		if err != nil {
			t.Fatal("Again: ", err)
		}
		t.Logf("Again: %d messages leave once more", n)
	}
	for _, v := range x.victims[2:] {
		x.kill(v) // a new start makes the streams and the listeners again
	}
	soon(t, func() error {
		waiting, _, err := x.outbox()
		if err == nil && waiting > 5 {
			err = fmt.Errorf("%d messages wait in the outbox", waiting)
		}
		return err
	})
	x.tell(t, "After a new start of both programs")
	lives.Wait()
	end := x.rest(t)
	breaches := exam.Check(end)
	x.report(t, nil, end, breaches, time.Since(began))
	for _, b := range breaches[:min(len(breaches), 10)] {
		t.Error(b)
	}
}

// tell prints what an onlooker sees.
func (x *examination) tell(t *testing.T, when string) {
	t.Helper()
	waiting, left, _ := x.outbox()
	ready := 0
	for _, v := range x.victims[2:] {
		if answers(v.paper.Address) == nil {
			ready++
		}
	}
	t.Logf("%s: %d of 2 programs are ready, %d messages wait, and %d have a receipt", when, ready, waiting, left)
}

// outbox counts the messages.
func (x *examination) outbox() (waiting, left int, err error) {
	err = x.pool.QueryRow(x.ctx, `SELECT count(*) FILTER (WHERE sent_at IS NULL), count(sent_at) FROM outbox`).Scan(&waiting, &left)
	return waiting, left, err
}
