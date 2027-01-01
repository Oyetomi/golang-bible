package cqrs

import (
	"context"
	"time"
)

// Retry runs next up to tries times when shouldRetry(err) is true, waiting pause
// between attempts. It stops right away if ctx is cancelled.
//
// This draft ignores shouldRetry and retries every error without watching ctx.
func Retry[In, Out any](tries int, pause time.Duration, shouldRetry func(error) bool) Decorator[In, Out] {
	return func(next Handler[In, Out]) Handler[In, Out] {
		return HandlerFunc[In, Out](func(ctx context.Context, in In) (Out, error) {
			var (
				out Out
				err error
			)
			for i := 0; i < tries; i++ {
				out, err = next.Handle(ctx, in)
				if err == nil {
					return out, nil
				}
				time.Sleep(pause)
			}
			return out, err
		})
	}
}
