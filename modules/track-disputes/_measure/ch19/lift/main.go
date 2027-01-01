// Lift measures what it costs to read an event in its first form and turn it into the
// second one, and what it costs to send both.
//
//	go run ./measure/lift
package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"meridian/internal/messaging"
	"meridian/internal/public"
)

const (
	events = 200_000
	runs   = 7
)

func main() {
	v1 := public.DisputeOpenedV1{DisputeID: "D-17", MerchantID: "M-4", Round: 1, AmountCents: 4250, Currency: "USD", AnswerBefore: time.Date(2027, time.March, 8, 9, 0, 0, 0, time.UTC)}
	v2 := public.Lift(v1)
	first, second := message(v1), message(v2)
	fmt.Printf("%d events, median of %d runs (fastest to slowest)\n\n", events, runs)
	fmt.Printf("%-34s %s\n", "the second form, as it is", each(second))
	fmt.Printf("%-34s %s\n", "the first form, and lift it", each(first))
	fmt.Printf("\n%-34s %d bytes\n%-34s %d bytes\n", "one event in the first form", len(first.Data), "one event in the second form", len(second.Data))
}

func message(e messaging.Event) messaging.Message {
	data, err := json.Marshal(e)
	if err != nil {
		panic(err)
	}
	return messaging.Message{ID: "m-1", Subject: messaging.EventSubject(e), Data: data}
}

func each(m messaging.Message) string {
	var took []float64
	for range runs {
		start := time.Now()
		for range events {
			if e, err := public.ReadOpened(m); err != nil || e.Amount.Minor != 4250 {
				panic(fmt.Sprint(e, err))
			}
		}
		took = append(took, float64(time.Since(start).Nanoseconds())/events)
	}
	slices.Sort(took)
	return fmt.Sprintf("%6.0f ns each (%.0f to %.0f)", took[runs/2], took[0], took[runs-1])
}
