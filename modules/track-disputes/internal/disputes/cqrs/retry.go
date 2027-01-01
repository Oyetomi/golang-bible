package cqrs

import (
	"context"
	"time"
)

// Retry runs next up to tries times when shouldRetry(err) is true, waiting pause
// between attempts. It stops right away if ctx is cancelled.
func Retry[In, Out any](tries int, pause time.Duration, shouldRetry func(error) bool) Decorator[In, Out] {
	if tries < 1 {
		tries = 1
	}
	return func(next Handler[In, Out]) Handler[In, Out] {
		if tries == 1 || shouldRetry == nil {
			return next
		}
		return HandlerFunc[In, Out](func(ctx context.Context, in In) (Out, error) {
			var zero Out
			for attempt := 1; ; attempt++ {
				out, err := next.Handle(ctx, in)
				if err == nil || attempt >= tries || !shouldRetry(err) {
					return out, err
				}
				if pause <= 0 {
					if ctx.Err() != nil {
						return zero, ctx.Err()
					}
					continue
				}
				timer := time.NewTimer(pause)
				select {
				case <-ctx.Done():
					timer.Stop()
					return zero, ctx.Err()
				case <-timer.C:
				}
			}
		})
	}
}
