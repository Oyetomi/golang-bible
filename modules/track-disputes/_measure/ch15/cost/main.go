// Cost measures how long Publish takes: through a Bus, through a broker in another
// process on the same machine, and through one that calls fsync before each receipt.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"slices"
	"time"

	"meridian/internal/messaging"
	"meridian/internal/messaging/contracts"
	"meridian/measure/brokerd"
)

func main() {
	brokerd.Main()
	runs := flag.Int("runs", 5, "how often to measure each one")
	count := flag.Int("n", 500, "messages in a run")
	flag.Parse()

	bus := messaging.NewBus(*count)
	brokerd.Check(bus.Subscribe(context.Background(), "nobody", []string{"event.nothing"}, nil))
	brokerd.Check(bus.Subscribe(context.Background(), "notify", []string{messaging.EventSubject(contracts.DisputeOpened{})},
		func(context.Context, messaging.Message) error { return nil }))
	fmt.Printf("time for one Publish, %d runs of %d messages\n", *runs, *count)
	show("bus", bus, *runs, *count)
	show("broker", connect(""), *runs, *count)
	show("broker, fsync always", connect("always"), *runs, *count)
}

func connect(sync string) *messaging.Broker {
	dir, err := os.MkdirTemp(os.TempDir(), "ch15-")
	brokerd.Check(err)
	b, err := messaging.Connect(context.Background(), brokerd.Start(dir, sync).URL, messaging.Options{})
	brokerd.Check(err)
	return b
}

func show(name string, p messaging.Publisher, runs, count int) {
	var medians, slowest []time.Duration
	for range runs {
		times := make([]time.Duration, count)
		for i := range times {
			m, err := messaging.NewEvent(context.Background(), contracts.DisputeOpened{
				DisputeID: "D-17", MerchantID: "M-4", PaymentID: "P-88", AmountCents: 4250, Currency: "USD", Reason: "product_not_received",
			}, time.Now())
			brokerd.Check(err)
			start := time.Now()
			brokerd.Check(p.Publish(context.Background(), m))
			times[i] = time.Since(start)
		}
		slices.Sort(times)
		medians, slowest = append(medians, times[count/2]), append(slowest, times[count*99/100])
	}
	slices.Sort(medians)
	slices.Sort(slowest)
	fmt.Printf("  %-21s median %v (runs from %v to %v), 99 of 100 within %v\n",
		name, medians[runs/2], medians[0], medians[runs-1], slowest[runs/2])
}
