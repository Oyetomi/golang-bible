// Package feed makes the news of a month, for the measurements of chapter 20.
// run.sh adds the file routes.go to it: the program's own boardRoutes, under the name Routes.
package feed

import (
	"context"
	"fmt"
	"time"

	"meridian/internal/messaging"
	"meridian/internal/messaging/contracts"
)

// Start is when the first dispute is opened.
var Start = time.Date(2027, time.March, 1, 9, 0, 0, 0, time.UTC)

// PerDispute is how many events tell the story of one dispute.
const PerDispute = 6

// Month returns the news about n disputes in the order in which it happened. All of them
// are won in the end, so at the end nobody has to do anything.
func Month(ctx context.Context, n int) ([]messaging.Message, error) {
	all := make([]messaging.Message, 0, n*PerDispute)
	add := func(e messaging.Event, at time.Time) error {
		m, err := messaging.NewEvent(ctx, e, at)
		all = append(all, m)
		return err
	}
	// The stages of a dispute lie some disputes apart, as they do in a real month.
	for i := range n + (PerDispute-1)*n/10 {
		at := Start.Add(time.Duration(i) * time.Minute)
		for stage := range PerDispute {
			which := i - stage*n/10
			if which < 0 || which >= n {
				continue
			}
			id := fmt.Sprintf("D-%d", which+1)
			var e messaging.Event
			switch stage {
			case 0:
				e = contracts.DisputeOpened{DisputeID: id, MerchantID: fmt.Sprintf("M-%d", which%50), AmountCents: 4250, Currency: "USD", EvidenceDueAt: at.AddDate(0, 0, 9), Version: 1}
			case 1:
				e = contracts.MoneyMoved{DisputeID: id, HeldCents: 4250, Currency: "USD", Entry: int64(2*which + 1)}
			case 2:
				e = contracts.EvidenceSent{DisputeID: id, MerchantID: fmt.Sprintf("M-%d", which%50), Round: 1, Version: 2}
			case 3:
				e = contracts.EvidencePassedOn{DisputeID: id, Round: 1}
			case 4:
				e = contracts.DisputeDecided{DisputeID: id, MerchantID: fmt.Sprintf("M-%d", which%50), Won: true, Version: 3}
			case 5:
				e = contracts.MoneyMoved{DisputeID: id, Currency: "USD", Entry: int64(2*n + which + 1)}
			}
			if err := add(e, at); err != nil {
				return nil, err
			}
		}
	}
	return all, nil
}
