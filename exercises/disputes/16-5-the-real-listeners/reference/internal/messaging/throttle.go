package messaging

import (
	"context"
	"sync"
	"time"
)

// Throttle slows a handler down so consecutive calls to next are separated by at
// least every, protecting a partner's rate limit. Waiting messages stay in the
// broker instead of bursting at the partner. If ctx ends while waiting, Throttle
// returns ctx.Err() right away. When every <= 0, next is returned unchanged.
func Throttle(every time.Duration) Middleware {
	if every <= 0 {
		return func(next Handler) Handler { return next }
	}
	var (
		mu       sync.Mutex
		nextSlot time.Time
	)
	return func(next Handler) Handler {
		return func(ctx context.Context, m Message) error {
			for {
				if err := ctx.Err(); err != nil {
					return err
				}
				mu.Lock()
				now := time.Now()
				wait := nextSlot.Sub(now)
				if wait <= 0 {
					nextSlot = now.Add(every)
					mu.Unlock()
					break
				}
				mu.Unlock()

				timer := time.NewTimer(wait)
				select {
				case <-ctx.Done():
					timer.Stop()
					return ctx.Err()
				case <-timer.C:
				}
			}
			return next(ctx, m)
		}
	}
}
