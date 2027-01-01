// Demo sends notices of the fake card network through the layer, one of them
// strange, and then passes evidence on over a line that breaks. The clock is the
// demo's own, so three hours take no time.
package main

import (
	"context"
	"fmt"
	"log"
	"net/http/httptest"
	"strings"
	"time"

	"meridian/internal/network"
	"meridian/internal/network/fakenet"
)

func main() {
	clock := time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC)
	fake := fakenet.New(func() time.Time { return clock })
	server := httptest.NewServer(fake)
	defer server.Close()
	client := network.NewClient(server.URL, "our-key", server.Client())
	ctx := context.Background()

	hear := func(_ context.Context, news network.News) error {
		switch n := news.(type) {
		case network.Opened:
			fmt.Printf("  heard: %s opened, $%d.%02d\n    %s\n", n.Case, n.Amount.Minor()/100, n.Amount.Minor()%100, n.Reason)
		case network.Confirmed:
			fmt.Printf("  heard: %s, they have our evidence\n", n.Case)
		case network.Decided:
			fmt.Printf("  heard: %s decided, won: %v\n", n.Case, n.Won)
		case network.Withdrawn:
			fmt.Printf("  heard: %s withdrawn\n", n.Case)
		}
		return nil
	}
	layer := network.NewLayer(client, hear, network.NewMemoryRecords())

	fake.Chargeback(fakenet.Example)
	odd := fakenet.Example
	odd.Ref, odd.AcqRef, odd.RsnCd = "88-1077", "P-102", "77"
	fake.Chargeback(odd)
	fake.Close("88-0940", "1", "WDR")

	fmt.Println("mailbox:", strings.Join(fake.Waiting(), " "))
	left, err := layer.Collect(ctx)
	if err != nil {
		log.Fatal(err)
	}
	for _, l := range left {
		fmt.Printf("  left:  %s\n    %v\n", l.ID, strings.Replace(l.Err.Error(), ": ", ":\n    ", 1))
	}
	fmt.Println("mailbox:", strings.Join(fake.Waiting(), " "))

	ref := network.Ref{Case: "88-1042", Round: 1}
	// Twice, because Go itself asks again after the first time: see measure/twice.
	fake.Next(fakenet.LoseAnswer(), fakenet.LoseAnswer())
	for try := 1; try <= 2; try++ {
		fmt.Printf("\n%s, pass evidence on, try %d\n", clock.Format("15:04"), try)
		p, err := layer.PassOn(ctx, ref, "courier record: delivered 20 February")
		if err != nil {
			fmt.Printf("  try again: %v\n", network.TryAgain(err))
		} else {
			fmt.Printf("  they've had it since %s\n", p.At.Format("15:04"))
		}
		fmt.Printf("  rebuttals at the network: %d\n", len(fake.Evidence(ref.Case)))
		clock = clock.Add(3 * time.Hour)
	}
}
