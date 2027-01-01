package main

import (
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"meridian/internal/disputes"
	"meridian/internal/disputes/memstore"
	"meridian/internal/exam"
	"meridian/internal/network"
	"meridian/internal/network/fakenet"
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
			time.Sleep(x.paper.real(150 * time.Millisecond))
		}
	})
	// The mail server takes no letters for a while. So they wait at the broker, and that's
	// when it loses its disk.
	time.Sleep(x.paper.real(4 * time.Second))
	x.mail.close(true)
	time.Sleep(x.paper.real(3 * time.Second))
	x.victims[1].loseDisk()
	x.mail.close(false)
	time.Sleep(x.paper.real(2 * time.Second))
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

// TestOldOrder sends the network's listener an order that was done a round ago. That's
// what happens when Again goes back far enough.
func TestOldOrder(t *testing.T) {
	t.Parallel()
	clk := &clock{at: time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC)}
	svc, records, fake := disputes.NewService(memstore.New(), clk.now), network.NewMemoryRecords(), fakenet.New(clk.now)
	srv := httptest.NewServer(fake)
	defer srv.Close()
	b := &networkBridge{svc: svc, records: records, now: clk.now, log: slog.New(slog.DiscardHandler)}
	b.layer = network.NewLayer(network.NewClient(srv.URL, "test-key", srv.Client()), b.hear, records)
	collect := func() disputes.Dispute {
		t.Helper()
		if left, err := b.layer.Collect(t.Context()); err != nil || len(left) > 0 {
			t.Fatalf("the network's mailbox: %d notices left, %v; want none", len(left), err)
		}
		d, err := svc.GetByCaseRef(t.Context(), disputes.Network, fakenet.Example.Ref)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}

	fake.Chargeback(fakenet.Example)
	d := collect()
	if err := b.passEvidenceOn(t.Context(), d.ID()); !errors.Is(err, disputes.ErrNoEvidence) {
		t.Errorf("round 1, and nobody has sent evidence: passing it on gives %v; want %v", err, disputes.ErrNoEvidence)
	}
	clk.set(time.Date(2027, time.March, 5, 9, 0, 0, 0, time.UTC))
	if _, err := svc.SendEvidence(t.Context(), disputes.Caller{MerchantID: "M-4"}, d.ID(), "courier record"); err != nil {
		t.Fatal(err)
	}
	if err := b.passEvidenceOn(t.Context(), d.ID()); err != nil {
		t.Fatal(err)
	}
	fake.Close(fakenet.Example.Ref, "1", "ACQ")
	collect()
	clk.set(time.Date(2027, time.April, 2, 9, 0, 0, 0, time.UTC))
	second := fakenet.Example
	second.Stage, second.RspBy = "2", "270412"
	fake.Chargeback(second)
	if d = collect(); d.Round() != 2 || d.Status() != disputes.NeedsEvidence {
		t.Fatalf("the dispute is %s in round %d; want it to need evidence in round 2", d.Status(), d.Round())
	}
	if err := b.passEvidenceOn(t.Context(), d.ID()); err != nil {
		t.Errorf("round 2 has begun, and the order from round 1 comes once more: %v; want nil, because it's done", err)
	}
}
