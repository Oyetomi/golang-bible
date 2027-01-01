package messaging

import "time"

// Throttle slows a handler down so consecutive calls to next are separated by at
// least every, protecting a partner's rate limit. Waiting messages stay in the
// broker instead of bursting at the partner. If ctx ends while waiting, Throttle
// returns ctx.Err() right away. When every <= 0, next is returned unchanged.
func Throttle(every time.Duration) Middleware {
	return func(next Handler) Handler {
		// TODO: space calls by at least every and respect ctx.Done().
		return next
	}
}
