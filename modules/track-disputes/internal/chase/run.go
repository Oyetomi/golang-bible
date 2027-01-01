package chase

import (
	"context"
	"log/slog"
	"time"
)

// Run wakes chases when it's time, until ctx ends. It looks at the table right away, and
// then with every tick. So a program that was down for a day catches up when it starts.
func (k *Keeper) Run(ctx context.Context, every time.Duration, now func() time.Time, log *slog.Logger) {
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		for more := true; more && ctx.Err() == nil; {
			found, err := k.WakeNext(ctx, now())
			if err != nil && ctx.Err() == nil {
				log.Error("a chase couldn't be woken", "err", err)
			}
			more = found && err == nil // after an error, take a breath
		}
		select {
		case <-tick.C:
		case <-ctx.Done():
			return
		}
	}
}
