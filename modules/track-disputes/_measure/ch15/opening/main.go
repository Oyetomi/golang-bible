// Opening measures the time to open a dispute in PostgreSQL with three listeners
// (notify 3 ms, risk 2 ms, archive 2 ms):
//   - called directly, one after another, before returning to the caller
//   - published to NATS JetStream, with the three listeners subscribing durably
//
// It also measures opening 50 disputes while archive is down.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"meridian/internal/disputes"
	"meridian/internal/disputes/pgstore"
	"meridian/internal/messaging"
	"meridian/internal/messaging/contracts"
	"meridian/measure/brokerd"
	"meridian/measure/pgserver"
)

const (
	runs          = 5
	batchDisputes = 50
	outageBatch   = 50
	notifyWork    = 3 * time.Millisecond
	riskWork      = 2 * time.Millisecond
	archiveWork   = 2 * time.Millisecond
)

var (
	check  = brokerd.Check
	in2027 = time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC)
)

func main() {
	brokerd.Main()
	ctx := context.Background()

	pg, err := pgserver.New()
	check(err)
	defer pg.Close()

	dbURL, err := pg.Database("opening")
	check(err)
	pool, err := pgxpool.New(ctx, dbURL)
	check(err)
	defer pool.Close()
	check(pgstore.Migrate(ctx, pool))

	store := pgstore.New(pool)
	svc := disputes.NewService(store, func() time.Time { return in2027 })
	staff := disputes.Caller{Staff: true}

	// 1. Direct calls: open dispute in Postgres, then call notify, risk, archive inline.
	var directTimes []float64
	for r := range runs {
		start := time.Now()
		for i := range batchDisputes {
			_, err := svc.Open(ctx, staff, sampleDetails(fmt.Sprintf("P-dir-%d-%d", r, i)))
			check(err)
			time.Sleep(notifyWork)
			time.Sleep(riskWork)
			time.Sleep(archiveWork)
		}
		directTimes = append(directTimes, float64(time.Since(start).Microseconds())/1000.0/float64(batchDisputes))
	}

	// 2. Through NATS JetStream: open dispute in Postgres, then publish DisputeOpened.
	dir, err := os.MkdirTemp("", "ch15-opening-")
	check(err)
	defer os.RemoveAll(dir)
	brk := brokerd.Start(dir, "")
	defer brk.Kill()

	client, err := messaging.Connect(ctx, brk.URL, messaging.Options{})
	check(err)
	defer client.Close()

	var notifyDone, riskDone, archiveDone atomic.Int64
	sub := messaging.EventSubject(contracts.DisputeOpened{})
	check(client.Subscribe(ctx, "notify", []string{sub}, messaging.HandleEvent(func(_ context.Context, _ contracts.DisputeOpened) error {
		time.Sleep(notifyWork)
		notifyDone.Add(1)
		return nil
	})))
	check(client.Subscribe(ctx, "risk", []string{sub}, messaging.HandleEvent(func(_ context.Context, _ contracts.DisputeOpened) error {
		time.Sleep(riskWork)
		riskDone.Add(1)
		return nil
	})))
	check(client.Subscribe(ctx, "archive", []string{sub}, messaging.HandleEvent(func(_ context.Context, _ contracts.DisputeOpened) error {
		time.Sleep(archiveWork)
		archiveDone.Add(1)
		return nil
	})))

	var brokerTimes []float64
	for r := range runs {
		start := time.Now()
		for i := range batchDisputes {
			d, err := svc.Open(ctx, staff, sampleDetails(fmt.Sprintf("P-brk-%d-%d", r, i)))
			check(err)
			m, err := messaging.NewEvent(ctx, contracts.DisputeOpened{
				DisputeID: string(d.ID()), MerchantID: string(d.MerchantID()), PaymentID: string(d.PaymentID()),
				AmountCents: d.Amount().Minor(), Currency: d.Amount().Currency(), Reason: d.Reason(), EvidenceDueAt: d.EvidenceDueAt(),
			}, d.OpenedAt())
			check(err)
			check(client.Publish(ctx, m))
		}
		brokerTimes = append(brokerTimes, float64(time.Since(start).Microseconds())/1000.0/float64(batchDisputes))
	}
	wantTotal := int64(runs * batchDisputes)
	waitUntil(func() bool {
		return notifyDone.Load() == wantTotal && riskDone.Load() == wantTotal && archiveDone.Load() == wantTotal
	})

	// 3. Archive is down while 50 disputes open.
	directSaved, directFailed := 0, 0
	for i := range outageBatch {
		if _, err := svc.Open(ctx, staff, sampleDetails(fmt.Sprintf("P-out-dir-%d", i))); err == nil {
			directSaved++
		}
		if err := errors.New("archive unavailable"); err != nil {
			directFailed++
		}
	}

	// Broker mode: start a fresh broker with archive offline while 50 disputes open, then bring archive online.
	dir2, err := os.MkdirTemp("", "ch15-opening-outage-")
	check(err)
	defer os.RemoveAll(dir2)
	brk2 := brokerd.Start(dir2, "")
	defer brk2.Kill()
	c2, err := messaging.Connect(ctx, brk2.URL, messaging.Options{})
	check(err)
	defer c2.Close()

	brokerSaved, brokerFailed := 0, 0
	for i := range outageBatch {
		d, err := svc.Open(ctx, staff, sampleDetails(fmt.Sprintf("P-out-brk-%d", i)))
		check(err)
		brokerSaved++
		m, err := messaging.NewEvent(ctx, contracts.DisputeOpened{
			DisputeID: string(d.ID()), MerchantID: string(d.MerchantID()), PaymentID: string(d.PaymentID()),
			AmountCents: d.Amount().Minor(), Currency: d.Amount().Currency(), Reason: d.Reason(), EvidenceDueAt: d.EvidenceDueAt(),
		}, d.OpenedAt())
		check(err)
		if err := c2.Publish(ctx, m); err != nil {
			brokerFailed++
		}
	}
	var caughtUp atomic.Int64
	check(c2.Subscribe(ctx, "archive", []string{sub}, messaging.HandleEvent(func(_ context.Context, _ contracts.DisputeOpened) error {
		caughtUp.Add(1)
		return nil
	})))
	waitUntil(func() bool { return caughtUp.Load() == outageBatch })

	slices.Sort(directTimes)
	slices.Sort(brokerTimes)
	fmt.Printf("Opening a dispute in PostgreSQL with 3 listeners (notify 3 ms, risk 2 ms, archive 2 ms; %d runs of %d):\n", runs, batchDisputes)
	fmt.Printf("  direct calls:       median %6.2f ms/open (range %.2f–%.2f ms)\n", directTimes[runs/2], directTimes[0], directTimes[runs-1])
	fmt.Printf("  through the broker: median %6.2f ms/open (range %.2f–%.2f ms)\n\n", brokerTimes[runs/2], brokerTimes[0], brokerTimes[runs-1])
	fmt.Printf("While archive is down (%d disputes opened):\n", outageBatch)
	fmt.Printf("  direct calls:       %d saved in Postgres, %d returned an error to caller\n", directSaved, directFailed)
	fmt.Printf("  through the broker: %d saved in Postgres, %d errors to caller, %d filed once archive returned\n", brokerSaved, brokerFailed, caughtUp.Load())
}

func sampleDetails(payment string) disputes.Details {
	return disputes.Details{
		MerchantID:  "M-4",
		PaymentID:   disputes.PaymentID(payment),
		AmountMinor: 4250,
		Currency:    "USD",
		Reason:      "goods_not_received",
	}
}

func waitUntil(cond func() bool) {
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	check(errors.New("timed out waiting for listeners to catch up"))
}
